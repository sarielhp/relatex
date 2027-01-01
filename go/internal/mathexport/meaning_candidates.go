package mathexport

import (
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// MeaningCandidate identifies a meaning-ambiguous node by path and kind.
type MeaningCandidate struct {
	Path, Kind string
}

// NodeAt returns the node at the child-index path from root, or nil when invalid.
func NodeAt(root *Node, path string) *Node {
	if path == "" {
		return root
	}
	node := root
	for part := range strings.SplitSeq(path, ".") {
		if node == nil {
			return nil
		}
		index, err := strconv.Atoi(part)
		if err != nil || index < 0 {
			return nil
		}
		elements := node.Elements()
		if index >= len(elements) {
			return nil
		}
		node = elements[index]
	}
	return node
}

// MeaningCandidates returns the candidate nodes of root in document order.
func MeaningCandidates(root *Node) []MeaningCandidate {
	result := []MeaningCandidate{}
	if root == nil {
		return result
	}
	paths := map[*Node]string{}
	reported := map[string]bool{}
	nodes := append([]*Node{root}, root.Descendants()...)
	for _, node := range nodes {
		path := pathOf(node, root, paths)
		paths[node] = path
		if reported[path] {
			continue
		}
		kind, target := candidateKind(node, path, paths, reported)
		if kind == "" {
			continue
		}
		reported[target] = true
		result = append(result, MeaningCandidate{Path: target, Kind: kind})
	}
	return result
}

func candidateKind(node *Node, path string, paths map[*Node]string, reported map[string]bool) (string, string) {
	if kind := postfixMarkKind(node); kind != "" {
		return kind, path
	}
	if kind := turnstileKind(node); kind != "" {
		return kind, path
	}
	if kind := scriptedOperatorKind(node); kind != "" {
		return kind, path
	}
	if isBlackboard(node) {
		return blackboardCandidate(node, path, paths, reported)
	}
	if kind := scriptKind(node); kind != "" {
		return kind, path
	}
	if kind := barKind(node); kind != "" {
		return kind, path
	}
	return "", ""
}

func pathOf(node, root *Node, paths map[*Node]string) string {
	if node == root {
		return ""
	}
	parent := node.Parent
	return childPath(paths[parent], indexIn(parent.Elements(), node))
}

func childPath(parentPath string, index int) string {
	if parentPath == "" {
		return strconv.Itoa(index)
	}
	return parentPath + "." + strconv.Itoa(index)
}

func indexIn(nodes []*Node, target *Node) int {
	for i, node := range nodes {
		if node == target {
			return i
		}
	}
	return -1
}

func textOf(node *Node) string {
	return strings.TrimSpace(strings.Join(node.Texts(), ""))
}

func postfixMarkKind(node *Node) string {
	if node.Name != "msup" && node.Name != "msubsup" {
		return ""
	}
	elements := node.Elements()
	if len(elements) < 2 {
		return ""
	}
	second := elements[1]
	if second.Name != "mi" && second.Name != "mo" {
		return ""
	}
	if slices.Contains([]string{"H", "T", "⊤", "†", "*", "∗", "⊺", "♯", "♭", "♮"}, textOf(second)) {
		return "postfix-mark"
	}
	return ""
}

func turnstileKind(node *Node) string {
	if node.Name == "mo" && slices.Contains([]string{"⊨", "⊧"}, textOf(node)) {
		return "turnstile"
	}
	return ""
}

func scriptedOperatorKind(node *Node) string {
	if node.Name != "msub" && node.Name != "msup" && node.Name != "msubsup" {
		return ""
	}
	elements := node.Elements()
	if len(elements) == 0 || elements[0].Name != "mo" {
		return ""
	}
	if slices.Contains([]string{"⋅", "·", "∙", "∘", "∗"}, textOf(elements[0])) {
		return "scripted-operator"
	}
	return ""
}

func isBlackboard(node *Node) bool {
	return node.Name == "mi" && slices.Contains([]string{"ℙ", "𝔼", "𝕍"}, textOf(node))
}

func blackboardCandidate(node *Node, path string, paths map[*Node]string, reported map[string]bool) (string, string) {
	parent := node.Parent
	if parent == nil || (parent.Name != "msub" && parent.Name != "msup" && parent.Name != "msubsup") {
		return "blackboard-operator", path
	}
	parentElements := parent.Elements()
	if len(parentElements) == 0 || parentElements[0] != node {
		return "blackboard-operator", path
	}
	parentPath := paths[parent]
	if reported[parentPath] {
		return "", ""
	}
	return "blackboard-operator", parentPath
}

func scriptKind(node *Node) string {
	if node.Name != "msup" && node.Name != "msubsup" {
		return ""
	}
	elements := node.Elements()
	if len(elements) == 0 || !isScriptBase(elements[0]) {
		return ""
	}
	if len(elements) > 1 && isTwoOrThreeSubscript(elements[1]) && !nextSiblingIsOpenParen(node) {
		return ""
	}
	return "script"
}

func isScriptBase(node *Node) bool {
	if node.Name != "mi" {
		return false
	}
	runes := []rune(textOf(node))
	if len(runes) != 1 {
		return false
	}
	r := runes[0]
	return unicode.IsUpper(r) || (r >= 0x2100 && r <= 0x214F) || (r >= 0x1D400 && r <= 0x1D7FF)
}

func isTwoOrThreeSubscript(node *Node) bool {
	if node.Name != "mn" {
		return false
	}
	value := textOf(node)
	return value == "2" || value == "3"
}

func nextSiblingIsOpenParen(node *Node) bool {
	if node.Parent == nil {
		return false
	}
	siblings := node.Parent.Elements()
	index := indexIn(siblings, node)
	if index < 0 || index+1 >= len(siblings) {
		return false
	}
	next := siblings[index+1]
	return next.Name == "mo" && textOf(next) == "("
}

func barKind(node *Node) string {
	if hasEmptySlotNorm(node) {
		return "bar"
	}
	if isBar(node) && !isMatchedBarPair(node) {
		return "bar"
	}
	return ""
}

func isBar(node *Node) bool {
	return node != nil && node.Name == "mo" && slices.Contains([]string{"|", "‖", "∣", "∥"}, textOf(node))
}

func isMatchedBarPair(node *Node) bool {
	parent := node.Parent
	if parent == nil || parent.Name != "mrow" {
		return false
	}
	elements := parent.Elements()
	if len(elements) < 2 || !isBar(elements[0]) || !isBar(elements[len(elements)-1]) {
		return false
	}
	return node == elements[0] || node == elements[len(elements)-1]
}

func hasEmptySlotNorm(node *Node) bool {
	if node.Name != "mrow" {
		return false
	}
	elements := node.Elements()
	if len(elements) < 2 || !isBar(elements[0]) || !isBar(elements[len(elements)-1]) {
		return false
	}
	for _, inner := range elements[1 : len(elements)-1] {
		if inner.Name == "mo" && slices.Contains([]string{"·", "⋅", "∙"}, textOf(inner)) {
			return true
		}
	}
	return false
}

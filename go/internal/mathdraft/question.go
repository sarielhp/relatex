// Package mathdraft asks a model to name concepts for ambiguous parts of formulas and turns
// its answers into validated model-drafted math meaning entries (decision 207).
package mathdraft

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/mathexport"
)

// contextLimit is the number of runes of paragraph context shown for one formula.
const contextLimit = 1500

// Candidate is one ambiguous node of a formula.
type Candidate struct {
	Path, Kind, Text string
	Rejected         []string // concepts the author rejected for it
}

// Question is one formula and the context the model sees about it.
type Question struct {
	Formula    string
	TeX        string
	MathML     string
	Context    string
	Candidates []Candidate
}

// contextFor returns the paragraph context of the math node mathID, marking the formula with
// [[ ... ]], or the nearest preceding paragraph's text for display math outside any content span.
func contextFor(nodes map[string]any, order []string, mathID string) string {
	for _, id := range order {
		content, ok := nodeContent(nodes[id])
		if !ok || !contentHoldsMath(content, mathID) {
			continue
		}
		return clipAround(renderContent(content, nodes, mathID))
	}
	return precedingContext(nodes, order, mathID)
}

// nodeContent returns the content spans of a paragraph-like node.
func nodeContent(value any) ([]any, bool) {
	node, ok := value.(map[string]any)
	if !ok {
		return nil, false
	}
	content, ok := node["content"].([]any)
	return content, ok && content != nil
}

// contentHoldsMath reports whether content has a math span pointing at mathID.
func contentHoldsMath(content []any, mathID string) bool {
	for _, item := range content {
		span, ok := item.(map[string]any)
		if ok && spanString(span, "type") == "math" && spanString(span, "node") == mathID {
			return true
		}
	}
	return false
}

// precedingContext returns the text of the nearest content-bearing node before mathID.
func precedingContext(nodes map[string]any, order []string, mathID string) string {
	position := -1
	for index, id := range order {
		if id == mathID {
			position = index
			break
		}
	}
	if position < 0 {
		return ""
	}
	for index := position - 1; index >= 0; index-- {
		content, ok := nodeContent(nodes[order[index]])
		if !ok {
			continue
		}
		return clipAround(renderContent(content, nodes, ""))
	}
	return ""
}

// renderContent renders the spans of one paragraph, leaving out the target formula's mark when
// targetID is empty.
func renderContent(content []any, nodes map[string]any, targetID string) string {
	var out strings.Builder
	for _, item := range content {
		span, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if spanString(span, "type") == "math" {
			id := spanString(span, "node")
			formula, _ := nodes[id].(map[string]any)
			out.WriteString(renderFormula(formula, id == targetID && targetID != ""))
			continue
		}
		if text, ok := span["text"].(string); ok {
			out.WriteString(text)
		}
	}
	return strings.TrimSpace(out.String())
}

// renderFormula renders one formula as $tex$ when its TeX is verified, else [formula], marking
// it with [[ ... ]] when mark is set.
func renderFormula(node map[string]any, mark bool) string {
	inner := " [formula] "
	if tex, ok := verifiedTeX(node); ok {
		inner = " $" + tex + "$ "
	}
	if mark {
		return "[[" + inner + "]]"
	}
	return inner
}

// verifiedTeX returns the math node's verified author TeX.
func verifiedTeX(node map[string]any) (string, bool) {
	tex, ok := node["tex"].(map[string]any)
	if !ok || tex["status"] != "verified" {
		return "", false
	}
	text, _ := tex["text"].(string)
	return text, text != ""
}

// clipAround clips text to contextLimit runes around the [[ mark.
func clipAround(text string) string {
	runes := []rune(text)
	if len(runes) <= contextLimit {
		return text
	}
	before, _, found := strings.Cut(text, "[[")
	center := 0
	if found {
		center = utf8.RuneCountInString(before)
	}
	start := max(center-(contextLimit-2)/2, 0)
	if start+contextLimit > len(runes) {
		start = len(runes) - contextLimit
	}
	return string(runes[start : start+contextLimit])
}

// orderedNodeIDs lists node IDs in document order: block_order, each block's descendants by
// children, then any remaining nodes by name.
func orderedNodeIDs(document map[string]any, nodes map[string]any) []string {
	order := []string{}
	seen := map[string]bool{}
	var visit func(string)
	visit = func(id string) {
		if seen[id] {
			return
		}
		if _, ok := nodes[id]; !ok {
			return
		}
		seen[id] = true
		order = append(order, id)
		block, _ := nodes[id].(map[string]any)
		children, _ := block["children"].([]any)
		for _, child := range children {
			if childID, ok := child.(string); ok {
				visit(childID)
			}
		}
	}
	if blocks, ok := document["block_order"].([]any); ok {
		for _, block := range blocks {
			if blockID, ok := block.(string); ok {
				visit(blockID)
			}
		}
	}
	remaining := make([]string, 0, len(nodes))
	for id := range nodes {
		if !seen[id] {
			remaining = append(remaining, id)
		}
	}
	slices.Sort(remaining)
	for _, id := range remaining {
		visit(id)
	}
	return order
}

// spanString returns a string field of a raw document object.
func spanString(object map[string]any, key string) string {
	if s, ok := object[key].(string); ok {
		return s
	}
	if object[key] == nil {
		return ""
	}
	return fmt.Sprint(object[key])
}

// nodeText is the plain text of a MathML node and its descendants.
func nodeText(node *mathexport.Node) string {
	if node == nil {
		return ""
	}
	parts := append([]string{}, node.Texts()...)
	for _, descendant := range node.Descendants() {
		parts = append(parts, descendant.Texts()...)
	}
	return strings.TrimSpace(strings.Join(parts, ""))
}

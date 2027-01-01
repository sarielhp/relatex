package mathexport

import (
	"slices"
	"strings"
)

// groupFences groups each matched pair of fixed fences with what it encloses in an mrow
// (decision 100). Only fences TeX fixed (stretchy="false", explicit lspace and rspace) pair, and
// only around operators that cannot stretch: their form and spacing then stay what they were.
func groupFences(row *Node) {
	children := row.Elements()
	pairs := fencePairs(children)
	// A row that is one pair already groups it.
	if closing, ok := pairs[0]; ok && closing == len(children)-1 && row.Name == "mrow" {
		delete(pairs, 0)
	}
	if len(pairs) > 0 {
		row.setElements(regroup(row, children, pairs, 0, len(children)))
	}
	for _, node := range append([]*Node{row}, row.Elements()...) {
		groupSetBuilder(node)
	}
}

// groupSetBuilder groups a braced set with one top-level separator into a
// set-builder row: { left separator right }.
func groupSetBuilder(node *Node) {
	children := node.Elements()
	last := len(children) - 1
	if node.Name != "mrow" || last < 4 ||
		fenceRole(children[0]) != "open" || tokenString(children[0]) != "{" ||
		fenceRole(children[last]) != "close" || tokenString(children[last]) != "}" {
		return
	}
	separator := -1
	for index := 1; index < last; index++ {
		child := children[index]
		if child.Name == "mo" && slices.Contains([]string{"|", "∣", ":"}, tokenString(child)) {
			if separator >= 0 {
				return
			}
			separator = index
		}
	}
	if separator < 0 || separator == 1 || separator == last-1 {
		return
	}
	if separator == 2 && last == 4 {
		return
	}
	left := setBuilderSide(node, children[1:separator])
	right := setBuilderSide(node, children[separator+1:last])
	node.setElements([]*Node{children[0], left, children[separator], right, children[last]})
}

// setBuilderSide returns a single node as-is and wraps several nodes in an mrow.
func setBuilderSide(parent *Node, elements []*Node) *Node {
	if len(elements) == 1 {
		return elements[0]
	}
	side := &Node{Name: "mrow", Parent: parent}
	side.setElements(elements)
	return side
}

// fencePairs are the matched pairs, opening index => closing index; a closing fence that
// matches no open one ends every pair still open. One with a script ends its pair, which gets no row: the bracket behind it closes the one
// before, (1 + (b)²c) (papers6/1388).
func fencePairs(children []*Node) map[int]int {
	pairs := map[int]int{}
	open := []int{}
	for index, child := range children {
		role, sign := fenceRole(child), child
		if core := operatorCore(child); role == "" && core != nil && fenceRole(core) == "close" {
			role, sign = "scripted", core
		}
		switch role {
		case "open":
			open = append(open, index)
		case "close", "scripted":
			if len(open) == 0 || speechPairs[tokenString(children[open[len(open)-1]])] != tokenString(sign) {
				open = open[:0]
				continue
			}
			opened := open[len(open)-1]
			open = open[:len(open)-1]
			if role == "close" && fixedInside(children[opened+1:index]) {
				pairs[opened] = index
			}
		}
	}
	return pairs
}

func fenceRole(node *Node) string {
	if node.Name != "mo" || node.Get("stretchy") != "false" || !node.Has("lspace") || !node.Has("rspace") {
		return ""
	}
	text := tokenString(node)
	if _, ok := speechPairs[text]; ok {
		return "open"
	}
	for _, closing := range speechPairs {
		if closing == text {
			return "close"
		}
	}
	return ""
}

func fixedInside(nodes []*Node) bool {
	for _, node := range nodes {
		core := operatorCore(node)
		if core != nil && core.Get("stretchy") != "false" && strings.Contains(speechStretchy, tokenString(core)) {
			return false
		}
	}
	return true
}

func operatorCore(node *Node) *Node {
	for node != nil {
		if node.Name == "mo" {
			return node
		}
		if !baseWrapper(node) {
			return nil
		}
		node = node.Elements()[0]
	}
	return nil
}

func regroup(row *Node, children []*Node, pairs map[int]int, start, stop int) []*Node {
	result := []*Node{}
	for index := start; index < stop; {
		closing, ok := pairs[index]
		if !ok {
			result = append(result, children[index])
			index++
			continue
		}
		group := &Node{Name: "mrow", Parent: row}
		inner := append([]*Node{children[index]}, regroup(group, children, pairs, index+1, closing)...)
		group.setElements(append(inner, children[closing]))
		result = append(result, group)
		index = closing + 1
	}
	return result
}

// setElements replaces the node's children with these elements.
func (n *Node) setElements(elements []*Node) {
	n.Children = slices.Clone(elements)
	for _, child := range n.Children {
		child.Parent = n
	}
}

// MathCAT can treat a parenthesized expression before an upright letter
// in a table as chemistry, reading (1−λ)C as just "1 C" (sample 82).
// Ask for a literal reading of the simple arithmetic group only.
func protectCellArithmetic(row *Node) {
	children := row.Elements()
	for index, next := range children {
		if index == 0 || next.Name != "mi" || next.Get("mathvariant") != "normal" {
			continue
		}
		word := tokenString(next)
		if len(word) != 1 || word[0] < 'A' || word[0] > 'Z' {
			continue
		}
		group := children[index-1]
		if !simpleArithmetic(group) {
			continue
		}
		for ancestor := row; ancestor != nil; ancestor = ancestor.Parent {
			if ancestor.Name == "mtd" {
				group.SetAttribute("intent", ":literal")
				break
			}
		}
	}
}

func simpleArithmetic(group *Node) bool {
	if group.Name != "mrow" || len(group.Attrs) != 0 {
		return false
	}
	parts := group.Elements()
	if len(parts) != 5 || parts[0].Name != "mo" || tokenString(parts[0]) != "(" || parts[4].Name != "mo" || tokenString(parts[4]) != ")" {
		return false
	}
	for _, part := range parts {
		if part.Has("intent") || part.Has("arg") || len(part.Elements()) != 0 {
			return false
		}
	}
	operand := func(n *Node) bool { return digits(n) || oneCharacter(n) }
	return operand(parts[1]) && operand(parts[3]) && parts[2].Name == "mo" &&
		slices.Contains([]string{"+", "−", "×", "="}, tokenString(parts[2]))
}

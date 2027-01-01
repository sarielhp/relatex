package mathexport

import "slices"

// A group of inference rules (mathpartir's mathpar) is a paragraph of formulas: TeX sets as many on a line as fit, each line in the middle.
// The collector writes them behind each other in one piece of a box as wide as TeX's paragraph, among blanks for what the rules paint at their
// places. On the page they stood in one line, three screens wide (books/0007). wrapRules leaves the rules alone in the formula, and a
// browser that lays out single pieces of a formula breaks their line as TeX does (RuleGroupCSS); in any other the line scrolls as before.

const (
	rulesClass = "rules"
	ruleClass  = "rule"
	// ruleGap is the least space between two rules, in points: 1 em.
	ruleGap = 9.9
)

// RuleGroupCSS lets the rules of a group wrap.
const RuleGroupCSS = `@supports (display: inline math) {
  .display_math math:has(> .rules) { display: block; text-align: center; }
  math:has(> .rules):not(.display_math *, .table-scroll *), [data-wide]:not(.table-scroll *):has(> math > .rules) { display: inline; overflow: visible; }
  .rules:not(.table-scroll *) { display: inline; white-space: normal; }
  .rules:not(.table-scroll *) > .rule { display: inline math; vertical-align: middle; margin: .6em 1.2em; }
  .rules:not(.table-scroll *) > mspace { display: none; }
}
`

// wrapRules sets the rules of a group that TeX may have broken as the formula's only content.
func wrapRules(root *Node) {
	rules, spaces := groupOf(root)
	if len(rules) < 2 {
		return
	}
	parts := []*Node{}
	for index, pieces := range rules {
		rule := &Node{Name: "mstyle"}
		rule.SetAttribute("class", ruleClass)
		rule.SetAttribute("displaystyle", "true")
		rule.SetAttribute("scriptlevel", "0")
		rule.setElements(pieces)
		if index > 0 {
			parts = append(parts, spaces[index-1])
		}
		parts = append(parts, rule)
	}
	group := &Node{Name: "mrow"}
	group.SetAttribute("class", rulesClass)
	group.setElements(parts)
	root.setElements([]*Node{group})
}

// groupOf are the rules of a group whose line is wider than its box, TeX having broken it, and the spaces between them. A group that may go
// over pages (mathparpagebreakable) is a formula of a paragraph of its own, without a box: each of its rules is one box with a fraction.
func groupOf(root *Node) (rules [][]*Node, spaces []*Node) {
	if root.Get("display") != "block" {
		rules, spaces = rulesOf(root)
		if slices.ContainsFunc(rules, func(rule []*Node) bool { return len(rule) != 1 || !boxedRule(rule[0]) }) {
			return nil, nil
		}
		return rules, spaces
	}
	box := displayLine(root)
	if box == nil || !plainRowsAbove(box, root) {
		return nil, nil
	}
	rules, spaces = rulesOf(heldPiece(box))
	if size, _ := sizeOf(box); lineWidth(rules, spaces) <= size.width {
		return nil, nil
	}
	return rules, spaces
}

// boxedRule is whether a piece of a line is a box with a fraction in it.
func boxedRule(piece *Node) bool {
	return piece.Name == "mpadded" && slices.ContainsFunc(piece.Descendants(), func(node *Node) bool { return node.Name == "mfrac" })
}

// plainRowsAbove reports whether nothing but rows without attributes stands between a box and its formula.
func plainRowsAbove(box, root *Node) bool {
	up := box.Parent
	for up != nil && up != root && up.Name == "mrow" && len(up.Attrs) == 0 {
		up = up.Parent
	}
	return up == root
}

// heldPiece is the only piece of a box that shows something, nil when there are several or a piece has no place.
func heldPiece(box *Node) *Node {
	var held *Node
	for _, piece := range piecesOf(box) {
		if !hasInk(piece) {
			continue
		}
		if held != nil || !placed(piece) {
			return nil
		}
		held = piece
	}
	return held
}

// rulesOf are the rules of a line in display style and the wide spaces between them; none for any other line.
func rulesOf(line *Node) (rules [][]*Node, spaces []*Node) {
	if line == nil {
		return nil, nil
	}
	for first := true; first || line.Name == "mrow" && len(line.Attrs) == 0; first = false {
		children := line.Elements()
		if len(children) != 1 {
			return nil, nil
		}
		line = children[0]
	}
	if line.Name != "mstyle" || line.Get("displaystyle") != "true" || line.Get("scriptlevel") != "0" || len(line.Attrs) != 2 {
		return nil, nil
	}
	children := line.Elements()
	start := 0
	for index, child := range children {
		if width, _ := pointValue(child, "width"); child.Name == "mspace" && width >= ruleGap {
			rules, spaces, start = append(rules, children[start:index]), append(spaces, child), index+1
		}
	}
	rules = append(rules, children[start:])
	for _, rule := range rules {
		if len(rule) == 0 {
			return nil, nil
		}
	}
	return rules, spaces
}

// lineWidth is the width TeX measured of a line's boxes and spaces, 0 when a box states none.
func lineWidth(rules [][]*Node, spaces []*Node) float64 {
	total := 0.0
	for _, piece := range append(slices.Concat(rules...), spaces...) {
		width, stated := pointValue(piece, "width")
		if !stated {
			return 0
		}
		total += width
	}
	return total
}

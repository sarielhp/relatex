package mathwidth

import "github.com/sarielhp/relatex/internal/pagetree"

// mathReach estimates how far to the right of its start a MathML element prints. It is the element's width except where
// an mpadded declares less than it holds: the first line \lefteqn sets in an eqnarray has width 0 and runs over the
// columns after it, and its box scrolls when that line is wider than the page (papers2/0487).
func mathReach(n *pagetree.Node, style mathStyle) int {
	switch n.Name {
	case "math":
		block, _ := n.Attr("display")
		style.display = block == "block"
	case "mstyle":
		style = styled(n, style)
	case "mrow", "semantics", "mpadded":
	case "mtable":
		return tableReach(n, style)
	default:
		return mathWidth(n, style)
	}
	return max(mathWidth(n, style), rowReach(n, style))
}

// rowReach is how far the children of a row print, each from the end of the widths before it. An mpadded moves its
// content by its lspace.
func rowReach(n *pagetree.Node, style mathStyle) int {
	style.tall = style.tall || holdsTall(n)
	at, reach := 0, 0
	if n.Name == "mpadded" {
		at, _ = lengthOf(n, "lspace", style)
	}
	for _, child := range n.Children {
		reach = max(reach, at+mathReach(child, style))
		at += mathWidth(child, style)
	}
	return reach
}

// tableReach is how far a table prints. A cell is taken to stand at the right of its column, the farthest it can.
func tableReach(n *pagetree.Node, style mathStyle) int {
	inner, columns := tableColumns(n, style)
	reach := 0
	for _, row := range Elements(n) {
		end := 0
		for index, cell := range Elements(row) {
			end += columns[index]
			reach = max(reach, end, end-sumWidths(cell, inner)+rowReach(cell, inner))
		}
	}
	return reach
}

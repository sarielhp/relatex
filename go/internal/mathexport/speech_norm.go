package mathexport

import "slices"

// normBar is U+2016 DOUBLE VERTICAL LINE, what \| and \lVert/\rVert show.
const normBar = "‖"

// normBars groups a matched pair of plain norm bars with what it encloses as one fence pair
// (<mrow><mo fence="true" form="prefix" stretchy="false">‖</mo> … <mo …>‖</mo></mrow>), so a
// speech engine reads the norm even after an italic factor (ρ‖B^T…‖, papers5/1532). A collector
// fence, a lone bar and a scripted closing bar stay as they are, and a pair whose content would
// stretch (an unfixed fence inside) stays too: inside a new row that fence would stretch to the
// row instead of the whole formula.
func normBars(row *Node) {
	children := row.Elements()
	result := make([]*Node, 0, len(children))
	open := -1
	grouped := false
	for _, child := range children {
		switch {
		case plainNormBar(child):
			if open < 0 {
				open = len(result)
				result = append(result, child)
				continue
			}
			if !fixedInside(result[open+1:]) {
				result = append(result, child)
				open = -1
				continue
			}
			result = append(result[:open], normGroup(row, result[open], result[open+1:], child))
			open, grouped = -1, true
		case open >= 0 && scriptedBar(child, normBar):
			// The closing bar of \|x\|^2 is the base of a script: it ends the pair still open
			// but does not open another.
			result = append(result, child)
			open = -1
		default:
			result = append(result, child)
		}
	}
	if grouped {
		row.setElements(result)
	}
}

// plainNormBar is the double vertical line as an operator of its own: the token pass turns an mi
// into one with stretchy="false", and no other attribute may stand on it. A collector fence
// (\left\|, with fence, lspace and rspace) is not plain.
func plainNormBar(node *Node) bool {
	if node.Name != "mo" || tokenString(node) != normBar {
		return false
	}
	for _, attribute := range node.Attrs {
		if attribute.Name != "stretchy" || node.Get("stretchy") != "false" {
			return false
		}
	}
	return true
}

// normGroup is the new row around a pair, its bars marked prefix and postfix. The fences inside
// the pair group as they would in the row it came from.
func normGroup(row, open *Node, content []*Node, closing *Node) *Node {
	group := &Node{Name: "mrow", Parent: row}
	group.setElements(append([]*Node{open}, append(slices.Clone(content), closing)...))
	setNormBar(open, "prefix")
	setNormBar(closing, "postfix")
	groupFences(group)
	return group
}

// setNormBar marks one bar of a pair; form says whether it opens or closes the norm.
func setNormBar(node *Node, form string) {
	node.SetAttribute("fence", "true")
	node.SetAttribute("form", form)
	node.SetAttribute("stretchy", "false")
}

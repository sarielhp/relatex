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
//
// A norm in a norm, ‖‖x‖_a + ‖y‖_b‖, pairs from the inside: a bar behind another one or behind an operator opens a further pair. The inner
// one gets a row of its own also where a script stands on its closing bar, and so does the norm of a dot beside other things: the plus behind
// ‖⋅‖² was heard as "positive" (papers5/1463).
func normBars(row *Node) {
	children := row.Elements()
	result := make([]*Node, 0, len(children))
	open := []int{}
	grouped := false
	for _, child := range children {
		plain := plainNormBar(child)
		if !plain && !scriptedBar(child, normBar) || !plain && len(open) == 0 {
			result = append(result, child)
			continue
		}
		if plain && (len(open) == 0 || opensInner(result, open[len(open)-1])) {
			open = append(open, len(result))
			result = append(result, child)
			continue
		}
		from := open[len(open)-1]
		open = open[:len(open)-1]
		switch {
		case !fixedInside(result[from+1:]) || !plain && len(open) == 0 && (len(children) < 4 || !onlyDot(result[from+1:])):
			// The closing bar of \|x\|^2 is the base of a script: it ends the pair still open but does not open another.
			result = append(result, child)
		case plain:
			result = append(result[:from], normGroup(row, result[from], result[from+1:], child))
			grouped = true
		default:
			group := &Node{Name: "mrow", Parent: row}
			group.setElements(append(slices.Clone(result[from:]), child))
			result = append(result[:from], group)
			grouped = true
		}
	}
	if grouped {
		row.setElements(result)
	}
}

// onlyDot tells that a norm holds nothing but the dot that stands for its argument.
func onlyDot(content []*Node) bool {
	return len(content) == 1 && among(signOf(content[0]), "⋅·•")
}

// opensInner tells that a bar behind these elements, of which the one at the place is an open bar, opens a norm in the norm: it stands
// directly behind that bar, or behind an operator that has a term before it. ‖⋅‖ is a norm of a dot.
func opensInner(nodes []*Node, open int) bool {
	inner := slices.DeleteFunc(slices.Clone(nodes[open+1:]), func(node *Node) bool { return node.Name == "mspace" })
	if len(inner) == 0 {
		return true
	}
	last := inner[len(inner)-1]
	return len(inner) > 1 && last.Name == "mo" && signOf(last) != "" && !among(signOf(last), ")]}⟩⌋⌉|∣‖!⋅·…⋯\u2061\u2062\u2063")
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

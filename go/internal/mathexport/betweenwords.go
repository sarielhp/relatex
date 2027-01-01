package mathexport

import "slices"

// A text and a space count as room in MathML, and a row of nothing else but one sign is a sign itself: the browser then puts the room of
// that sign at the ends of the row, and "area = width" stood without it (Chrome, MathML Core "embellished operators").

// roomBetweenWords gives the only sign of a row of words its room as margins. The style sheet does that for a row that may break.
func roomBetweenWords(root *Node) {
	for _, row := range append([]*Node{root}, root.Descendants()...) {
		if !grouping(row) || row.Get("class") == breaksClass {
			continue
		}
		piece := signAmongWords(row.Elements())
		if piece == nil {
			continue
		}
		sign := coreSign(piece)
		before, first := signSpace(sign, "lspace")
		after, second := signSpace(sign, "rspace")
		if !first || !second || before == 0 && after == 0 {
			continue
		}
		sign.SetAttribute("lspace", "0")
		sign.SetAttribute("rspace", "0")
		appendStyle(piece, "margin-inline:"+emText(before)+" "+emText(after))
	}
}

func grouping(node *Node) bool {
	return slices.Contains([]string{"mrow", "mstyle", "mpadded", "mphantom"}, node.Name)
}

// signAmongWords is the one piece of a row that is no text and no space, when that is a sign, beside at least one text; nil otherwise.
func signAmongWords(pieces []*Node) *Node {
	var found *Node
	for _, piece := range pieces {
		if spaceLike(piece) {
			continue
		}
		if found != nil || coreSign(piece) == nil {
			return nil
		}
		found = piece
	}
	if len(pieces) < 2 {
		return nil
	}
	return found
}

// spaceLike is whether MathML takes a node for a space: a text, a space, or a row of them.
func spaceLike(node *Node) bool {
	return node.Name == "mtext" || node.Name == "mspace" ||
		grouping(node) && !slices.ContainsFunc(node.Elements(), func(child *Node) bool { return !spaceLike(child) })
}

// coreSign is the sign a piece is, or has something over, under or beside; nil when it is none.
func coreSign(piece *Node) *Node {
	for slices.Contains(scripted, piece.Name) && len(piece.Elements()) > 0 {
		piece = piece.Elements()[0]
	}
	if piece.Name != "mo" {
		return nil
	}
	return piece
}

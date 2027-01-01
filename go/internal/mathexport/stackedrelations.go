package mathexport

import "slices"

// Papers build ≲ of their own from a < and a ∼, one over the other: in a table of two rows (\la and \ga of the journals of astronomy), or in
// boxes raised and lowered. Speech read a table with two rows, or "greater than, tilde", and the browser set the two far apart. The page
// has the one sign. A column of two relations between brackets is a column.
var stackedRelations = map[string]string{"<∼": "≲", ">∼": "≳", "<≈": "⪅", ">≈": "⪆", "≺∼": "≾", "≻∼": "≿"}

// joinStackedTable writes a table of these two signs as one sign; it reports whether it was one.
func joinStackedTable(table *Node) bool {
	upper, lower := onlyCell(table, 0), onlyCell(table, 1)
	if upper == nil || lower == nil || len(table.Elements()) != 2 || aloneInBrackets(table) {
		return false
	}
	return joinStacked(table, loneOperator(upper), loneOperator(lower))
}

// aloneInBrackets: a relation has something beside it, which nothing between two brackets has. A pmatrix has spaces back there.
func aloneInBrackets(table *Node) bool {
	if table.Parent == nil {
		return false
	}
	row := slices.DeleteFunc(slices.Clone(table.Parent.Elements()), func(part *Node) bool { return part.Name == "mspace" })
	at := slices.Index(row, table)
	return at > 0 && at+1 < len(row) && row[at-1].Get("fence") == "true" && row[at+1].Get("fence") == "true"
}

// joinStackedBoxes writes the two signs in boxes, the first without width and the second below the line, as one sign.
func joinStackedBoxes(row *Node) bool {
	joined := false
	parts := row.Elements()
	for index := 0; index < len(parts); index++ {
		if parts[index].Name != "mpadded" {
			continue
		}
		next := index + 1
		for next < len(parts) && parts[next].Name == "mspace" {
			next++
		}
		if next == len(parts) || parts[next].Name != "mpadded" {
			continue
		}
		width, sized := pointValue(parts[index], "width")
		offset, _ := pointValue(parts[next], "voffset")
		if sized && width == 0 && offset < 0 && joinStacked(parts[index], loneOperator(parts[index]), loneOperator(parts[next])) {
			parts = append(parts[:index+1:index+1], parts[next+1:]...)
			row.setElements(parts)
			joined = true
		}
	}
	return joined
}

// joinStacked turns an element into the one sign of two; it leaves it as it is when there is none.
func joinStacked(node, upper, lower *Node) bool {
	if upper == nil || lower == nil || upper.Get("mathcolor") != lower.Get("mathcolor") {
		return false
	}
	sign, ok := stackedRelations[tokenString(upper)+tokenString(lower)]
	if !ok {
		return false
	}
	node.Name, node.Attrs = "mo", nil
	node.SetAttribute("lspace", "0")
	node.SetAttribute("rspace", "0")
	if color := upper.Get("mathcolor"); color != "" {
		node.SetAttribute("mathcolor", color)
	}
	node.setElements(nil)
	node.SetText(sign)
	return true
}

// loneOperator is the operator that is all of an element beside space; nil for any other content.
func loneOperator(node *Node) *Node {
	var found *Node
	for _, leaf := range node.Descendants() {
		switch {
		case len(leaf.Elements()) > 0 || leaf.Name == "mspace":
		case leaf.Name != "mo" || found != nil:
			return nil
		default:
			found = leaf
		}
	}
	return found
}

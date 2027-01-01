package mathexport

import "slices"

// placeholderDots are the dots that stand for an argument, |⋅|.
const placeholderDots = "⋅·"

// placeholderLengths sets the absolute value of an open place, |⋅|, in a row of its own where it has something beside it. MathCAT gives up on
// all that the brackets around it hold, (τ|⋅|^s), and Orca then says "math" for the whole formula (papers3/0765); with the row it is read.
// A bar behind an odd number of others closes a length: in |a|⋅|b| the dot is a product.
func placeholderLengths(row *Node) bool {
	children := printedElements(row)
	changed, before := false, 0
	for at := 0; at+2 < len(children); at++ {
		if at > 0 && fenceSign(children[at-1]) == "|" {
			before++
		}
		if before%2 == 1 || !placeholderBars(children[at:at+3]) || len(children) == 3 || at > 0 && openPlace(children[at-1]) ||
			at+3 < len(children) && openPlace(children[at+3]) || slices.ContainsFunc(children[at:at+3], growsWithRow) {
			continue
		}
		wrap(row, children[at], children[at+2])
		changed = true
		at += 2
		before++
	}
	return changed
}

// placeholderRow tells that an element is such a row.
func placeholderRow(node *Node) bool {
	return node.Name == "mrow" && placeholderBars(printedElements(node))
}

func printedElements(node *Node) []*Node {
	return slices.DeleteFunc(slices.Clone(node.Elements()), func(child *Node) bool { return child.Name == "mspace" })
}

func placeholderBars(nodes []*Node) bool {
	return len(nodes) == 3 && fenceSign(nodes[0]) == "|" && !slices.Contains(speechScripts, nodes[0].Name) && openPlace(nodes[1]) && fenceSign(nodes[2]) == "|"
}

func openPlace(node *Node) bool {
	return node.Name == "mo" && among(tokenString(node), placeholderDots)
}

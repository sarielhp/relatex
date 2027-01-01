package mathexport

import "slices"

// typedNorms joins the two bars that close a norm typed as four single ones, "||f||_p", where the last one carries the script: both become the
// base of the script, and the norm a row of its own. MathCAT reads four bars side by side as a norm, but with the script on the last one alone
// it hears "the absolute value of the absolute value of f; sub p" (decision 215, amendment 2026-12-27). It reports whether it joined any. The
// bars have no space of their own and the script keeps the box that places it, so nothing looks different.
func typedNorms(row *Node) bool {
	children := row.Elements()
	result := make([]*Node, 0, len(children))
	changed := false
	for _, child := range children {
		result = append(result, child)
		before := len(result) - 2
		if before < 3 || !scriptedBar(child, "|") || !closeBar(result[before]) {
			continue
		}
		open := lastTypedPair(result[:before])
		// Behind an odd number of bars the pair ends one length and starts another, |x||y||_0.
		if open < 0 || barsIn(result[:open], "|")%2 == 1 || !encloses(result[:before+1], open+1) {
			continue
		}
		bar := operatorCore(child)
		if !closeBar(bar) {
			continue
		}
		joinBars(result[before], bar)
		group := &Node{Name: "mrow", Parent: row}
		group.setElements(append(slices.Clone(result[open:before]), child))
		result = append(result[:open], group)
		changed = true
	}
	if changed {
		row.setElements(result)
	}
	return changed
}

// closeBar tells that a node is a bar that neither stretches nor has a space beside it.
func closeBar(node *Node) bool {
	return signOf(node) == "|" && node.Get("stretchy") == "false" && node.Get("lspace") == "0" && node.Get("rspace") == "0" && !node.Has("intent")
}

// openBar is closeBar for the first bar of a norm, which can have a space before it, "+ ||f||"; it keeps it at the start of a row.
func openBar(node *Node) bool {
	return signOf(node) == "|" && node.Get("stretchy") == "false" && node.Has("lspace") && node.Get("rspace") == "0" && !node.Has("intent")
}

// lastTypedPair is the place of the last two bars side by side, -1 when another bar comes behind them or there are none.
func lastTypedPair(nodes []*Node) int {
	last := -1
	for index, node := range slices.Backward(nodes) {
		if signOf(scriptCore(node)) == "|" {
			last = index
			break
		}
	}
	if last < 1 || !closeBar(nodes[last]) || !openBar(nodes[last-1]) {
		return -1
	}
	return last - 1
}

// joinBars sets the first bar before the second one, in a row in the second one's place.
func joinBars(first, second *Node) {
	holder := second.Parent
	parts := holder.Elements()
	pair := &Node{Name: "mrow", Parent: holder}
	parts[slices.Index(parts, second)] = pair
	pair.setElements([]*Node{first, second})
	holder.setElements(parts)
}

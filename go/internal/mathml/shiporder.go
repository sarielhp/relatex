package mathml

// shippedOrders are the places of an element's children in the order TeX ships them, where that is not the order MathML writes
// them in: TeX stacks scripts, limits and marks from the top down, and sets a root's index before the root.
var shippedOrders = map[string][]int{"msubsup": {0, 2, 1}, "munderover": {2, 0, 1}, "mover": {1, 0}, "mroot": {1, 0}}

// shippedChildren are the element children of a node in the order TeX ships them.
func shippedChildren(node *Node) []*Node {
	children, order := node.Elements(), shippedOrders[node.Name]
	if isCancelledTo(node) {
		order = []int{1, 0} // \cancelto sets the target before the part
	}
	if len(order) == 0 || len(order) != len(children) {
		return children
	}
	shipped := make([]*Node, len(children))
	for place, child := range order {
		shipped[place] = children[child]
	}
	return shipped
}

// isCancelledTo is whether a node is what \cancelto writes (arrowstrokes.go).
func isCancelledTo(node *Node) bool {
	children := node.Elements()
	return node.Name == "msup" && len(children) == 2 && children[0].Name == StrikeElement && children[0].Attr("notation") == StrikeArrow
}

// shippedTokens are the elements without element children in the order TeX ships them.
func shippedTokens(node *Node) []*Node {
	children := shippedChildren(node)
	if len(children) == 0 {
		return []*Node{node}
	}
	tokens := []*Node{}
	for _, child := range children {
		tokens = append(tokens, shippedTokens(child)...)
	}
	return tokens
}

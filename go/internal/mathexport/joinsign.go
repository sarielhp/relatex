package mathexport

// doubledName is the name of a double bar that joins and of one of two slashes, X//N.
func doubledName(sign *Node) string {
	if signOf(sign) == "/" {
		if signOf(beside(sign, -1)) == "/" || signOf(beside(sign, 1)) == "/" {
			return slashSign
		}
		return ""
	}
	if joinsParts(sign) {
		return joinSign
	}
	return ""
}

// joinsParts tells that the double bar with room on both sides is no statement that two lines are parallel: it stands behind an equals sign or
// a place it is stored in, c = a ∥ b, among the arguments of a function, H(m ∥ r) and D(P ∥ Q), or beside another one, a ∥ b ∥ c. What it does
// there, join two strings or run two processes, the formula does not say, so it is read as the sign it is (papers3/0843).
func joinsParts(bar *Node) bool {
	for _, step := range []int{-1, 1} {
		depth := 0
		for node := beside(bar, step); node != nil; node = beside(node, step) {
			sign := signOf(scriptCore(node))
			if depth += step * bracketStep(node); depth < 0 {
				if step < 0 && isArgumentOf(beside(node, -1)) {
					return true
				}
				break
			}
			if depth == 0 && among(sign, "=≔≕←∥") {
				return true
			}
			if depth == 0 && among(sign, ",;⇒⟹⇔⟺∧∨") {
				break
			}
		}
	}
	return false
}

// isArgumentOf tells that a bracket right behind the node holds arguments: behind a letter or a word, not behind a sign.
func isArgumentOf(node *Node) bool {
	return node != nil && (scriptCore(node).Name != "mo" || signOf(node) == "\u2061")
}

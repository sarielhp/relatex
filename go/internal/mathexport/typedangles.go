package mathexport

// The brackets of ⟨∇⟩ typed as < and >, which MathCAT hears as two comparisons, "less than nabla is greater than" (papers2/0268, 137 formulas):
// they get the names that ⟨ and ⟩ have. A < is one where no comparison can stand: nothing is before it that could be less, or the > has an exponent.
const (
	openAngle = "left-angle-bracket"
	shutAngle = "right-angle-bracket"
)

// typedAngleName is the name of a < or a > that is a bracket, "" for a comparison.
func typedAngleName(sign *Node) string {
	outer := sign
	for isBase(outer) {
		outer = outer.Parent
	}
	switch signOf(sign) {
	case "<":
		if outer == sign && shutBy(outer) != nil {
			return openAngle
		}
	case ">":
		for open := beside(outer, -1); open != nil; open = beside(open, -1) {
			if signOf(open) == "<" {
				if shutBy(open) == outer {
					return shutAngle
				}
				return ""
			}
		}
	}
	return ""
}

// shutBy is the > of a typed bracket with its script, nil for a < that compares. No comparison has an exponent: in Λ<∇>^α<∇>^α both are brackets.
func shutBy(open *Node) *Node {
	shut := partnerAngle(open)
	if shut == nil || shut.Name != "msup" && !opensAngle(open) {
		return nil
	}
	return shut
}

// opensAngle tells that nothing stands before a < that could be compared: it is the first, or behind a sign or a typed ⟩.
func opensAngle(open *Node) bool {
	before := beside(open, -1)
	return before == nil || signOf(scriptCore(before)) == ">" && partnerOf(before) || among(signOf(before), "=≈∼≤≥≲≳≡+−-±⋅·×⊗⊕([{|‖∣,;:")
}

// partnerOf tells that a > closes a typed bracket.
func partnerOf(shut *Node) bool {
	for open := beside(shut, -1); open != nil; open = beside(open, -1) {
		if signOf(open) == "<" {
			return shutBy(open) == shut
		}
	}
	return false
}

// partnerAngle is the > that closes a typed bracket, with its script: the next one, no relation between them, and nothing behind it that could
// be compared unless it has a script.
func partnerAngle(open *Node) *Node {
	for node := beside(open, 1); node != nil; node = beside(node, 1) {
		sign := signOf(scriptCore(node))
		if sign == ">" {
			if after := beside(node, 1); beside(node, -1) != open && (scriptCore(node) != node || after == nil || signOf(after) != "") {
				return node
			}
			return nil
		}
		if among(sign, "<=≤≥≈≡∈") {
			return nil
		}
	}
	return nil
}

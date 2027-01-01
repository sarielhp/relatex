package mathexport

// openBarName is what the only bar in a bracket says that the line of a display leaves open, {(g, q) | g ∈ S, … \\ … }: the same as if it closed in
// the line, a property in braces and a condition behind a name. MathCAT hears "divides". "" for any other bar.
func openBarName(bar *Node) string {
	open := bracketAround(bar, -1)
	if open == nil || beside(open, 1) == bar || bracketAround(bar, 1) != nil || barsIn(levelBetween(open, nil), "|∣‖") != 1 {
		return ""
	}
	name := beside(open, -1)
	switch {
	case signOf(open) == "{" && !opensExpectation(open):
		if colonDivides(open, bar) {
			return ""
		}
		return builderBar
	case among(signOf(open), "{([") && !numberAlone(open, bar) && (takesExpectation(name) || namesFunction(name)):
		return conditionBar
	}
	return ""
}

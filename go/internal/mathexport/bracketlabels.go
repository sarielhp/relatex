package mathexport

import "slices"

// nameLabelsOfBrackets says what is raised on a closing round or square bracket and is no power as what it is: B(x)^𝖳 "transpose", (…)^T
// "super cap t", (V + W)^⊥ "perp", (…)^{diag} and (…)^{(i)} "super …", where MathCAT hears "to the cap t-th power" (decision 215, amendment
// 2026-12-27). The group from the opening bracket on holds the name.
func nameLabelsOfBrackets(row *Node) bool {
	changed := false
	for at := 0; at < len(row.Elements()); at++ {
		children := row.Elements()
		node := children[at]
		if node.Name != "msup" || node.Has("intent") || slices.ContainsFunc(node.Elements(), refersOutside) {
			continue
		}
		open, raised := openingOf(children, at), node.Elements()[1]
		if open < 0 || !among(signOf(children[open]), "([") || slices.ContainsFunc(children[open:at], refersOutside) || !fixedInside(children[open:at]) {
			continue
		}
		words := labelWords(raised)
		if words == "" {
			continue
		}
		word := bracketWords[signOf(children[open])]
		group := wrap(row, children[open], node)
		nameArgument("body", group.Elements()[1:at-open])
		if words == labelOnBracket || words == "$high" {
			nameArgument("high", []*Node{raised})
		}
		group.SetAttribute("intent", "_(_open,"+word+",$body,_close,"+word+","+words+")")
		at, changed = open, true
	}
	return changed
}

const labelOnBracket = "_super,$high,_end,_super"

// labelWords says such a raised part, "" for one that may be a power. The endings of ordinals have a rule of their own.
func labelWords(raised *Node) string {
	marks := flatParts(raised)
	switch {
	case len(marks) == 0:
		return ""
	case marksTranspose(marks):
		return "_transpose"
	case marksBase(marks):
		return "$high"
	case inBracketsWhole(marks):
		if !bracketsSaid(raised) {
			return ""
		}
		return "_super," + nameInBrackets(raised) + ",_end,_super"
	case len(marks) == 1 && printedText(marks) == "𝑇", beginsWithPerp(marks), isLongWord(marks):
		return labelOnBracket
	}
	return ""
}

// isLongWord tells a word that is no ending of an ordinal, (k + 1)^{th}.
func isLongWord(marks []*Node) bool {
	word := scriptWord(marks)
	if word == "" && len(marks) == 1 && isUprightWord(marks[0]) {
		word = plainText(marks[0])
	}
	return word != "" && !slices.Contains([]string{"st", "nd", "rd", "th"}, word)
}

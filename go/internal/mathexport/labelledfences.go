package mathexport

import (
	"slices"
	"strings"
	"unicode"
)

// A closing bar or square bracket with two scripts is the value between two places to MathCAT, F|_a^b "evaluated at b minus the same expression
// evaluated at a", and one with a lower script a value at a place. Neither is so where the raised script is a label, k[X]_μ^{(B)} and
// u|_{∂D}^{int}, nor where the bars are a norm with a dot or a gap in it, |⋅|_K. These are said as they are printed.

// nameLabelledFences names such rows, from the opening bracket or bar on, or the single bar with its scripts.
func nameLabelledFences(row *Node) bool {
	changed := false
	for at := 0; at < len(row.Elements()); at++ {
		children := row.Elements()
		node := children[at]
		if node.Name != "msub" && node.Name != "msubsup" || node.Has("intent") || slices.ContainsFunc(node.Elements(), refersOutside) {
			continue
		}
		parts := node.Elements()
		labelled := len(parts) == 3 && neverAnEnd(parts[2])
		switch sign := signOf(scriptCore(parts[0])); {
		case sign == "]" && labelled:
			open := openingOf(children, at)
			if open < 0 || slices.ContainsFunc(children[open:at], refersOutside) || !fixedInside(children[open:at]) {
				continue
			}
			group := wrap(row, children[open], node)
			nameArgument("body", group.Elements()[1:at-open])
			group.SetAttribute("intent", "_(_open,_bracket,$body,_close,_bracket,"+scriptWords(parts))
			at = open
		case sign == "|":
			open, words := emptyNorm(children, at)
			if open < 0 && (!labelled || endsLength(children, at)) {
				continue
			}
			if open < 0 {
				open, words = at, "_vertical,_line,"
			}
			group := wrap(row, children[open], node)
			group.SetAttribute("intent", "_("+words+scriptWords(parts))
			at = open
		default:
			continue
		}
		changed = true
	}
	return changed
}

// endsLength tells that a bar before the one with scripts is still open: both are those of one length, |x|_p^∗. A bar with scripts on the way closes
// the plain one before it, |x|_2 u|_D^{int}, or none, f|_a + u|_D^{int}.
func endsLength(children []*Node, at int) bool {
	open, closed, depth := false, 0, 0
	for node := beside(children[at], -1); node != nil; node = beside(node, -1) {
		if depth -= bracketStep(node); depth < 0 {
			break
		}
		switch {
		case depth > 0 || signOf(scriptCore(node)) != "|":
		case signOf(node) == "":
			closed++
		case closed > 0:
			closed--
		default:
			open = !open
		}
	}
	return open
}

// scriptWords says the scripts: a raised part that may be a number is a power.
func scriptWords(parts []*Node) string {
	lower := lowerWords(parts[1])
	switch {
	case len(parts) == 2:
		return lower + ")"
	case !neverAnEnd(parts[2]):
		nameArgument("high", parts[2:3])
		return lower + "," + raisedWords
	case inBracketsWhole(flatParts(parts[2])):
		return lower + ",_super," + nameInBrackets(parts[2]) + ",_end,_super)"
	}
	nameArgument("high", parts[2:3])
	return lower + ",_super,$high,_end,_super)"
}

// neverAnEnd tells that a raised part is a label and no upper place: in round or square brackets, a word, or signs alone but ∞.
func neverAnEnd(raised *Node) bool {
	marks := flatParts(raised)
	if len(marks) == 0 || inBracketsWhole(marks) {
		return len(marks) > 0 && bracketsSaid(raised)
	}
	if len(marks) == 1 && isUprightWord(marks[0]) {
		return !slices.Contains([]string{"max", "min", "end"}, plainText(marks[0]))
	}
	return !slices.ContainsFunc(marks, func(mark *Node) bool {
		sign := []rune(plainText(mark))
		return len(mark.Elements()) > 0 || len(sign) != 1 || sign[0] == '∞' || unicode.IsLetter(sign[0]) || unicode.IsDigit(sign[0])
	})
}

// emptyNorm finds the bars before a bar with scripts that hold nothing but a dot or a gap with it, |⋅|_K and || ||_F, and the words for all
// of them; -1 for other bars.
func emptyNorm(children []*Node, at int) (open int, words string) {
	marks, gap := "", false
	for open = at - 1; open >= 0; open-- {
		sign := signOf(children[open])
		if children[open].Name == "mspace" && marks != "" && marks != "|" {
			break
		}
		gap = gap || children[open].Name == "mspace"
		if children[open].Name == "mspace" || sign == "|" || sign == "⋅" {
			marks = sign + marks
			continue
		}
		break
	}
	switch {
	case marks == "|⋅" || marks == "|" && gap:
		words = "_vertical,_line,"
	case marks == "||⋅|" || marks == "|||" && gap:
		words = "_double,_vertical,_line,"
	default:
		return -1, ""
	}
	dot := ""
	if strings.Contains(marks, "⋅") {
		dot = "_dot,"
	}
	return open + 1, words + dot + words
}

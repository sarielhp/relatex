package mathexport

import (
	"slices"
	"strings"
)

// One capital at the foot of a bar may be a point or a value, df|_P, or a set, σ|_U: the formula alone does not tell. The paper does where
// it writes x ∈ U or U ⊂ X elsewhere.

// PaperLetters are what a paper as a whole tells about its letters.
type PaperLetters struct {
	// sets are those it uses as sets more often than as elements of one: a letter without a raised mark by itself, whatever its index, and a
	// term with one as it is printed, for L²(Ω) makes no set of L.
	sets map[string]bool
	// variants are the Greek letters whose variant form it uses beside the plain one.
	variants map[rune]bool
}

// Around ∈ the element stands left and the set right; around the other signs both are sets.
const (
	memberSigns = "∈∉"
	betweenSets = "⊂⊆⊃⊇∩∪∖⊊⋂⋃"
)

// PaperLettersOf reads the formulas of a paper, given as MathML.
func PaperLettersOf(formulas []string) PaperLetters {
	return PaperLetters{sets: setsOf(formulas), variants: variantsOf(formulas)}
}

// setsOf are the sets; nil where no bar has anything at its foot.
func setsOf(formulas []string) map[string]bool {
	if !slices.ContainsFunc(formulas, func(source string) bool {
		return strings.Contains(source, "<msub") && strings.Contains(source, "|</mo>")
	}) {
		return nil
	}
	uses := map[string]int{}
	for _, source := range formulas {
		if strings.ContainsAny(source, memberSigns+betweenSets) {
			countSets(ParseRaw(source), uses)
		}
	}
	sets := map[string]bool{}
	for term, more := range uses {
		if more > 0 {
			sets[term] = true
		}
	}
	return sets
}

// countSets counts each use as a set up and each use as an element down.
func countSets(root *Node, uses map[string]int) {
	walk(root, func(line *Node) {
		if !isWholeLine(line) {
			return
		}
		parts := []*Node{}
		for _, child := range line.Elements() {
			parts = append(parts, flatParts(child)...)
		}
		for index, part := range parts {
			sign := signOf(part)
			member := among(sign, memberSigns)
			if !member && !among(sign, betweenSets) {
				continue
			}
			if index+1 < len(parts) {
				countTerm(parts[index+1:], 1, uses)
			}
			if index > 0 && member {
				countTerm(parts[index-1:], -1, uses)
			} else if index > 0 {
				countTerm(parts[index-1:], 1, uses)
			}
		}
	})
}

// isWholeLine tells an element whose content is printed side by side and is no part of a longer line.
func isWholeLine(node *Node) bool {
	if !slices.Contains(speechRows, node.Name) {
		return false
	}
	return !slices.Contains(speechWrappers, node.Name) || node.Parent == nil || !slices.Contains(speechRows, node.Parent.Name)
}

// countTerm counts the first of the parts; a letter in front of a round bracket is a function or a space, B(H).
func countTerm(parts []*Node, by int, uses map[string]int) {
	term := parts[0]
	switch {
	case !isCapital(term):
	case isRaised(term):
		uses[printedText([]*Node{term})] += by
	case len(parts) == 1 || signOf(parts[1]) != "(":
		uses[printedText([]*Node{scriptCore(term)})] += by
	}
}

// isCapital tells one capital with whatever scripts and accents.
func isCapital(term *Node) bool {
	letter := scriptCore(term)
	text := plainText(letter)
	return letter.Name == "mi" && isLetter(letter) && strings.ToLower(text) != text
}

// isRaised tells a term with something at its upper right.
func isRaised(term *Node) bool {
	for slices.Contains(speechScripts, term.Name) {
		if term.Name == "msup" || term.Name == "msubsup" {
			return true
		}
		inner := flatParts(term.Elements()[0])
		if len(inner) != 1 {
			return false
		}
		term = inner[0]
	}
	return false
}

// holds tells that the script is one such term.
func holds(sets map[string]bool, low *Node) bool {
	parts := flatParts(low)
	return len(parts) == 1 && isCapital(parts[0]) && (sets[printedText(parts)] || sets[printedText([]*Node{scriptCore(parts[0])})])
}

// MarkPaperLetters notes the bars of a formula that have a set of the paper at their foot, and its variant letters. The notes stand beside the
// elements, as the colours do (SetInks); nameRestriction, nameValueAt and nameVariant read them.
func MarkPaperLetters(root *Node, letters PaperLetters) {
	markVariants(root, letters.variants)
	sets := letters.sets
	if len(sets) == 0 {
		return
	}
	walk(root, func(node *Node) {
		if node.Name != "msub" {
			return
		}
		base := flatParts(node.Elements()[0])
		node.overSet = len(base) > 0 && signOf(base[len(base)-1]) == "|" && holds(sets, node.Elements()[1])
	})
}

// restrictsTo tells that a bar behind the parts restricts them to what is at its foot. A derivative, a fraction, is taken at a value.
func restrictsTo(bar *Node, before []*Node) bool {
	low := bar.Elements()[1]
	if namesSet(low) {
		return !isValueAt(before, low)
	}
	return bar.overSet && before[len(before)-1].Name != "mfrac"
}

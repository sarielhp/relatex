package mathexport

import (
	"slices"
	"strings"
)

// MathCAT says φ and ϕ, ε and ϵ, θ and ϑ, ρ and ϱ, and π and ϖ alike. Where a paper uses both forms of a letter they are two things, and the
// one that TeX calls \var… is said "variant phi"; ϖ is always, for "pi" is the number (decision 215, amendment 2026-12-28).

type variantForm struct {
	name  string
	plain rune
}

var variantForms = map[rune]variantForm{
	'φ': {"phi", 'ϕ'}, 'ε': {"epsilon", 'ϵ'}, 'ϑ': {"theta", 'θ'}, 'ϱ': {"rho", 'ρ'}, 'ϰ': {"kappa", 'κ'}, 'ϖ': {"pi", 'π'},
}

// The Greek letters of mathematics stand in blocks of the same order: bold, italic, bold italic, and two without serifs.
const (
	firstGreek, lastGreek = 0x1D6A8, 0x1D7C9
	greekOrder            = "ΑΒΓΔΕΖΗΘΙΚΛΜΝΞΟΠΡϴΣΤΥΦΧΨΩ∇αβγδεζηθικλμνξοπρςστυφχψω∂ϵϑϰϕϱϖ"
	greekBlock            = 58
)

// greekLetter is the letter without its weight and slant, and the block it is from, -1 for a letter as it is typed.
func greekLetter(character rune) (letter rune, block int) {
	if character < firstGreek || character > lastGreek {
		return character, -1
	}
	at := int(character - firstGreek)
	return []rune(greekOrder)[at%greekBlock], at / greekBlock
}

// variantsOf are the variant forms that the formulas use beside the plain ones, and ϖ.
func variantsOf(formulas []string) map[rune]bool {
	used := map[rune]bool{'π': true}
	for _, source := range formulas {
		for _, character := range source {
			if character >= 'ε' {
				letter, _ := greekLetter(character)
				used[letter] = true
			}
		}
	}
	variants := map[rune]bool{}
	for letter, form := range variantForms {
		if used[letter] && used[form.plain] {
			variants[letter] = true
		}
	}
	return variants
}

func markVariants(root *Node, variants map[rune]bool) {
	if len(variants) == 0 {
		return
	}
	walk(root, func(node *Node) {
		text := []rune(strings.TrimSpace(tokenString(node)))
		if node.Name != "mi" || len(text) != 1 {
			return
		}
		letter, block := greekLetter(text[0])
		if !variants[letter] {
			return
		}
		switch block {
		case -1, 1:
			node.variant = "_variant-" + variantForms[letter].name
		case 0, 2:
			node.variant = "_bold-variant-" + variantForms[letter].name
		}
	})
}

// nameVariant says such a letter by its name.
func nameVariant(node *Node) bool {
	if node.variant == "" || node.Has("intent") {
		return false
	}
	node.SetAttribute("intent", node.variant)
	return true
}

// nameSun says the ⊙ at the foot of a letter, the mass M_⊙ of the sun, as "sun" and not as "circled dot operator".
func nameSun(node *Node) bool {
	if node.Name != "msub" && node.Name != "msubsup" {
		return false
	}
	base, low := labelledLetter(node.Elements()[0]), flatParts(node.Elements()[1])
	if base == nil || base.Name != "mi" || len(low) != 1 || low[0].Has("intent") || strings.TrimSpace(tokenString(low[0])) != "⊙" {
		return false
	}
	low[0].SetAttribute("intent", "_sun")
	return true
}

// areSigns tells several plus and minus signs with nothing between them, x^{++}: no number, which MathCAT calls "the positive plus power".
func areSigns(marks []*Node) bool {
	return len(marks) > 1 && !slices.ContainsFunc(marks, func(mark *Node) bool { return !among(signOf(mark), "+−-") })
}

func signsSaid(marks []*Node) string {
	var words strings.Builder
	for _, mark := range marks {
		if signOf(mark) == "+" {
			words.WriteString(",_plus")
		} else {
			words.WriteString(",_minus")
		}
	}
	return words.String()
}

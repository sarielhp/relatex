package papersource

import (
	"regexp"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// The form of a letter that a font draws otherwise than TeX's name for it says. The Times fonts of mathptmx have one epsilon, the round ε,
// for \epsilon and for \varepsilon; the collector knows the names, and the page showed the ϵ of \epsilon, which the paper never prints.

// roundEpsilonFonts are the math fonts with the round epsilon in both places.
var roundEpsilonFonts = regexp.MustCompile(`^zptmcm`)

// roundEpsilons writes a lunate epsilon as the round one, in the same alphabet.
var roundEpsilons = strings.NewReplacer("ϵ", "ε", "𝜖", "𝜀", "𝛜", "𝛆", "𝝐", "𝜺")

// epsilonForms are the forms of epsilon a formula prints: a round one from a font that has no other, and a lunate one.
type epsilonForms struct{ onlyRound, lunate bool }

// epsilon adds a printed letter to the forms of its formula.
func (l *formulaLetters) epsilon(formula int64, text, font string) {
	forms := l.epsilons[formula]
	switch {
	case text == "ϵ":
		forms.lunate = true
	case text == "ε" && roundEpsilonFonts.MatchString(font):
		forms.onlyRound = true
	default:
		return
	}
	l.epsilons[formula] = forms
}

// writeEpsilons writes the epsilons of a display as its formulas print them. A display that prints both forms keeps what it has.
func (l *formulaLetters) writeEpsilons(node *paperdoc.Node, formulas []int64) {
	all := epsilonForms{}
	for _, formula := range formulas {
		forms := l.epsilons[formula]
		all.onlyRound, all.lunate = all.onlyRound || forms.onlyRound, all.lunate || forms.lunate
	}
	if !all.onlyRound || all.lunate {
		return
	}
	written := roundEpsilons.Replace(*node.MathML)
	if written == *node.MathML {
		return
	}
	if node.MathMLFormer == "" {
		node.MathMLFormer = *node.MathML
	}
	node.MathML = &written
}

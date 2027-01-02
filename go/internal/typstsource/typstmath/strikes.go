package typstmath

import (
	"github.com/sarielhp/relatex/internal/mathml"
	"github.com/sarielhp/relatex/internal/stagefail"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
	"github.com/sarielhp/relatex/internal/xmltree"
)

// strikeArguments are what Typst's cancel needs for a notation: its line rises to the right, as \cancel's does.
var strikeArguments = map[string]string{mathml.StrikeUp: "", mathml.StrikeDown: ", inverted: #true",
	mathml.StrikeUp + " " + mathml.StrikeDown: ", cross: #true",
	// \cancelto: Typst's cancel has no arrow head, so a struck part whose superscript is the target.
	mathml.StrikeArrow: ""}

// struck writes a part of a formula with a stroke through it (the cancel package).
func (m *MathWriter) struck(element *xmltree.Node) string {
	arguments, ok := strikeArguments[element.Attrs["notation"]]
	if !ok {
		stagefail.Fail("Unsupported menclose notation %s", element.Attrs["notation"])
	}
	return "cancel(" + argument(m.child(element, 0)) + arguments + ")"
}

// shortStroke is the bar through a letter that TeX sets as an accent (MnSymbol's \middlebar, its \hbar,
// papers6/1008).
const shortStroke = "\u0335"

// barredLetter writes a letter with a short stroke through it: the letter Unicode has for it, else the letter under
// Typst's level stroke. Typst has no such accent and set the stroke above the letter, where it does not show.
func (m *MathWriter) barredLetter(base *xmltree.Node) string {
	if letter := decompose(strtext.Strip(base.Content())); letter == [2]string{"", "h"} {
		return "ℏ"
	}
	return "cancel(" + argument(m.node(base)) + ", length: #70%, angle: #90deg)"
}

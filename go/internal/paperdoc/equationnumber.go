package paperdoc

import (
	"regexp"
	"strings"
)

var equationNumber = regexp.MustCompile(`^\((?:(?:\pL{1,3}[.\-])?\d[\d.\-]*\pL?[′']*|[\pL*†‡∗⋆])\)$`)

// EquationNumber reports a text that is the number of an equation in print: "(1)", "(A.3b)", "(a)", "(∗)".
func EquationNumber(span *Span) bool {
	return span != nil && span.Type == "text" && span.Text != nil && equationNumber.MatchString(strings.TrimSpace(*span.Text))
}

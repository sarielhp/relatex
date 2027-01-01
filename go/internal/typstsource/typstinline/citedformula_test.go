package typstinline

import "testing"

// A formula of a numbered citation prints as math, except where a label stands in it (papers6/1114).
func TestCitedTextKeepsFormulas(t *testing.T) {
	runes := []rune("[G, 312.15]")
	fraction := []citedFormula{{start: 5, end: 7, markup: "$1/2$"}}
	if got := citedText(runes, 2, len(runes), fraction, false); got != ", 3$1/2$.15]" {
		t.Errorf("note = %q", got)
	}
	if got := citedText(runes, 6, len(runes), fraction, false); got != "2.15]" {
		t.Errorf("after a label in the formula = %q", got)
	}
}

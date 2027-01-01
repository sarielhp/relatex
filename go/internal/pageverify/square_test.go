package pageverify

import (
	"slices"
	"testing"
)

// A formula that ends its line, and the square of the proof under its last sign; a frame around that sign is
// its own.
func TestTheSquareAtTheEndOfAProofIsOfNoFormula(t *testing.T) {
	sign := func(text string, left, line float64) glyph {
		return glyph{PrintedGlyph: PrintedGlyph{Text: text, Left: left, Right: left + 5, Top: line - 7, Bottom: line, Line: line, Page: 3}, formula: 7}
	}
	formulas := formulaGlyphs{order: []int{7}, own: map[int][]glyph{7: {sign("a", 100, 50), sign("b", 200, 50), sign("a", 100, 64)}}}
	square := func(top float64) []PageRule {
		return []PageRule{{3, 198, top, 207, top + 0.4}, {3, 198, top, 198.4, top + 10}, {3, 206.6, top, 207, top + 10}, {3, 198, top + 9.6, 207, top + 10}}
	}
	for top, want := range map[float64]int{53: 4, 42: 0} {
		if got := len(slices.DeleteFunc(square(top), standingAlone(formulas, square(top)))); got != 4-want {
			t.Errorf("a square at %v: %d sides left", top, got)
		}
	}
}

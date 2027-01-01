package pageverify

import "testing"

// A cell of lines with a sign in it: the line under it is the formula's, the others stand apart from the sign.
func TestTheLinesOfAGridBelongToItsFormula(t *testing.T) {
	sign := func(formula int, left, line float64) glyph {
		return glyph{PrintedGlyph: PrintedGlyph{Text: "4", Left: left, Right: left + 5, Top: line - 6, Bottom: line, Line: line, Page: 1}, formula: formula}
	}
	under := PageRule{1, 0, 20, 12, 20.4}
	over, left, next := PageRule{1, 0, 8, 12, 8.4}, PageRule{1, 0, 8, 0.4, 20}, PageRule{1, 0, 40, 12, 40.4}
	right := PageRule{1, 11.6, 8, 12, 20}
	mine := formulaGlyphs{order: []int{7}, own: map[int][]glyph{7: {sign(7, 3, 18)}}}
	count := func(rules []PageRule, formulas formulaGlyphs, loose ...glyph) int {
		return len(gridLines([]ownedRule{{7, under}}, rules, formulas, loose))
	}
	for name, one := range map[string]struct{ got, want int }{
		"touching":              {count([]PageRule{under, left, over, right}, mine), 4},
		"two strokes that meet": {count([]PageRule{under, left}, mine), 1},
		"the other side":        {count([]PageRule{under, over}, mine), 2},
		"nothing between":       {count([]PageRule{under, next}, mine), 1},
		"a word inside":         {count([]PageRule{under, left, over, right}, mine, sign(0, 6, 17)), 1},
		"another formula there": {count([]PageRule{under, over}, formulaGlyphs{own: map[int][]glyph{7: {sign(7, 3, 18)}, 8: {sign(8, 6, 17)}}}), 1},
	} {
		if one.got != one.want {
			t.Errorf("%s: %d lines, want %d", name, one.got, one.want)
		}
	}
}

// Two boxes side by side with a formula in each are cells of a table (a Young tableau); with one formula in both they are its own.
func TestLinesBetweenTwoFormulasAreATables(t *testing.T) {
	sign := func(left float64) glyph {
		return glyph{PrintedGlyph: PrintedGlyph{Text: "4", Left: left, Right: left + 5, Top: 11, Bottom: 17, Line: 17, Page: 1}}
	}
	rules := []PageRule{
		{1, 0, 8, 12, 8.4}, {1, 0, 20, 12, 20.4}, {1, 0, 8, 0.4, 20}, {1, 11.6, 8, 12, 20},
		{1, 11.6, 8, 23.6, 8.4}, {1, 11.6, 20, 23.6, 20.4}, {1, 11.7, 8, 12.1, 20}, {1, 23.2, 8, 23.6, 20},
	}
	two := formulaGlyphs{order: []int{7, 8}, own: map[int][]glyph{7: {sign(3)}, 8: {sign(15)}}}
	if got := owned(two, rules, nil); len(got) != 0 {
		t.Errorf("the lines of a table belong to %v", got)
	}
	one := formulaGlyphs{order: []int{7}, own: map[int][]glyph{7: {sign(3), sign(15)}}}
	if got := owned(one, rules, nil); len(got) != len(rules) {
		t.Errorf("the formula has %d of its %d lines", len(got), len(rules))
	}
}

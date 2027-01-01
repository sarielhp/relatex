package pageverify

import "testing"

// The three dots of ⋮ and ⋱ stand where TeX prints three periods: under each other, and down a slope.
func TestDotsOfOneSignStandWhereThePeriodsAre(t *testing.T) {
	for text, want := range map[string][2][3]float64{"⋮": {{0, 0, 0}, {3, 6, 9}}, "⋱": {{0, 3, 6}, {3, 6, 9}}, "…": {{0, 3, 6}, {9, 9, 9}}} {
		signs := spelled(nil, text, Sign{Left: 0, Right: 9, Top: 0, Bottom: 9, Line: 9, Size: 10})
		if len(signs) != 3 {
			t.Fatalf("%s: %d signs", text, len(signs))
		}
		for index, sign := range signs {
			if sign.Left != want[0][index] || sign.Line != want[1][index] {
				t.Errorf("%s, dot %d: at %v on line %v", text, index+1, sign.Left, sign.Line)
			}
		}
	}
}

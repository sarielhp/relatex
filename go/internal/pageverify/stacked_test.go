package pageverify

import "testing"

func TestARelationOverAnotherIsOneSign(t *testing.T) {
	sign := func(char string, left, top float64, set int) *Sign {
		return &Sign{Char: char, Left: left, Right: left + 8, Top: top, Bottom: top + 5, Size: 10, Set: set}
	}
	upper := sign("<", 100, 50, 1)
	for name, test := range map[string]struct {
		lower *Sign
		want  string
	}{
		"right under it":     {sign("∼", 100.5, 54, 2), "≲"},
		"beside it":          {sign("∼", 109, 50, 2), ""},
		"in the next row":    {sign("∼", 100, 70, 2), ""},
		"to the side, below": {sign("∼", 104, 54, 2), ""},
		"another sign":       {sign("=", 100, 54, 2), ""},
	} {
		if got := joins(upper, test.lower); got != test.want {
			t.Errorf("%s: %q, want %q", name, got, test.want)
		}
	}
}

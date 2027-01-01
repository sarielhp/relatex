package pageverify

import "testing"

// Two lines of letters are as far apart as printed; the hats over the letters of the second are no line.
func TestHatsAreNoLine(t *testing.T) {
	pairOf := func(char string, printed, page float64) pair {
		return pair{&Sign{Char: char, Line: printed, Size: 1}, &Sign{Char: char, Line: page, Size: 1}}
	}
	for _, test := range []struct {
		pairs []pair
		want  int
	}{
		{[]pair{pairOf("R", 0, 0), pairOf("b", 1.7, 1.7), pairOf("ˆ", 1.5, 1)}, 0},
		{[]pair{pairOf("R", 0, 0), pairOf("b", 1.7, 1)}, 1},
	} {
		if found := distanceFindings(test.pairs); len(found) != test.want {
			t.Errorf("%d findings, want %d: %v", len(found), test.want, found)
		}
	}
}

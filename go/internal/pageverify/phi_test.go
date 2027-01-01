package pageverify

import "testing"

// mathptmx's font names \phi as the round letter, and \varphi as the straight one (papers2/0389).
func TestTheTwoPhisByTheirPlace(t *testing.T) {
	for _, test := range []struct {
		text  string
		place int
		want  string
	}{{"φ", 30, "ϕ"}, {"ϕ", 30, "ϕ"}, {"ϕ", 39, "φ"}, {"φ", 39, "φ"}, {"φ", 966, "φ"}, {"ϕ", 981, "ϕ"}, {"x", 30, "x"}} {
		if got := phi(test.text, test.place); got != test.want {
			t.Errorf("%s at %d: %s", test.text, test.place, got)
		}
	}
}

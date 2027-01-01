package pageverify

import "testing"

func TestAScriptStandsNearItsLetter(t *testing.T) {
	letter := pair{{Char: "T"}, {Char: "T"}}
	script := pair{{Char: "k"}, {Char: "k"}}
	for name, row := range map[string]struct {
		printed, shown float64
		fault          bool
	}{
		"an index far too low":                       {0.15, 0.5, true},
		"an exponent far too high":                   {-0.41, -1.2, true},
		"an index as printed":                        {0.15, 0.2, false},
		"the denominator after the numerator":        {1.09, 1.76, false},
		"the upper limit after the lower one of two": {-2.07, -2.33, false},
	} {
		_, found := scriptFault(letter, script, relation{lower: row.printed, ratio: 0.7}, relation{lower: row.shown, ratio: 0.7})
		if found != row.fault {
			t.Errorf("%s: fault %v", name, found)
		}
	}
}

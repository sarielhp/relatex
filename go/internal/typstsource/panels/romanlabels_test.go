package panels

import "testing"

// (i), (v) and (x) are the letters after (h), (u) and (w), or numerals: the label that follows tells.
func TestTheLabelAfterALetterOrNumeral(t *testing.T) {
	for _, test := range []struct{ marker, words, want string }{
		{"(i)", "(i) Left (ii) Right", "(ii)"},
		{"(i)", "(h) One (i) Two (j) Three", "(j)"},
		{"(i)", "(i) as in (ii), (j) not", "(j)"},
		{"(iv)", "(iv) One (v) Two", "(v)"},
		{"(v)", "(iv) One (v) Two (vi) Three", "(vi)"},
		{"(a)", "(a) One (b) Two", "(b)"},
		{"(2)", "(2) One (3) Two", "(3)"},
		{"(xv)", "(xv) Last", ""},
	} {
		if got := nextSubcapLabel(test.marker, test.words); got != test.want {
			t.Errorf("after %s in %q: %q, want %q", test.marker, test.words, got, test.want)
		}
	}
}

package typstsource

import "testing"

// A radical sign standing alone (a check mark in a table cell, papers6/0641, 0238, 1281) is the character:
// Typst reads a bare √ as the root function and fails on "expected expression".
func TestLoneRadicalSignIsQuoted(t *testing.T) {
	cases := map[string]string{
		`<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>√</mi></math>`:                `"√"`,
		`<math xmlns="http://www.w3.org/1998/Math/MathML"><mo>√</mo></math>`:                `"√"`,
		`<math xmlns="http://www.w3.org/1998/Math/MathML"><msqrt><mi>x</mi></msqrt></math>`: `sqrt(x)`,
	}
	for mathml, want := range cases {
		if got := (&mathWriter{}).convert(mathml); got != want {
			t.Errorf("convert(%s) = %q, want %q", mathml, got, want)
		}
	}
}

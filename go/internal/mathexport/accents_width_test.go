package mathexport

import (
	"strings"
	"testing"
)

// TestAccentWidth: a sign TeX sets at its natural width is drawn narrow, one it stretches keeps the stretch font.
func TestAccentWidth(t *testing.T) {
	cases := []struct {
		sign, attributes, family string
	}{
		{"¯", "", NarrowFamily}, {"¯", ` stretchy="true"`, NarrowFamily}, {"^", "", NarrowFamily},
		{"^", ` stretchy="true"`, AccentFamily}, {"→", ` stretchy="true"`, AccentFamily}, {"‾", "", AccentFamily},
		{"~", "", AccentFamily}, {"´", "", NarrowFamily},
	}
	for _, c := range cases {
		got := Project(ParsePaper(`<math xmlns="http://www.w3.org/1998/Math/MathML"><mover><mi>x</mi><mo` + c.attributes + `>` + c.sign + `</mo></mover></math>`))
		if !strings.Contains(got, c.family+"&apos;,") {
			t.Errorf("%s%s: %s", c.sign, c.attributes, got)
		}
	}
}

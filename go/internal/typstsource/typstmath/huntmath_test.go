package typstmath

import "testing"

// Two formulas a search with random ones found, each written so that Typst refused it.
func TestFormulasTypstRefused(t *testing.T) {
	for formula, want := range map[string]string{
		`<mo>H2</mo>`:          `"H2"`,
		`<mn>2</mn><mo>a</mo>`: `2 a`,
		`<msqrt><mphantom><mo>[</mo></mphantom></msqrt>`:                     `sqrt(#hide($\[$))`,
		`<msqrt><mphantom><mo>)</mo></mphantom></msqrt>`:                     `sqrt(#hide($\)$))`,
		`<msqrt><mphantom><mo>(</mo><mi>x</mi><mo>)</mo></mphantom></msqrt>`: `sqrt(#hide($( x )$))`,
	} {
		if got := new(MathWriter).Convert("<math>" + formula + "</math>"); got != want {
			t.Errorf("%s: %s, want %s", formula, got, want)
		}
	}
}

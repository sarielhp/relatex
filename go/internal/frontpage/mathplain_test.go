package frontpage

import "testing"

// A formula in a title keeps its scripts (papers3/0563's "L^p"), never flattened to the characters it prints.
func TestMathPlainKeepsTheScripts(t *testing.T) {
	const math = `<math xmlns="http://www.w3.org/1998/Math/MathML">`
	cases := map[string]string{
		math + `<msup><mi>L</mi><mi>p</mi></msup></math>`:                        "L^p",
		math + `<msub><mi>x</mi><mrow><mi>i</mi><mi>j</mi></mrow></msub></math>`: "x_{ij}",
		math + `<mi>∞</mi></math>`:                                               "∞",
	}
	for mathml, want := range cases {
		if got, err := MathPlainTyped(mathml); err != nil || got != want {
			t.Errorf("%s: %q, want %q", mathml, got, want)
		}
	}
}

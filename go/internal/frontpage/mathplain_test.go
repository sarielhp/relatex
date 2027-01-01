package frontpage

import "testing"

// A formula in a title keeps its scripts (papers3/0563's "L^p"), never flattened to the characters it prints.
func TestMathPlainKeepsTheScripts(t *testing.T) {
	const math = `<math xmlns="http://www.w3.org/1998/Math/MathML">`
	cases := map[string]string{
		math + `<msup><mi>L</mi><mi>p</mi></msup></math>`:                                                        "L^p",
		math + `<msub><mi>x</mi><mrow><mi>i</mi><mi>j</mi></mrow></msub></math>`:                                 "x_{ij}",
		math + `<mfrac><mn>1</mn><mn>2</mn></mfrac></math>`:                                                      "1/2",
		math + `<mfrac><mrow><mn>2</mn><mi>n</mi></mrow><mrow><mn>3</mn><mi>k</mi></mrow></mfrac></math>`:        "2n/(3k)",
		math + `<mfrac><mrow><mi>a</mi><mo>+</mo><mi>b</mi></mrow><mi>c</mi></mfrac></math>`:                     "(a+b)/c",
		math + `<mfrac linethickness="0"><mi>n</mi><mi>k</mi></mfrac></math>`:                                    "n choose k",
		math + `<msqrt><mi>n</mi></msqrt><mroot><mi>x</mi><mn>3</mn></mroot></math>`:                             "√n√[3]x",
		math + `<msup><mi>f</mi><mo>′</mo></msup></math>`:                                                        "f′",
		math + `<msqrt><msub><mi>s</mi><mi>N</mi></msub></msqrt></math>`:                                         "√s_N",
		math + `<mfrac><mn>1</mn><msqrt><mi>n</mi></msqrt></mfrac></math>`:                                       "1/(√n)",
		math + `<munderover><mo>∑</mo><mrow><mi>i</mi><mo>=</mo><mn>1</mn></mrow><mi>n</mi></munderover></math>`: "∑_{i=1}^n", math + `<mi>∞</mi></math>`: "∞",
	}
	for mathml, want := range cases {
		if got, err := MathPlainTyped(mathml); err != nil || got != want {
			t.Errorf("%s: %q, want %q", mathml, got, want)
		}
	}
}

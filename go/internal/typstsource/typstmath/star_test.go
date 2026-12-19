package typstmath

import "testing"

// In TeX math `*` is \ast and prints U+2217, which Typst's raw `*` already is. Only a
// star from a text font (\operatorname{*}, \mathrm{*}, \text{*}) prints ASCII U+002A,
// which Typst writes `\*`.
func TestStarRoundTrip(t *testing.T) {
	convertAndCompile(t, [][3]string{
		// Text-font stars: ASCII U+002A.
		{`<math xmlns="http://www.w3.org/1998/Math/MathML"><mi mathvariant="normal">*</mi></math>`, `\*`, `*`},
		{`<math xmlns="http://www.w3.org/1998/Math/MathML"><mtext>*</mtext></math>`, `\*`, `*`},
		// Math stars (an operator and a script): the asterisk operator U+2217.
		{`<math xmlns="http://www.w3.org/1998/Math/MathML"><mo>*</mo></math>`, `*`, `∗`},
		{`<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mi>a</mi><mo>*</mo></msup></math>`, `a^*`, `𝑎∗`},
		// The operator U+2217 in the model (including a script star) takes Typst's own name.
		{`<math xmlns="http://www.w3.org/1998/Math/MathML"><mo>∗</mo></math>`, `ast.op`, `∗`},
		{`<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mi>a</mi><mi>∗</mi></msup></math>`, `a^(ast.op)`, `𝑎∗`},
	})
}

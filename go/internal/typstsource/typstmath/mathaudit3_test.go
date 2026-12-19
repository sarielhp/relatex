package typstmath

import "testing"

// papers4/1065: \dot{\bar{\Omega}} is a mover over an mstyle holding a mover over phantom mspaces.
func TestNestedPhantomAccentsKeepBothAccents(t *testing.T) {
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mrow><mi mathvariant="normal">Δ</mi><mrow><mover><mstyle displaystyle="true" scriptlevel="0"><mover><mrow><mspace depth="0.000000pt" height="6.918498pt" width="4.953653pt"/><mspace width="1.660pt"/></mrow><mo>¯</mo></mover></mstyle><mo>˙</mo></mover><mspace width="-6.614pt"/></mrow><mi mathvariant="normal">Ω</mi></mrow></math>`,
		`Delta dot(macron(Omega))`)
	// A single accent is unchanged.
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mrow><mover><mrow><mspace depth="0.000000pt" height="4.289457pt" width="5.693919pt"/><mspace width="0.553pt"/></mrow><mo>˙</mo></mover><mspace width="-0.553pt"/></mrow><mi>𝑥</mi></math>`,
		`dot(x)`)
}

// papers2/0408: N{=}2 reaches the model as one mi "N=" followed by the number.
func TestBracedRelationInAnIdentifierIsKept(t *testing.T) {
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>𝑁=</mi><mn>2</mn></math>`, `N = 2`)
	// Refusal: a letter with a combining accent stays one identifier.
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>𝑥</mi></math>`, `x`)
}

// papers4/1065: \mathbf{r} is the bold upright 𝐫, which Typst's bold(r) would set bold italic; the
// bold italic 𝒓 (\boldsymbol) takes bold(italic(r)).
func TestBoldUprightLettersStayUpright(t *testing.T) {
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>𝐫</mi></math>`, `bold(upright(r))`)
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>𝒓</mi></math>`, `bold(italic(r))`)
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi mathvariant="bold">H</mi></math>`, `bold(upright(H))`)
}

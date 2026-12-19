package typstmath

import "testing"

const mathOpen = `<math xmlns="http://www.w3.org/1998/Math/MathML">`

// M22 (case 20261217-m2-math-tokens; papers3/0768, papers4/1172): a prime on an empty,
// scripted, starred or non-atomic base. Each form is compiled with the installed Typst and
// must print the model's characters: no parentheses the model does not record, the base's
// own scripts kept, nested primes as one prime run.
func TestPrimeOnEmptyScriptedAndRowBases(t *testing.T) {
	convertAndCompile(t, [][3]string{
		// \Sigma\, '_{\lambda}: the prime and subscript on an empty base (printed Σ()′𝜆).
		{mathOpen + `<mi mathvariant="normal">Σ</mi><mspace width="0.111em"/><msubsup><mrow/><mi>𝜆</mi><mo>′</mo></msubsup></math>`,
			`Sigma ""'_(lambda)`, "Σ′𝜆"},
		// L^{{2^*}'}: a prime on a starred base (printed 𝐿2(∗)′).
		{mathOpen + `<msup><mi>𝐿</mi><msup><msup><mn>2</mn><mi mathvariant="normal">∗</mi></msup><mo>′</mo></msup></msup></math>`,
			`L^(class("normal", 2^(ast.op))')`, "𝐿2∗′"},
		// {x_0}' and {x_0}'_1: the base's own subscript stays.
		{mathOpen + `<msup><msub><mi>𝑥</mi><mn>0</mn></msub><mo>′</mo></msup></math>`,
			`class("normal", x_0)'`, "𝑥0′"},
		{mathOpen + `<msubsup><msub><mi>𝑥</mi><mn>0</mn></msub><mn>1</mn><mo>′</mo></msubsup></math>`,
			`class("normal", x_0)'_1`, "𝑥0′1"},
		// {a+b}'': an unfenced row takes the primes without parentheses.
		{mathOpen + `<msup><mrow><mi>𝑎</mi><mo>+</mo><mi>𝑏</mi></mrow><mo>′′</mo></msup></math>`,
			`class("normal", a + b)''`, "𝑎+𝑏″"},
		// \left(a+b\right)': the recorded fences print once.
		{mathOpen + `<msup><mrow><mo>(</mo><mi>𝑎</mi><mo>+</mo><mi>𝑏</mi><mo>)</mo></mrow><mo>′</mo></msup></math>`,
			`( a + b )'`, "(𝑎+𝑏)′"},
		// {{a+b}'}' and {x'}': nested primes are one prime run.
		{mathOpen + `<msup><msup><mrow><mi>𝑎</mi><mo>+</mo><mi>𝑏</mi></mrow><mo>′</mo></msup><mo>′</mo></msup></math>`,
			`class("normal", a + b)''`, "𝑎+𝑏″"},
		{mathOpen + `<msup><msup><mi>𝑥</mi><mo>′</mo></msup><mo>′</mo></msup></math>`,
			`x''`, "𝑥″"},
		// Unchanged: a single symbol keeps its class (≤′ is a relation), a bare prime run.
		{mathOpen + `<mi>𝑎</mi><msup><mo>≤</mo><mo>′</mo></msup><mi>𝑏</mi></math>`,
			`a <=' b`, "𝑎≤′𝑏"},
		{mathOpen + `<mi>𝑎</mi><msup><mrow/><mo>′</mo></msup></math>`,
			`a '`, "𝑎′"},
		// Unchanged: an atom with a prime and a subscript (M'_0).
		{mathOpen + `<msubsup><mi>𝑀</mi><mn>0</mn><mo>′</mo></msubsup></math>`,
			`M'_0`, "𝑀′0"},
	})
}

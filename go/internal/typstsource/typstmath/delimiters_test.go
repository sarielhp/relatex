package typstmath

import "testing"

// Reduced from papers6/1367: the cases brace and both bars of the norm in its
// first cell must survive as separate delimiters in the product.
func TestCasesBraceBesideNormBars(t *testing.T) {
	const norm = `<mrow><mo fence="true">‖</mo><mi>x</mi><mo fence="true">‖</mo></mrow>`
	formula := `<math><mrow><mo fence="true">{</mo><mtable><mtr><mtd>` + norm + `</mtd></mtr></mtable></mrow></math>`
	if got := (&MathWriter{}).Convert(formula); got != "display(cases(lr(size: #100%, ||x||)))" {
		t.Errorf("cases around a norm = %q", got)
	}
}

// M23 (papers6/1487): Typst treats corners (⌜ ⌝ ⌞ ⌟) as delimiters, so an unescaped
// measure-restriction ⌞ inside a subscript prevents Typst from stripping the subscript's
// grouping parentheses (printing ‖𝑑‖(𝐿𝑞(𝜇⌞𝐻∼𝜋−1(𝑌)))). Escaping them keeps the exact
// characters with no wrapping parentheses.
func TestCornerOperatorsEscapedInSubscript(t *testing.T) {
	convertAndCompile(t, [][3]string{
		{mathOpen + `<mi>‖</mi><mi>𝑑</mi><msub><mi>‖</mi><mrow><msup><mi>𝐿</mi><mi>𝑞</mi></msup><mo stretchy="false">(</mo><mi>𝜇</mi><mo>⌞</mo><mi>𝐻</mi><mo>∼</mo><msup><mi>𝜋</mi><mrow><mo>−</mo><mn>1</mn></mrow></msup><mo stretchy="false">(</mo><mi>𝑌</mi><mo stretchy="false">)</mo><mo stretchy="false">)</mo></mrow></msub></math>`,
			`||d||_(L^q ( mu \⌞ H tilde.op pi^(- 1) ( Y ) ))`, "‖𝑑‖𝐿𝑞(𝜇⌞𝐻∼𝜋−1(𝑌))"},
		{mathOpen + `<msub><mi>𝑥</mi><mrow><mi>𝑎</mi><mo>⌜</mo><mi>𝑏</mi></mrow></msub></math>`,
			`x_(a \⌜ b)`, "𝑥𝑎⌜𝑏"},
		{mathOpen + `<msub><mi>𝑥</mi><mrow><mi>𝑎</mi><mo>⌝</mo><mi>𝑏</mi></mrow></msub></math>`,
			`x_(a \⌝ b)`, "𝑥𝑎⌝𝑏"},
		{mathOpen + `<msub><mi>𝑥</mi><mrow><mi>𝑎</mi><mo>⌟</mo><mi>𝑏</mi></mrow></msub></math>`,
			`x_(a \⌟ b)`, "𝑥𝑎⌟𝑏"},
		{mathOpen + `<mo>⌜</mo><mi>𝑎</mi><mo>⌝</mo></math>`,
			`\⌜ a \⌝`, "⌜𝑎⌝"},
	})
}

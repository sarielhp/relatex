package mathexport

import "testing"

// The text alternative is a linear form of the cleaned presentation MathML (decision 088).
func TestAltTextIsALinearForm(t *testing.T) {
	const namespace = `<math xmlns="http://www.w3.org/1998/Math/MathML">`
	cases := map[string]string{
		`<mi>𝑁</mi><mo>=</mo><mn>50</mn>`:                                                                                  "N = 50",
		`<msubsup><mi>𝑥</mi><mi>𝑖</mi><mn>2</mn></msubsup>`:                                                                "x_i^2",
		`<mfrac><mrow><mi>𝑎</mi><mo>+</mo><mn>1</mn></mrow><mi>𝑏</mi></mfrac>`:                                             "(a + 1)/b",
		`<mfrac><mrow><mn>10</mn></mrow><mn>3</mn></mfrac>`:                                                                "10/3",
		`<msqrt><mi>𝛼</mi></msqrt><mspace width="1em"/><mroot><mi>𝑥</mi><mn>3</mn></mroot>`:                                "√(α) √[3](x)",
		`<munderover><mo>∑</mo><mrow><mi>𝑖</mi><mo>=</mo><mn>1</mn></mrow><mi>𝑛</mi></munderover>`:                         "∑_(i = 1)^n",
		`<mtable><mtr><mtd><mi>𝑎</mi></mtd><mtd><mo>=</mo><mi>𝑏</mi></mtd></mtr><mtr><mtd><mn>1</mn></mtd></mtr></mtable>`: "a = b; 1",
		"<mi>sin</mi><mo>\u2061</mo><mi>ℎ</mi><mphantom><mi>𝑦</mi></mphantom><mi>𝐱</mi>":                                   "sin h𝐱",
		`<mtext>if  </mtext><mi>𝛤</mi><mi>𝜕</mi>`:                                                                          "if Γ∂",
		`<mi mathvariant="double-struck">R</mi>`:                                                                           "ℝ",
		`<mi mathvariant="normal">s</mi><mi mathvariant="normal">i</mi><mi mathvariant="normal">n</mi><mi>𝑥</mi>`:          "sin x",
		`<mi>𝑓</mi><mo>(</mo><mi>𝑥</mi><mo>)</mo>`:                                                                         "f(x)",
		`<mi>sin</mi><mo>(</mo><mi>𝑥</mi><mo>)</mo>`:                                                                       "sin(x)",
		`<mo>-</mo><mn>1</mn>`: "-1",
		`<msup><mi>𝑥</mi><mrow><mo>-</mo><mn>1</mn></mrow></msup>`:                                                      "x^(-1)",
		`<mo></mo><mo>-</mo><mi>𝑥</mi>`:                                                                                 "-x",
		`<mover accent="true"><mi>𝑥</mi><mo>ˆ</mo></mover>`:                                                             "hat(x)",
		`<mover accent="true"><mi>𝑥</mi><mo>¯</mo></mover>`:                                                             "bar(x)",
		`<mover accent="true"><mi>𝑥</mi><mo>˜</mo></mover>`:                                                             "tilde(x)",
		`<mover accent="true"><mi>𝑣</mi><mo>→</mo></mover>`:                                                             "vector(v)",
		`<mover accent="true"><mi>𝑥</mi><mo>˙</mo></mover>`:                                                             "dot(x)",
		`<munder accentunder="true"><mi>𝑥</mi><mo>_</mo></munder>`:                                                      "underline(x)",
		`<mrow><mover accent="true"><mspace width="6.6pt"/><mo>˙</mo></mover><mspace width="-6.6pt"/></mrow><mi>𝑥</mi>`: "dot(x)",
		`<mrow><mover accent="true"><mstyle><mover accent="true"><mspace width="7pt"/><mo>¯</mo></mover></mstyle><mo>˙</mo></mover><mspace width="-7pt"/></mrow><mi mathvariant="normal">Ω</mi>`: "bar-dot(Ω)",
		`<mmultiscripts><mi>𝐶</mi><none/><none/><mprescripts/><mn>6</mn><mn>14</mn></mmultiscripts>`:                                                                                             " _6^14 C"[1:],
		`<mmultiscripts><mi>𝑅</mi><mi>𝑖</mi><mi>𝑗</mi></mmultiscripts>`:                                                                                                                          "R_i^j",
		`<mmultiscripts><mi>𝑇</mi><none/><mi>𝑖</mi><mi>𝑗</mi><none/></mmultiscripts>`:                                                                                                            "T^i_j",
	}
	for body, want := range cases {
		if got := AltText(ParsePaper(namespace + body + "</math>")); got != want {
			t.Errorf("%s: %q, want %q", body, got, want)
		}
	}
}

func TestAltTextNilAndProjectedIdempotence(t *testing.T) {
	if got := AltText(nil); got != "" {
		t.Errorf("AltText(nil) = %q, want empty", got)
	}
	source := `<math xmlns="http://www.w3.org/1998/Math/MathML"><mrow><mover accent="true"><mspace width="6.6pt"/><mo>˙</mo></mover><mspace width="-6.6pt"/></mrow><mi>𝑥</mi><mo>=</mo><mi mathvariant="double-struck">R</mi></math>`
	raw := ParsePaper(source)
	projected := ParseRaw(ProjectPage(raw, map[string]any{}, nil))
	if got, want := AltText(projected), AltText(raw); got != want || got != "dot(x) = ℝ" {
		t.Errorf("projected=%q raw=%q, want %q", got, want, "dot(x) = ℝ")
	}
}

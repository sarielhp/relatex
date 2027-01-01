package mathexport

import "testing"

func TestAltHTMLRendersScriptsAndEscapesText(t *testing.T) {
	const namespace = `<math xmlns="http://www.w3.org/1998/Math/MathML">`
	cases := map[string]string{
		`<mi>𝜋</mi><msub><mi></mi><mn>1</mn></msub>`:                                                                        "π<sub>1</sub>",
		`<mi>𝐴</mi><msup><mrow/><mi>𝑡</mi></msup><mi>𝐵</mi>`:                                                                "A <sup>t</sup>B",
		`<msub><mi>𝜋</mi><mn>1</mn></msub><mo>(</mo><mi>𝐿</mi><mo>(</mo><mi>𝑝</mi><mo>,</mo><mi>𝑞</mi><mo>)</mo><mo>)</mo>`: "π<sub>1</sub>(L(p, q))",
		`<msubsup><mi>𝑥</mi><mi>𝑖</mi><mn>2</mn></msubsup>`:                                                                 "x<sub>i</sub><sup>2</sup>",
		`<msup><mi>ℝ</mi><mn>3</mn></msup>`:                                                                                 "ℝ<sup>3</sup>",
		`<msup><mi>𝑒</mi><msup><mi>𝑥</mi><mn>2</mn></msup></msup>`:                                                          "e<sup>x<sup>2</sup></sup>",
		`<msup><mi>𝑥</mi><mrow><mo>-</mo><mn>1</mn></mrow></msup>`:                                                          "x<sup>-1</sup>",
		`<msup><mi>𝑥</mi><mspace width="0pt"/></msup>`:                                                                      "x",
		`<munderover><mo>∑</mo><mrow><mi>𝑖</mi><mo>=</mo><mn>1</mn></mrow><mi>𝑛</mi></munderover>`:                          "∑<sub>i = 1</sub><sup>n</sup>",
		`<mfrac><mrow><mi>𝑎</mi><mo>+</mo><mn>1</mn></mrow><mi>𝑏</mi></mfrac>`:                                              "(a + 1)/b",
		`<mfrac><mn>1</mn><mn>2</mn></mfrac><mspace width="1em"/><msqrt><mi>𝑛</mi></msqrt>`:                                 "1/2 √(n)",
		`<msqrt><msup><mi>𝑥</mi><mn>2</mn></msup></msqrt>`:                                                                  "√(x<sup>2</sup>)",
		`<mover accent="true"><msub><mi>𝑥</mi><mn>1</mn></msub><mo>ˆ</mo></mover>`:                                          "hat(x<sub>1</sub>)",
		`<msub><mover accent="true"><mi>𝑒</mi><mo>˜</mo></mover><mi>𝑖</mi></msub>`:                                          "e\u0303<sub>i</sub>",
		`<mmultiscripts><mi>𝐶</mi><none/><none/><mprescripts/><mn>6</mn><mn>14</mn></mmultiscripts>`:                        "<sub>6</sub><sup>14</sup> C",
		`<mmultiscripts><mi>𝑇</mi><none/><mi>𝑖</mi><mi>𝑗</mi><none/></mmultiscripts>`:                                       "T<sup>i</sup><sub>j</sub>",
		`<mi>𝑎</mi><mo>&lt;</mo><mi>𝑏</mi><mtext> &amp; </mtext><mi>𝑐</mi><mo>&gt;</mo><mn>0</mn>`:                          "a &lt; b &amp; c &gt; 0",
		`<mi>` + "\ufffd" + `</mi>`: "[unreadable sign]",
	}
	for body, want := range cases {
		if got := AltHTML(ParsePaper(namespace + body + "</math>")); got != want {
			t.Errorf("%s: %q, want %q", body, got, want)
		}
	}
}

func TestAltHTMLNilAndProjectedIdempotence(t *testing.T) {
	if got := AltHTML(nil); got != "" {
		t.Errorf("AltHTML(nil) = %q, want empty", got)
	}
	source := `<math xmlns="http://www.w3.org/1998/Math/MathML"><mrow><mover accent="true"><mspace width="6.6pt"/><mo>˙</mo></mover><mspace width="-6.6pt"/></mrow><msub><mi>𝑥</mi><mn>1</mn></msub><mo>=</mo><msup><mi>ℝ</mi><mn>3</mn></msup></math>`
	raw := ParsePaper(source)
	projected := ParseRaw(ProjectPage(raw, map[string]any{}, nil))
	if got, want := AltHTML(projected), AltHTML(raw); got != want || got != "x\u0307<sub>1</sub> = ℝ<sup>3</sup>" {
		t.Errorf("projected=%q raw=%q, want %q", got, want, "x\u0307<sub>1</sub> = ℝ<sup>3</sup>")
	}
}

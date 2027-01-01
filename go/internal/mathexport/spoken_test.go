package mathexport

import (
	"testing"

	"github.com/sarielhp/relatex/internal/mathintent"
)

func mathOf(inner string) string {
	return `<math xmlns="http://www.w3.org/1998/Math/MathML">` + inner + `</math>`
}

// A formula's name in English words; "" is a formula they would not say well.
func TestSpokenName(t *testing.T) {
	for _, test := range []struct{ inner, want string }{
		{`<msub><mi>𝑐</mi><mi>𝑝</mi></msub><mo>/</mo><mtext>J/(kg K)</mtext>`,
			"c sub p slash capital J slash open parenthesis kg capital K close parenthesis"},
		{`<mi>𝛾</mi>`, "gamma"},
		{`<mi>𝛺</mi>`, "capital omega"},
		{`<mi>𝐠</mi><mtext> [m/s</mtext>`, "bold g open bracket m slash s"},
		{`<mi>ℒ</mi>`, "script capital L"},
		{`<mi>ℝ</mi>`, "double-struck R"},
		{`<mi>𝕜</mi>`, ""},
		{`<msup><mi>L</mi><mn>2</mn></msup>`, "capital L superscript 2"},
		{`<msub><mi>x</mi><mrow><mi>i</mi><mo>+</mo><mn>1</mn></mrow></msub><mo>−</mo><mn>0.5</mn>`, "x sub i plus 1, end sub minus 0.5"},
		{`<mover><mi>x</mi><mo>¯</mo></mover>`, "x with bar above"},
		{`<mover><mrow><mi>a</mi><mo>+</mo><mi>b</mi></mrow><mo>¯</mo></mover>`, ""},
		{`<mfrac><mi>a</mi><mrow><mi>b</mi><mi>c</mi></mrow></mfrac>`, "fraction a over b c, end fraction"},
		{`<msqrt><mi>n</mi></msqrt>`, "square root of n, end root"},
		{`<munderover><mo>∑</mo><mi>i</mi><mi>n</mi></munderover><mi>i</mi>`, "sum with i below and n above i"},
		{`<msup><mrow><mo>(</mo><mi>a</mi><mi>b</mi><mo>)</mo></mrow><mn>2</mn></msup>`,
			"open parenthesis a b close parenthesis superscript 2"},
		{`<msup><mrow><mi>a</mi><mi>b</mi></mrow><mn>2</mn></msup>`, ""},
		{`<mtext>Acc.</mtext><mo>↑</mo>`, "Acc up arrow"},
		{`<mtext>3D mAP</mtext><mo>≤</mo><mn>1,000</mn>`, "3D mAP less than or equal to 1,000"},
		{`<mi>𝑥</mi><mo>⪯</mo><mi>y</mi>`, ""},
		{`<mtable><mtr><mtd><mi>a</mi></mtd></mtr></mtable>`, ""},
		{`<msup><mrow></mrow><mn>2</mn></msup><mi>x</mi>`, ""},
		{`<msub><mrow></mrow><mtext>IC</mtext></msub><mo>↓</mo>`, "sub IC down arrow"},
		{`<msup><mrow></mrow><mrow><mo>−</mo><mn>1</mn></mrow></msup>`, "superscript minus 1, end superscript"},
		{`<msubsup><mrow></mrow><mn>2</mn><mo>′</mo></msubsup>`, "sub 2 prime"},
		{`<msup><mrow></mrow><mo>∘</mo></msup>`, "degrees"},
		{`<mi>x</mi><msub><mrow></mrow><mn>2</mn></msub>`, "x sub 2"},
		{`<msub><mi>𝒜</mi><mrow><mi>C</mi><mi>r</mi><mi>i</mi><mi>t</mi></mrow></msub>`, "script capital A sub Crit"},
		{`<msub><mi>𝒩</mi><mrow><mo>∖</mo><mi>d</mi></mrow></msub>`, "script capital N sub set minus d, end sub"},
		{`<msup><mi>𝐍</mi><mo>′</mo></msup>`, "bold capital N prime"},
		{`<msup><mi>f</mi><mo>″</mo></msup>`, "f double prime"},
		{`<msubsup><mi>p</mi><mn>1</mn><mo>′</mo></msubsup>`, "p sub 1 prime"},
		{`<msup><mi>f</mi><mrow><mo>′</mo><mo>∗</mo></mrow></msup>`, "f superscript prime star, end superscript"},
		{`<msup><mi>ℝ</mi><mn>3</mn></msup>`, "double-struck R superscript 3"},
		{`<msup><mn>45</mn><mo>∘</mo></msup>`, "45 degrees"},
		{`<msup><mn>1</mn><mo>∘</mo></msup>`, "1 degree"},
		{`<msup><mi>f</mi><mo>∘</mo></msup>`, "f superscript ring"},
		{`<msub><mi>J</mi><mrow><mi>𝑐</mi><mi>𝑜</mi><mi>𝑢</mi><mi>𝑔</mi><mi>ℎ</mi></mrow></msub>`, "capital J sub cough"},
		{`<msub><mi>T</mi><mrow><mi>i</mi><mi>j</mi><mi>k</mi></mrow></msub>`, "capital T sub i j k, end sub"},
		{`<mi>Eic</mi><msub><mi mathvariant="normal">k</mi><mn>7</mn></msub>`, ""},
		{`<mi>kg</mi><mspace width="0.167em"></mspace><mi mathvariant="normal">K</mi>`, "kg capital K"},
		{`<mi>Eic</mi><mspace width="0.2pt"></mspace><mi mathvariant="normal">k</mi>`, ""},
		{`<mi>sin</mi><mi>x</mi>`, "sin x"},
		{`<mroot><mi>x</mi><mrow/></mroot>`, ""},
		{`<mi>a</mi><mi>b</mi><mi>c</mi><mi>d</mi><mi>e</mi><mi>f</mi><mi>g</mi><mi>h</mi><mi>i</mi><mi>j</mi><mi>k</mi>` +
			`<mi>l</mi><mi>m</mi><mi>n</mi><mi>o</mi><mi>p</mi><mi>q</mi><mi>r</mi><mi>s</mi><mi>t</mi><mi>u</mi>`, ""},
	} {
		got, ok := SpokenName(ParsePaper(mathOf(test.inner)), "", nil, nil, PaperLetters{})
		if got != test.want || ok != (test.want != "") {
			t.Errorf("%s reads %q %v, want %q", test.inner, got, ok, test.want)
		}
	}
}

// A meaning the author approved is said in the review's wording; a draft leaves the formula as written.
func TestSpokenNameSaysAnApprovedMeaning(t *testing.T) {
	root := ParsePaper(mathOf(`<msup><mi>Y</mi><mi>T</mi></msup><mi>X</mi>`))
	hash := MeaningHash(root)
	for status, want := range map[string]string{
		MeaningConfirmed: "the transpose of capital Y, end transpose capital X",
		MeaningCorrected: "the transpose of capital Y, end transpose capital X",
		MeaningDrafted:   "capital Y superscript capital T capital X",
		MeaningRejected:  "capital Y superscript capital T capital X",
	} {
		meanings := Meanings{hash: {{Formula: hash, Concept: mathintent.Transpose, Node: "0", Args: []string{"0"}, Confidence: "high", Status: status}}}
		if got, _ := SpokenName(root, "", nil, meanings, PaperLetters{}); got != want {
			t.Errorf("%s: %q, want %q", status, got, want)
		}
	}
	norm := ParsePaper(mathOf(`<mo>‖</mo><mi>x</mi><mo>−</mo><mi>y</mi><mo>‖</mo>`))
	hash = MeaningHash(norm)
	meanings := Meanings{hash: {{Formula: hash, Concept: mathintent.Transpose, Node: "", Args: []string{"1"}, Status: MeaningConfirmed}}}
	if got, _ := SpokenName(norm, "", nil, meanings, PaperLetters{}); got != "the transpose of x" {
		t.Errorf("whole formula: %q", got)
	}
}

// An ε is a "variant epsilon" only in a paper that has an ϵ too, as in the names of its formulas.
func TestALetterIsAVariantBesideItsPlainForm(t *testing.T) {
	epsilon := mathOf("<mi>𝜀</mi>")
	for other, want := range map[string]string{"<mi>𝜖</mi>": "variant epsilon", "<mi>𝜃</mi>": "epsilon"} {
		if got, _ := SpokenName(ParsePaper(epsilon), "", nil, nil, PaperLettersOf([]string{epsilon, mathOf(other)})); got != want {
			t.Errorf("beside %s: %q, want %q", other, got, want)
		}
	}
	if got, _ := SpokenName(ParsePaper(mathOf("<mi>𝜛</mi>")), "", nil, nil, PaperLetters{}); got != "variant pi" {
		t.Errorf("ϖ is %q", got)
	}
}

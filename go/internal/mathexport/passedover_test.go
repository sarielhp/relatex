package mathexport

import "testing"

// Each form is one MathCAT 0.7.7 passed over whole or in part (tools/mathcat), beside what it is written as.
func TestWhatAReaderPassesOver(t *testing.T) {
	const open, end = `<math xmlns="http://www.w3.org/1998/Math/MathML">`, `</math>`
	const strut = `<mspace width="0pt" height="0.84em" depth="0.36em"/>`
	for name, form := range map[string][2]string{
		"a strut beside one sign": {`<mstyle displaystyle="true">` + strut + `<mo>=</mo></mstyle>`,
			`<mstyle displaystyle="true"><mrow>` + strut + `<mo>=</mo></mrow></mstyle>`},
		"a strut beside two signs":      {`<mstyle>` + strut + `<mo>=</mo><mi>x</mi></mstyle>`, ""},
		"a bold number":                 {`<mn>𝟏.𝟏𝟔</mn>`, `<mn intent="1.16">𝟏.𝟏𝟔</mn>`},
		"a bold number of one piece":    {`<mn>𝟏𝟑</mn>`, `<mn intent="bold-13">𝟏𝟑</mn>`},
		"one bold digit":                {`<mn>𝟏</mn>`, ""},
		"a bold digit and a full stop":  {`<mi>x</mi><mo>=</mo><mn>𝟎</mn><mo>.</mo>`, `<mi>x</mi><mo>=</mo><mn intent="bold-0">𝟎</mn><mo>.</mo>`},
		"a plain number":                {`<mn>13</mn>`, ""},
		"bold digits that end in a dot": {`<mn>𝟏𝟔.</mn>`, ""},
		"a differential after a letter": {`<mi>𝑢</mi><mspace width="0.167em"/><mi>𝑑</mi><mi>𝑢</mi>`,
			`<mi>𝑢</mi><mo>` + invisibleTimes + `</mo><mspace width="0.167em"/><mi>𝑑</mi><mi>𝑢</mi>`},
		"a letter after a kern": {`<mi>𝑢</mi><mspace width="0.05em"/><mi>𝑑</mi><mi>𝑢</mi>`, ""},
	} {
		root := ParseRaw(open + form[0] + end)
		changed := heardWhole(root)
		want := form[1]
		if want == "" {
			want = form[0]
		}
		if got := root.String(); got != ParseRaw(open+want+end).String() || changed != (form[1] != "") {
			t.Errorf("%s: %s, changed %v", name, got, changed)
		}
		if heardWhole(root) {
			t.Errorf("%s: changed again at the second time", name)
		}
	}
}

func TestWordsAreNoProducts(t *testing.T) {
	for _, word := range []string{"source", "neighbors", "word", "best", "first", "Prove", "Setup", "zkpoly", "switches", "definition", "area", "data", "words", "adjust"} {
		if !isLetterWord(word) {
			t.Errorf("%s is no word", word)
		}
	}
	for _, product := range []string{"ijkl", "aijk", "abcd", "iijj", "iajb", "udxdt", "fudx", "abab", "ABCD", "OABC", "dhdg", "TTFT", "abc", "iklm"} {
		if isLetterWord(product) {
			t.Errorf("%s is a word", product)
		}
	}
}

func TestWordsTypedAsLettersAreNamed(t *testing.T) {
	const open, end = `<math xmlns="http://www.w3.org/1998/Math/MathML">`, `</math>`
	for name, form := range map[string][2]string{
		"a word of letters": {`<mi>l</mi><mi>e</mi><mi>a</mi><mi>f</mi><mo>+</mo>`,
			`<mrow intent="_leaf"><mi>l</mi><mi>e</mi><mi>a</mi><mi>f</mi></mrow><mo>+</mo>`},
		"a word before a parenthesis": {`<mi>l</mi><mi>e</mi><mi>a</mi><mi>f</mi><mrow><mo>(</mo><mi>x</mi><mo>)</mo></mrow>`,
			`<mrow intent="_leaf"><mi>l</mi><mi>e</mi><mi>a</mi><mi>f</mi></mrow><mo>` + functionApplication + `</mo><mrow><mo>(</mo><mi>x</mi><mo>)</mo></mrow>`},
		"a function without its backslash": {`<mi>l</mi><mi>o</mi><mi>g</mi><mo>|</mo><mi>H</mi><mo>|</mo>`,
			`<mrow intent="_log"><mi>l</mi><mi>o</mi><mi>g</mi></mrow><mo>|</mo><mi>H</mi><mo>|</mo>`},
		"three factors": {`<mi>r</mi><mi>s</mi><mi>t</mi><mo>+</mo>`, `<mi>r</mi><mi>s</mi><mi>t</mi><mo>+</mo>`},
		"a word that ends in a script": {`<mi>g</mi><mi>u</mi><mi>e</mi><mi>s</mi><msub><mi>s</mi><mi>i</mi></msub>`,
			`<mrow intent="_(_guess,_sub,$index)"><mi>g</mi><mi>u</mi><mi>e</mi><mi>s</mi><msub><mi>s</mi><mi arg="index">i</mi></msub></mrow>`},
		"a word with a long index": {`<mi>g</mi><mi>u</mi><mi>e</mi><mi>s</mi><msub><mi>s</mi><mrow><mi>i</mi><mo>+</mo><mn>1</mn></mrow></msub>`,
			`<mi>g</mi><mi>u</mi><mi>e</mi><mi>s</mi><msub><mi>s</mi><mrow><mi>i</mi><mo>+</mo><mn>1</mn></mrow></msub>`},
	} {
		root := ParseRaw(open + form[0] + end)
		heardOnPage(root)
		want := form[1]
		if want == "" {
			want = form[0]
		}
		if got := root.String(); got != ParseRaw(open+want+end).String() {
			t.Errorf("%s: %s", name, got)
		}
	}
}

// TeX sets a bold decimal number as three pieces.
func TestABoldDecimalIsOneNumber(t *testing.T) {
	root := ParseRaw(`<math><mn>𝟏</mn><mo lspace="0" rspace="0">.</mo><mn>𝟏𝟔</mn></math>`)
	cleanSpeech(root)
	heardWhole(root)
	if got := root.String(); got != "<math><mn intent='1.16'>𝟏.𝟏𝟔</mn></math>" {
		t.Error(got)
	}
}

// A base with an index and an exponent has three parts: a times sign between them would be a fourth.
func TestNoSignIsPutIntoAnElementOfFixedParts(t *testing.T) {
	root := ParseRaw(`<math><msubsup><mi>x</mi><mspace width="0.167em"/><mi>y</mi></msubsup></math>`)
	heardWhole(root)
	if parts := root.Elements()[0].Elements(); len(parts) != 3 {
		t.Errorf("%d parts", len(parts))
	}
}

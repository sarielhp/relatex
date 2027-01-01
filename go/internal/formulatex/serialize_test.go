package formulatex

import (
	"strings"
	"testing"
)

const mathNS = `<math xmlns="http://www.w3.org/1998/Math/MathML"`

func inline(body string) string { return mathNS + ">" + body + "</math>" }

func TestWriteTokensAndScripts(t *testing.T) {
	cases := map[string]string{
		`<mi>𝑥</mi><mo>+</mo><mn>1</mn>`:                                     "x+1",
		`<msub><mi>𝑥</mi><mi>𝑖</mi></msub>`:                                  "x_i",
		`<msup><mi>𝜎</mi><mo>∗</mo></msup>`:                                  "\\sigma^{*}",
		`<msup><mi>𝑓</mi><mo>′</mo></msup>`:                                  "f'",
		`<msub><mi>𝑥</mi><mrow><mi>𝑖</mi><mo>+</mo><mn>1</mn></mrow></msub>`: "x_{i+1}",
		`<mfrac><mn>1</mn><mn>2</mn></mfrac>`:                                "\\frac{1}{2}",
		`<msqrt><mi>𝑥</mi></msqrt>`:                                          "\\sqrt{x}",
		`<mi mathvariant="double-struck">R</mi>`:                             "\\mathbb{R}",
		`<mi>ℝ</mi>`:                                                         "\\mathbb{R}",
		`<mi>𝑥</mi><mo lspace="0.278em" rspace="0.278em">≪̸</mo><mi>𝑦</mi>`:  "x\\not\\ll y",
		`<mi>𝑝̸</mi>`:                                                        "\\not p",
		`<mi>𝓖</mi>`:                                                         `\boldsymbol{\mathcal{G}}`,
		`<mtext class="bold">SHM</mtext>`:                                    `\text{\textbf{SHM}}`,
		`<mtext class="bold mono">a_b</mtext>`:                               `\text{\textbf{\texttt{a\_b}}}`,
		`<mtext>𝐈</mtext>`:                                                   `\text{\textbf{I}}`,
		`<mover><mi>𝑥</mi><mo>^</mo></mover>`:                                "\\hat{x}",
	}
	for body, want := range cases {
		formula, err := Write(inline(body))
		if err != nil || formula.Text != want {
			t.Errorf("Write(%s) = %q, %v; want %q", body, formula.Text, err, want)
		}
	}
}

// A name with \limits is a row that carries movablelimits="false", or one word that does (the stix fonts); one of two words
// is written with \underset.
func TestWriteNameLimits(t *testing.T) {
	m, i, n := `<mi mathvariant="normal">m</mi>`, `<mi mathvariant="normal">i</mi>`, `<mi mathvariant="normal">n</mi>`
	for base, want := range map[string]string{
		m + i + n:                           "\\min\\limits_a",
		n + i + m:                           "\\operatorname*{nim}\\limits_a",
		m + `<mspace width="0.167em"/>` + n: "\\underset{a}{\\mathrm{m}\\,\\mathrm{n}}",
	} {
		formula, err := Write(inline(`<munder><mrow movablelimits="false">` + base + `</mrow><mi>𝑎</mi></munder>`))
		if err != nil || formula.Text != want {
			t.Errorf("Write = %q, %v; want %q", formula.Text, err, want)
		}
	}
	for word, want := range map[string]string{
		`<mi mathvariant="normal" movablelimits="false">max</mi>`: "\\max\\limits_a",
		`<mi mathvariant="normal">max</mi>`:                       "\\max_a",
		`<mi mathvariant="normal">ess</mi>`:                       "\\operatorname*{ess}_a",
	} {
		formula, err := Write(inline(`<munder>` + word + `<mi>𝑎</mi></munder>`))
		if err != nil || formula.Text != want {
			t.Errorf("Write(%s) = %q, %v; want %q", word, formula.Text, err, want)
		}
	}
}

func TestWriteOperatorLimits(t *testing.T) {
	body := `<munderover><mo movablelimits="false">∫</mo><mn>0</mn><mi>𝑡</mi></munderover><mi>𝑓</mi>`
	formula, err := Write(inline(body))
	if err != nil || formula.Text != "\\int\\limits_0^tf" {
		t.Errorf("Write = %q, %v", formula.Text, err)
	}
}

// A letter under an arrow (\stackrel{\rightarrow}{p}, exported as an identifier by
// mathml.LetterIdentifiers) writes as the arrow accent over an ordinary atom, no \mathop.
func TestWriteLetterUnderArrow(t *testing.T) {
	body := `<mover><mi>𝑝</mi><mo lspace="0" rspace="0" stretchy="false">→</mo></mover>`
	formula, err := Write(inline(body))
	if err != nil || formula.Text != "\\vec{p}" {
		t.Errorf("Write = %q, %v", formula.Text, err)
	}
}

func TestWriteFencesAndOperatorNames(t *testing.T) {
	body := `<mrow><mi mathvariant="normal">s</mi><mi mathvariant="normal">i</mi><mi mathvariant="normal">n</mi></mrow>` +
		`<mspace width="0.167em"/><mrow><mo fence="true">(</mo><mi>𝑥</mi><mo fence="true">)</mo></mrow>`
	formula, err := Write(inline(body))
	if err != nil || formula.Text != "\\sin\\left(x\\right)" {
		t.Errorf("Write = %q, %v", formula.Text, err)
	}
}

func TestWriteAlignWithTag(t *testing.T) {
	mathml := mathNS + ` display="block"><mtable class="align"><mtr>` +
		`<mtd intent=":equation-label"><mtext>(3)</mtext></mtd>` +
		`<mtd columnalign="right"><mrow><mi>𝑥</mi></mrow></mtd>` +
		`<mtd columnalign="left"><mrow><mstyle displaystyle="true" scriptlevel="0"><mrow><mo>=</mo><mn>1</mn></mrow></mstyle></mrow></mtd>` +
		`</mtr></mtable></math>`
	formula, err := Write(mathml)
	if err != nil {
		t.Fatal(err)
	}
	if formula.Environment != "align*" || !strings.Contains(formula.Text, "x & =1") || !strings.Contains(formula.Text, "\\tag{3}") {
		t.Errorf("Write = %+v", formula)
	}
	if standalone := formula.Standalone(); !strings.HasPrefix(standalone, "\\begin{align*}") {
		t.Errorf("Standalone = %q", standalone)
	}
}

func TestWriteRaisedAnchor(t *testing.T) {
	body := `<mpadded depth="0pt" height="0pt" width="0pt"><mrow><mpadded voffset="12.5pt" width="0pt">` +
		`<mspace depth="0pt" height="0pt" width="0pt"/></mpadded></mrow></mpadded><mi>𝑥</mi>`
	formula, err := Write(inline(body))
	if err != nil || formula.Text != "\\smash{\\raisebox{12.5bp}{}}x" {
		t.Errorf("Write = %q, %v", formula.Text, err)
	}
}

func TestWriteUnsupportedIsAClass(t *testing.T) {
	_, err := Write(inline(`<mpadded><mfrac><mn>1</mn><mn>2</mn></mfrac></mpadded>`))
	if err == nil || !strings.HasPrefix(err.Error(), "mpadded around") {
		t.Errorf("err = %v", err)
	}
}

func TestOneGroup(t *testing.T) {
	cases := map[string]bool{"{a b}": true, "{a}{b}": false, "{\\{}": true, "a": false, "{}": true}
	for text, want := range cases {
		if got := oneGroup(text); got != want {
			t.Errorf("oneGroup(%q) = %v", text, got)
		}
	}
	if got := group("{a b}"); got != "{a b}" {
		t.Errorf("group = %q", got)
	}
}

// The style of the words of a text is the writer's own command: the round trip compares the words alone.
func TestPlainWords(t *testing.T) {
	want := inline(`<mi>𝐈</mi><mtext class="bold">I</mtext>`)
	if got := plainWords(inline(`<mi>𝐈</mi><mtext class="bold">𝐈</mtext>`)); got != want {
		t.Errorf("%s", got)
	}
}

package typstmath

import (
	"strings"
	"testing"
)

func bar(sign, before, after string) string {
	return `<mo lspace="` + before + `" rspace="` + after + `" stretchy="false">` + sign + `</mo>`
}

// No blank beside a bar, which Typst would print; the space LaTeX recorded at it is written, and no sign is made of a bar and its
// neighbour.
func TestNoBlankBesideABar(t *testing.T) {
	const f, g = "<mi>𝑓</mi>", "<mi>𝑔</mi>"
	norm := bar("‖", "0", "0") + f + bar("‖", "0", "0")
	for body, want := range map[string]string{
		"<mn>2</mn>" + norm: "2||f||",
		bar("‖", "0", "0") + f + "<msub>" + bar("‖", "0", "0") + "<mi>𝑋</mi></msub>" + g: `||f||_X""g`,
		norm + norm: `||f||""||f||`,
		`<mo>[</mo>` + bar("|", "0", "0") + f + bar("|", "0", "0") + `<mo>]</mo>`:                     `[""|f|""]`,
		f + bar("|", "0.278em", "0.278em") + g:                                                        `f class("relation", |) g`,
		"<mi>sup</mi>" + bar("‖", "0.167em", "0") + f + bar("‖", "0", "0"):                            "sup thin||f||",
		f + "<mo>,</mo>" + bar("|", "0.167em", "0") + g + bar("|", "0", "0"):                          "f ,|g|",
		bar("|", "0", "0") + f + bar("|", "0", "0.278em") + `<mo>→</mo><mn>0</mn>`:                    "|f| -> 0",
		"<msup><mrow>" + bar("|", "0", "0") + f + bar("|", "0", "0") + "</mrow><mn>2</mn></msup>" + g: "attach(|f|, t: 2) g",
	} {
		if got := new(MathWriter).Convert(`<math xmlns="http://www.w3.org/1998/Math/MathML">` + body + `</math>`); got != want {
			t.Errorf("%s\n got %s\nwant %s", body, got, want)
		}
	}
}

// The bars of \left| and \right| grow with what stands between them; a bracket and a bar (\left| x \right\rangle) do too.
func TestStretchedBars(t *testing.T) {
	fenced := func(open, inside, end string) string {
		return `<math display="block"><mrow><mo fence="true">` + open + `</mo>` + inside + `<mo fence="true">` + end + `</mo></mrow></math>`
	}
	const part = "<mfrac><mi>𝑎</mi><mi>𝑏</mi></mfrac>"
	for formula, want := range map[string]string{
		fenced("|", part, "|"):                   "lr(|frac(a, b)|)",
		fenced("|", part, "⟩"):                   "lr(|frac(a, b) chevron.r)",
		fenced("(", part, ")"):                   "( frac(a, b) )",
		fenced("|", part+"<mo>;</mo>"+part, "|"): `|frac(a, b) \; frac(a, b)|`,
		// papers4/1041: the brace is never closed
		fenced("|", "<mo>{</mo><mi>𝑎</mi>", "|"):                              "|{ a|",
		"<math>" + bar("|", "0", "0") + part + bar("|", "0", "0") + "</math>": "|frac(a, b)|",
	} {
		if got := new(MathWriter).Convert(formula); got != want {
			t.Errorf("%s\n got %s\nwant %s", formula, got, want)
		}
	}
}

// Typst grows round, square and curly brackets by itself, no others (books/0002, \left\langle and \overwithdelims).
func TestAngleAndFloorBracketsGrow(t *testing.T) {
	const part = "<mfrac><mi>𝑎</mi><mi>𝑏</mi></mfrac>"
	for _, test := range []struct{ open, end, marks, want string }{
		{"⟨", "⟩", ` fence="true" data-relatex-height="2.4"`, "lr(chevron.l frac(a, b) chevron.r)"},
		{"⟨", "⟩", ` lspace="0" rspace="0"`, "lr(chevron.l frac(a, b) chevron.r)"},
		{"⌊", "⌋", ` fence="true"`, "lr(floor.l frac(a, b) floor.r)"},
		{"⟨", "⟩", ` stretchy="false"`, "chevron.l frac(a, b) chevron.r"},
		{"⟨", "⟩", ` fence="true" data-relatex-height="1"`, "chevron.l frac(a, b) chevron.r"},
	} {
		formula := `<math display="block"><mrow><mo` + test.marks + `>` + test.open + `</mo>` + part + `<mo` + test.marks + `>` + test.end + `</mo></mrow></math>`
		if got := new(MathWriter).Convert(formula); got != test.want {
			t.Errorf("%s\n got %s\nwant %s", formula, got, test.want)
		}
	}
}

// In a line of text the brackets of \left and \right have their printed height, whatever kinds they are; those no higher than a letter
// and all others stay as they are (papers3/0563, papers3/0543).
func TestGrownFences(t *testing.T) {
	fenced := func(open, height, inside, end string) string {
		mark := `<mo fence="true">`
		if height != "" {
			mark = `<mo data-relatex-height="` + height + `" fence="true">`
		}
		return mark + open + `</mo>` + inside + mark + end + `</mo>`
	}
	const part = "<mfrac><mi>𝑎</mi><mi>𝑏</mi></mfrac>"
	const table = "<mrow><mtable><mtr><mtd><mi>𝑎</mi></mtd><mtd><mi>𝑏</mi></mtd></mtr><mtr><mtd><mi>𝑏</mi></mtd><mtd><mi>𝑎</mi></mtd></mtr></mtable><mspace width=\"0.1em\"/></mrow>"
	for formula, want := range map[string]string{
		"<mrow>" + fenced("(", "1.800", part, ")") + "</mrow>":                     "lr(size: #1.8em, ( frac(a, b) ))",
		fenced("(", "1.800", part, "]"):                                            `lr(size: #1.8em, \( frac(a, b) \])`,
		fenced("|", "1.200", part, "|"):                                            "lr(size: #1.2em, |frac(a, b)|)",
		fenced("(", "", part, ")"):                                                 "lr(size: #100%, ( frac(a, b) ))",
		fenced("(", "3.600", table, ")"):                                           "lr(size: #100%, ( display(mat(delim: #none, a, b; b, a)) ))",
		fenced("(", "1.000", part, ")"):                                            "( frac(a, b) )",
		fenced("(", "1.800", "<mo>{</mo><mi>𝑎</mi>", ")"):                          "( { a )",
		`<mo stretchy="false">(</mo>` + part + `<mo stretchy="false">)</mo>`:       "( frac(a, b) )",
		"<mn>2</mn><mrow>" + fenced("[", "1.450", part, "]") + "</mrow><mi>𝑐</mi>": "2 lr(size: #1.45em, [ frac(a, b) ]) c",
	} {
		if got := new(MathWriter).Convert("<math>" + formula + "</math>"); got != want {
			t.Errorf("%s\n got %s\nwant %s", formula, got, want)
		}
	}
}

// A bracket of \\left or \\right without a partner is as high as what it stands beside.
func TestLoneBracketGrows(t *testing.T) {
	for _, test := range []struct{ mathml, want string }{
		{`<math display="block"><mrow><mfrac><mi>a</mi><mi>b</mi></mfrac><mo fence="true" data-relatex-height="2.4">}</mo></mrow></math>`, `lr(frac(a, b) \})`},
		{`<math display="block"><mrow><mo fence="true" data-relatex-height="2.4">[</mo><mfrac><mi>a</mi><mi>b</mi></mfrac><mo>,</mo></mrow></math>`, `lr(\[ frac(a, b) \,)`}, // papers4/1108
		{`<math display="block"><mrow><mi>a</mi><mo fence="true" data-relatex-height="1">}</mo></mrow></math>`, `a }`},
		{`<math display="block"><mrow><mspace width="1em"/><mo fence="true" data-relatex-height="2.4">}</mo></mrow></math>`, `quad }`},
	} {
		if got := strings.TrimSpace((&MathWriter{}).Convert(test.mathml)); got != test.want {
			t.Errorf("%s = %q, want %q", test.mathml, got, test.want)
		}
	}
}

// A bracket of \left with \right. grows with its row; what ends the row on the other side, a binomial or a space, is no bracket of it, and
// a space there stays behind the row (books/0002).
func TestABracketOnTheLeftAlone(t *testing.T) {
	const open = `<mo data-relatex-height="2.400" fence="true" lspace="0" rspace="0" symmetric="true">`
	const binomial = `<mrow><mo>(</mo><mfrac linethickness="0"><mi>𝑛</mi><mi>𝑖</mi></mfrac><mo>)</mo></mrow>`
	const space = `<mspace width="0.500em"/>`
	for body, want := range map[string]string{
		`<mrow>` + open + `[</mo>` + binomial + space + `</mrow>`:          `lr(\[ binom(n, i))`,
		`<mrow>` + open + `{</mo><mi>𝑎</mi>` + space + `</mrow><mo>,</mo>`: `lr(\{ a) thick ,`,
		`<mrow>` + binomial + open + `]</mo></mrow>`:                       `lr(binom(n, i) \])`,
		`<mrow><mi>𝑎</mi>` + space + `</mrow><mi>𝑏</mi>`:                   `a thick b`,
	} {
		if got := new(MathWriter).Convert(`<math display="block">` + body + `</math>`); got != want {
			t.Errorf("%s\n got %s\nwant %s", body, got, want)
		}
	}
}

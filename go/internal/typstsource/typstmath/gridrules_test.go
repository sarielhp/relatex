package typstmath

import (
	"strings"
	"testing"
	"time"
)

const black = `mathbackground="#000000" `

// upright and across are lines of a stack as LuaMML records them; an array's | has one piece for every row.
func upright(x, foot, height string) string { return placedRule(x, foot, "0.4", height, black) }
func across(y, width string) string         { return placedRule("0", y, width, "0.4", black) }

func twoRows() string {
	return placed("5", "9", "<mi>a</mi>") + placed("24", "9", "<mi>b</mi>") + placed("5", "-6", "<mi>c</mi>") + placed("24", "-6", "<mi>d</mi>")
}

// The lines of an array stand between the rows and columns they separate (papers4/1059).
func TestLinesOfAMatrixAreDrawn(t *testing.T) {
	const rows = "a, b; c, d))"
	convertMathml(t, fencedStack(twoRows()+upright("18", "6", "15")+upright("18", "-9", "15")+across("4", "40")),
		`display(mat(delim: "(", augment: #(hline: (1,), vline: (1,)), row-gap: #0.5em, `+rows)
	// One piece as high as the stack; the two lines of || are one.
	convertMathml(t, fencedStack(twoRows()+upright("18", "-10", "30")+upright("20", "-10", "30")), `display(mat(delim: "(", augment: #(vline: (1,)), `+rows)
}

// A double line between two rows is no long equals sign (Codex's review of 2026-12-29).
func TestADoubleLineOfAMatrixIsNoEqualsSign(t *testing.T) {
	got := new(MathWriter).Convert(fencedStack(twoRows() + across("4", "40") + across("1.6", "40")))
	if strings.Contains(got, "=") || !strings.Contains(got, "hline") {
		t.Errorf("written as %s", got)
	}
}

// Formulas inside one another are written in a time that grows with their length, not doubled by each level.
func TestDeepFormulasAreWrittenOnce(t *testing.T) {
	for name, form := range map[string][2]string{
		"primes":    {"<msubsup>", "<mn>0</mn><mo>′</mo></msubsup>"},
		"integrals": {"<msub><mo>∫</mo><mrow>", "<mi>t</mi></mrow></msub>"},
	} {
		started := time.Now()
		new(MathWriter).Convert("<math>" + strings.Repeat(form[0], 40) + "<mi>x</mi>" + strings.Repeat(form[1], 40) + "</math>")
		if took := time.Since(started); took > 5*time.Second {
			t.Errorf("%s took %v", name, took)
		}
	}
}

// A stack without fences is a table when it has lines (papers5/1370), and lines at its edges make it a grid: Typst's
// mat draws its other lines over the entries beside one at an edge.
func TestRuledStackWithoutFences(t *testing.T) {
	stack := func(rules string) string {
		return `<math><mpadded depth="10pt" height="20pt" width="40pt"><mrow>` + twoRows() + rules + `</mrow></mpadded></math>`
	}
	convertMathml(t, stack(across("4", "40")), `display(mat(delim: #none, augment: #(hline: (1,)), row-gap: #0.5em, a, b; c, d))`)
	got := (&MathWriter{}).Convert(stack(across("20", "40") + across("4", "40") + upright("0", "-10", "30")))
	for _, want := range []string{"grid(columns: 2, ", "grid.hline(y: 0, ", "grid.hline(y: 1, ", "grid.vline(x: 0, ", "$a$, $b$, $c$, $d$)]"} {
		if !strings.Contains(got, want) {
			t.Errorf("grid = %q, want %q", got, want)
		}
	}
	if printed := compiledMath(t, got); printed[0] != "𝑎𝑏𝑐𝑑" {
		t.Errorf("grid prints %q", printed[0])
	}
}

// \boxed keeps its frame: LuaMML records the two sides of the box beside the formula.
func TestFramedFormula(t *testing.T) {
	stack := func(rules string) string {
		return `<math><mpadded depth="3pt" height="9pt" width="14pt"><mrow>` + placed("3", "0", "<mi>E</mi>") + rules + `</mrow></mpadded></math>`
	}
	convertMathml(t, stack(upright("0", "-3", "12")+upright("13.6", "-3", "12")), `#box(stroke: 0.4pt, inset: 2.99pt)[#set par(leading: 0pt);$E$]""`)
	convertMathml(t, stack(across("8.6", "14")+upright("0", "-3", "12")+upright("13.6", "-3", "12")+across("-3", "14")),
		`#box(stroke: 0.4pt, inset: 2.99pt)[#set par(leading: 0pt);$E$]""`)
	writer := &MathWriter{}
	if got := writer.Convert(stack(upright("0", "-3", "12"))); got != "E" || writer.TakeLost() != undrawnLines {
		t.Errorf("a lone side: %q, want the formula alone and a loss", got)
	}
	if writer.TakeLost() != "" {
		t.Error("a loss is told twice")
	}
}

// The words of \fbox{one \textit{two} three} are pieces of one line; the cells of an array stand farther from its lines.
func TestFramedWords(t *testing.T) {
	stack := func(pieces string) string {
		return `<math><mpadded depth="3pt" height="9pt" width="60pt"><mrow>` + across("8.6", "60") + upright("0", "-3", "12") + pieces +
			upright("59.6", "-3", "12") + across("-3", "60") + `</mrow></mpadded></math>`
	}
	const frame = `#box(stroke: 0.4pt, inset: 2.99pt)[#set par(leading: 0pt);$`
	convertMathml(t, stack(placed("3.4", "0", "<mtext>one </mtext>")+placed("20", "0", `<mtext class="italic">two </mtext>`)+placed("40", "0", "<mtext>three</mtext>")),
		frame+`"one "italic("two ")"three"$]""`)
	convertMathml(t, stack(placed("3.4", "0", "<mtext>one</mtext>")+placed("20", "0", `<mi>x</mi>`)), frame+`"one" x$]""`)
	for name, pieces := range map[string]string{
		"cells":    placed("5.4", "0", "<mtext>one</mtext>") + placed("30", "0", "<mtext>two</mtext>"),
		"no words": placed("3.4", "0", "<mi>x</mi>") + placed("20", "0", "<mi>y</mi>"),
		"two rows": placed("3.4", "4", "<mtext>one</mtext>") + placed("3.4", "-3", "<mtext>two</mtext>"),
	} {
		if got := (&MathWriter{}).Convert(stack(pieces)); strings.Contains(got, frame) {
			t.Errorf("%s: %s", name, got)
		}
	}
}

// Words in two faces stand one against the other: Typst prints a space of the source beside a string.
func TestWordsInTwoFacesHaveOnePrintedSpace(t *testing.T) {
	for source, want := range map[string]string{
		`<mtext class="bold">R</mtext><mtext>ead </mtext><mi>x</mi>`:                                                            `bold("R")"ead "x`,
		`<mtext>say "a" </mtext><mtext class="mono">b</mtext><mi>x</mi>`:                                                        `"say \"a\" "mono("b")x`,
		`<mtext>if </mtext><mi>x</mi><mtext class="italic">is</mtext>`:                                                          `"if "x italic("is")`,
		`<mpadded width="9pt"><mtext class="bold">Case 1:</mtext></mpadded><mpadded width="9pt"><mtext>if so</mtext></mpadded>`: `bold("Case 1:") "if so"`,
	} {
		convertMathml(t, `<math>`+source+`</math>`, want)
	}
}

// \text{\underline{SHM}} keeps its line (papers6/1440); one as wide as something else is no underline.
func TestUnderlinedWords(t *testing.T) {
	word := func(rule string) string {
		return `<math><mi>x</mi><mpadded depth="2pt" height="6pt" width="24pt"><mrow>` + placed("0", "0", "<mtext>SHM</mtext>") + rule + `</mrow></mpadded></math>`
	}
	convertMathml(t, word(across("-2", "24")), `x underline("SHM")`)
	// \text{\sout{old}} has its line through the words.
	convertMathml(t, word(across("2", "24")), `x cancel("SHM", length: #100%, angle: #90deg)`)
	writer := &MathWriter{}
	if got := writer.Convert(word(across("-2", "12"))); strings.Contains(got, "underline") || writer.TakeLost() != undrawnLines {
		t.Errorf("half a line: %q, want the word alone and a loss", got)
	}
}

// A line beside a part of the matrix has no form in Typst's mat: it is left out and told.
func TestPartialLineIsALoss(t *testing.T) {
	writer := &MathWriter{}
	got := writer.Convert(fencedStack(twoRows() + across("4", "15") + upright("18", "6", "15")))
	if got != `display(mat(delim: "(", a, b; c, d))` || writer.TakeLost() != undrawnLines {
		t.Errorf("matrix = %q, want it without the lines and a loss", got)
	}
}

// The lines that MathML itself gives a table, the | and \hline of an array.
func TestLinesOfATable(t *testing.T) {
	rows := `<mtr><mtd><mi>a</mi></mtd><mtd><mi>b</mi></mtd></mtr><mtr><mtd><mi>c</mi></mtd><mtd><mi>d</mi></mtd></mtr>`
	fenced := func(attributes string) string {
		return `<math><mo>(</mo><mtable` + attributes + `>` + rows + `</mtable><mo>)</mo></math>`
	}
	convertMathml(t, fenced(` columnlines="solid"`), `display(mat(delim: "(", augment: #(vline: (1,)), a, b; c, d))`)
	convertMathml(t, fenced(` columnlines="none"`), `display(mat(delim: "(", a, b; c, d))`)
	writer := &MathWriter{}
	if got := writer.Convert(fenced(` columnlines="none" frame="solid"`)); strings.Count(got, "grid.vline")+strings.Count(got, "grid.hline") != 4 {
		t.Errorf("framed table = %q, want its four sides", got)
	}
}

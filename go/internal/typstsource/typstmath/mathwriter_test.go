package typstmath

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// The mathematical italic Greek block starts at U+1D6E2 (greek_test.go).
const greekItalic = 0x1D6E2

// The six Typst math writer defects of the 2026-12-11 audit, from the real MathML in the
// stored document models (plans/status/typst-audit-2026-12-11). Each fix keeps its refusal
// case: markup the fix does not recognise converts exactly as before.

func convertMathml(t *testing.T, mathml, want string) {
	t.Helper()
	if got := (&MathWriter{}).Convert(mathml); got != want {
		t.Errorf("convert = %q, want %q", got, want)
	}
}

// Bug 1 (papers5/1185): an accent over a scripted base is a mover over phantom mspaces,
// negative mspaces, then the real base as the next sibling.
func TestPhantomAccentTakesFollowingBase(t *testing.T) {
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mrow><mover><mrow><mspace depth="0.000000pt" height="4.289457pt" width="5.693919pt"/><mspace width="0.553pt"/></mrow><mo>˙</mo></mover><mspace width="-0.553pt"/><mspace width="-5.694pt"/></mrow><msup><mi>𝑥</mi><mrow><mo lspace="0" rspace="0" stretchy="false">[</mo><mi>𝑖</mi><mo lspace="0" rspace="0" stretchy="false">]</mo></mrow></msup></math>`,
		`dot(x)^([ i ])`)
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mrow><mover><mrow><mspace depth="0.000000pt" height="6.807784pt" width="8.565125pt"/><mspace width="2.767pt"/></mrow><mo>¯</mo></mover><mspace width="-2.767pt"/><mspace width="-8.565pt"/></mrow><msubsup><mi>𝒳</mi><mrow><mi>𝑢</mi><mi>𝑛</mi><mi>𝑠</mi><mi>𝑎</mi><mi>𝑓</mi><mi>𝑒</mi><mo lspace="0" rspace="0">,</mo><mi>𝑘</mi><mo lspace="0" rspace="0">,</mo><mi>𝑗</mi></mrow><mrow><mo lspace="0" rspace="0" stretchy="false">[</mo><mi>𝑖</mi><mo lspace="0" rspace="0" stretchy="false">]</mo></mrow></msubsup></math>`,
		`macron(cal(X))_(u n s a f e , k , j)^([ i ])`)
	// One phantom mspace, inside a subscript (papers5/1185: h_{p_{\tilde{k}}}).
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><msub><mi>ℎ</mi><mrow><mrow><mover><mspace depth="0.000000pt" height="3.459242pt" width="3.857103pt"/><mo>˜</mo></mover><mspace width="-3.857pt"/></mrow><mi>𝑘</mi></mrow></msub></math>`,
		`h_tilde(k)`)
	// Refusals: a phantom accent with no following base, and an accent over a real base.
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mrow><mover><mspace width="5.693919pt"/><mo>˙</mo></mover><mspace width="-5.694pt"/></mrow></math>`,
		`dot(thick)`)
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mover><mi>𝑥</mi><mo>^</mo></mover></math>`,
		`hat(x)`)
}

// Bug 1 (papers5/1229): scripts on an empty base hang on the preceding token.
func TestEmptyBaseScriptsHangOnPreviousToken(t *testing.T) {
	convertMathml(t, `<math display="block" xmlns="http://www.w3.org/1998/Math/MathML"><mpadded depth="1.494381pt" height="6.864213pt" width="10.732610pt"><mrow><mpadded depth="0pt" height="0pt" lspace="0.000000pt" voffset="0.000000pt" width="0pt"><mtext>F</mtext></mpadded><mpadded depth="0pt" height="0pt" lspace="6.087159pt" voffset="0.000000pt" width="0pt"><mspace depth="0.000000pt" height="0.000000pt" width="0pt"/></mpadded><mpadded depth="0pt" height="0pt" lspace="6.087159pt" voffset="-1.494381pt" width="0pt"><mrow><mstyle displaystyle="true" scriptlevel="0"><msub><mrow/><mi>𝑑</mi></msub></mstyle></mrow></mpadded></mrow></mpadded></math>`,
		`"F"_d`)
	// Refusal: an empty-base script with nothing before it stays on "".
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><msub><mrow/><mi>𝑑</mi></msub></math>`,
		`""_d`)
}

// Bug 2 (papers2/0340): M'_0 is msubsup(M, 0, ′); the subscript must not drop.
func TestPrimeSuperscriptKeepsSubscript(t *testing.T) {
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><msubsup><mi>𝑀</mi><mn>0</mn><mo>′</mo></msubsup></math>`,
		`M'_0`)
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mi>𝑀</mi><mo>′′</mo></msup></math>`,
		`M''`)
	// Refusals: a lone prime, and a non-prime superscript.
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mi>𝑀</mi><mo>′</mo></msup></math>`,
		`M'`)
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><msubsup><mi>𝐸</mi><mi>𝑛</mi><mi>∗</mi></msubsup></math>`,
		`E_n^(ast.op)`)
}

// Bug 3 (papers4/0864): ( mfrac linethickness=0 ) is \binom / {k \choose 2}.
func TestZeroThicknessFracInFencesIsBinom(t *testing.T) {
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mo>(</mo><mfrac linethickness="0.000000pt"><mi>𝑘</mi><mn>2</mn></mfrac><mo>)</mo></math>`,
		`binom(k, 2)`)
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mo stretchy="false">)</mo><mrow><mo>(</mo><mfrac linethickness="0.000000pt"><mi>𝑘</mi><mn>2</mn></mfrac><mo>)</mo></mrow></msup></math>`,
		`)^binom(k, 2)`)
	// Refusal: a ruled fraction in fences stays a fraction.
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mo>(</mo><mfrac linethickness="0.500000pt"><mi>𝑘</mi><mn>2</mn></mfrac><mo>)</mo></math>`,
		`( frac(k, 2) )`)
}

// Bug 4 (papers4/1144): cases rows starting with & stack as positioned mpadded chunks.
func TestCasesStackKeepsAllRows(t *testing.T) {
	convertMathml(t, `<math display="block" xmlns="http://www.w3.org/1998/Math/MathML"><mrow><mo fence="true" symmetric="true">{</mo><mpadded depth="10.659976pt" height="15.641296pt" width="123.763989pt"><mrow><mpadded depth="0pt" height="0pt" lspace="0.000000pt" voffset="6.435887pt" width="0pt"><mspace depth="3.945227pt" height="9.205409pt" width="9.962640pt"/></mpadded><mpadded depth="0pt" height="0pt" lspace="9.962640pt" voffset="6.435887pt" width="0pt"><mrow><msup><mi>∇</mi><mn>2</mn></msup><mi>𝑥</mi><mo>=</mo><mi>𝑦</mi></mrow></mpadded><mpadded depth="0pt" height="0pt" lspace="115.420247pt" voffset="6.435887pt" width="0pt"><mspace depth="0.000000pt" height="4.494255pt" width="4.469370pt"/></mpadded><mpadded depth="0pt" height="0pt" lspace="9.962640pt" voffset="-6.714749pt" width="0pt"><mrow><mi>𝑥</mi><mo>=</mo><mn>0</mn></mrow></mpadded></mrow></mpadded><mspace width="1.196pt"/></mrow></math>`,
		`cases(nabla^2 x = y, x = 0)`)
	// Refusal: a brace over a plain (unstacked) row is no cases; its trailing
	// spacing drops (defect 3: invisible spacing at an equation's end).
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mrow><mo fence="true">{</mo><mspace width="9.962640pt"/></mrow></math>`,
		`{`)
}

// Bug 5 (papers6/0383, papers4/1144): \underbrace / \overbrace are two-row tables with a
// lone brace glyph; the label is the munder/mover part or the outer table's other row.
func TestBraceTablesAreUnderAndOverbrace(t *testing.T) {
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><munder><mtable><mtr><mtd><mrow><mi>𝑥</mi><mo>+</mo><mi>𝑦</mi></mrow></mtd></mtr><mtr><mtd><mrow><mo stretchy="true">⏟</mo></mrow></mtd></mtr></mtable><mpadded depth="1.509780pt" height="4.728195pt" width="63.503211pt"><mrow><mpadded depth="0pt" height="0pt" lspace="0.000000pt" voffset="0.000000pt" width="0pt"><mtext>label</mtext></mpadded></mrow></mpadded></munder></math>`,
		`underbrace(x + y, "label")`)
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mover><mtable><mtr><mtd><mrow><mo stretchy="true">⏞</mo></mrow></mtd></mtr><mtr><mtd><mrow><mi>𝑥</mi><mo>+</mo><mi>𝑦</mi></mrow></mtd></mtr></mtable><mtext>top</mtext></mover></math>`,
		`overbrace(x + y, "top")`)
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mtable><mtr><mtd><mrow><mtable><mtr><mtd><mrow><mi>𝑥</mi><mo>+</mo><mi>𝑦</mi></mrow></mtd></mtr><mtr><mtd><mrow><mo stretchy="true">⏟</mo></mrow></mtd></mtr></mtable></mrow></mtd></mtr><mtr><mtd><mrow><mtext>Branch</mtext></mrow></mtd></mtr></mtable></math>`,
		`underbrace(x + y, "Branch")`)
	// Refusal: a two-row table without a brace glyph stays a matrix.
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mtable><mtr><mtd><mi>𝑥</mi></mtd></mtr><mtr><mtd><mi>𝑦</mi></mtd></mtr></mtable></math>`,
		`display(mat(delim: #none, x; y))`)
}

// Bug 6: mathvariant="bold" is bold upright, not plain.
func TestBoldMathvariantIsBoldUpright(t *testing.T) {
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi mathvariant="bold">H</mi></math>`,
		`bold(upright(H))`)
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi mathvariant="bold">NMSE</mi></math>`,
		`bold("NMSE")`)
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mtext mathvariant="bold">H</mtext></math>`,
		`bold("H")`)
	// Refusal: the normal variant is unchanged (one upright letter merges to a quoted word).
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi mathvariant="normal">H</mi></math>`,
		`"H"`)
}

// Alignment tables (papers2/0469 eqnarray, papers4/1144 aligned in an align) are equation
// rows, not one-row matrices; the manual number cell is the equation label.
func TestAlignmentTablesAreEquationRows(t *testing.T) {
	convertMathml(t, `<math display="block" xmlns="http://www.w3.org/1998/Math/MathML"><mtable class="eqnarray"><mtr><mtd intent=":equation-label"><mtext>(3)</mtext></mtd><mtd columnalign="right"><mrow><mtext>not enough food</mtext></mrow></mtd><mtd columnalign="center"><mrow><mi>≡</mi></mrow></mtd><mtd columnalign="left"><mrow><mi>𝑥</mi></mrow></mtd></mtr></mtable></math>`,
		`"not enough food" & equiv &  & x`)
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mtable class="aligned"><mtr><mtd><mi>𝑥</mi></mtd><mtd><mo>=</mo></mtd><mtd><mi>𝑦</mi></mtd></mtr><mtr><mtd><mi>𝑎</mi></mtd><mtd><mo>=</mo></mtd><mtd><mi>𝑏</mi></mtd></mtr></mtable></math>`,
		"x & = & y \\\n  a & = & b")
	// An aligned nested in an align has no class, only alternating column alignment.
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mtable columnalign="right left right"><mtr><mtd><mi>𝑥</mi></mtd><mtd><mo>=</mo></mtd><mtd><mi>𝑦</mi></mtd></mtr><mtr><mtd><mi>𝑎</mi></mtd><mtd><mo>=</mo></mtd><mtd><mi>𝑏</mi></mtd></mtr></mtable></math>`,
		"x & = & y \\\n  a & = & b")
	// Refusals: an unclassed table, and a uniformly centred matrix, stay matrices.
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mtable><mtr><mtd><mi>𝑥</mi></mtd><mtd><mi>𝑦</mi></mtd></mtr><mtr><mtd><mi>𝑎</mi></mtd><mtd><mi>𝑏</mi></mtd></mtr></mtable></math>`,
		`display(mat(delim: #none, x, y; a, b))`)
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mtable columnalign="center center"><mtr><mtd><mi>𝑥</mi></mtd><mtd><mi>𝑦</mi></mtd></mtr></mtable></math>`,
		`display(mat(delim: #none, x, y))`)
}

// Review fixes: each refusal reproduces the input the first version mangled.
func TestEmptyBaseScriptKeepsPrescripts(t *testing.T) {
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mn>2</mn><mi>x</mi><msup><mrow/><mn>14</mn></msup><mi>C</mi></math>`,
		`2 x ""^14 C`)
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>x</mi><msub><mrow/><mn>2</mn></msub><msub><mi>F</mi><mn>1</mn></msub></math>`,
		`x ""_2 F_1`)
}

func TestPhantomAccentNeedsNegativeSpaces(t *testing.T) {
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mover><mspace width="5pt"/><mo>^</mo></mover><mo>+</mo><mi>x</mi></math>`,
		`hat(thick) + x`)
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><munder><mspace width="5pt"/><mo>‾</mo></munder><mo>+</mo><mi>x</mi></math>`,
		`underline(thick) + x`)
}

// A ";" between two bracketed stacks is no close of the opening fence
// (papers4/1159: h_t = [stack; stack]): the stacks stay plain mats between the
// plain fences instead of the first taking "[" as its delimiter.
func TestDelimitedTableNeedsMatchingClose(t *testing.T) {
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mo>[</mo><mtable><mtr><mtd><mi>a</mi></mtd></mtr><mtr><mtd><mi>b</mi></mtd></mtr></mtable><mo>;</mo><mtable><mtr><mtd><mi>c</mi></mtd></mtr><mtr><mtd><mi>d</mi></mtd></mtr></mtable><mo>]</mo></math>`,
		`[ display(mat(delim: #none, a; b)) \; display(mat(delim: #none, c; d)) ]`)
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mo>[</mo><mtable><mtr><mtd><mi>a</mi></mtd></mtr><mtr><mtd><mi>b</mi></mtd></mtr></mtable><mo>]</mo></math>`,
		`display(mat(delim: "[", a; b))`)
}

// The rows' equation labels (papers3/0846's multline tags): rows drops the cells,
// labelTags reads them back, an empty cell leaves its row unlabelled.
func TestLabelTagsFromEquationLabelCells(t *testing.T) {
	got := (&MathWriter{}).LabelTags(`<math display="block" xmlns="http://www.w3.org/1998/Math/MathML"><mtable class="multline"><mtr><mtd intent=":equation-label"><mtext>(2.38)</mtext></mtd><mtd><mi>x</mi></mtd></mtr><mtr><mtd intent=":equation-label"><mtext></mtext></mtd><mtd><mi>y</mi></mtd></mtr></mtable></math>`)
	if len(got) != 2 || got[0] != "(2.38)" || got[1] != "" {
		t.Errorf("labelTags = %q, want [\"(2.38)\" \"\"]", got)
	}
	if got := (&MathWriter{}).LabelTags(`<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>x</mi></math>`); len(got) != 0 {
		t.Errorf("labelTags without a table = %q, want none", got)
	}
}

func TestBareZeroThicknessFractionIsStack(t *testing.T) {
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mfrac linethickness="0pt"><mi>a</mi><mi>b</mi></mfrac></math>`,
		`mat(delim: #none, a; b)`)
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mo>[</mo><mfrac linethickness="0pt"><mi>a</mi><mi>b</mi></mfrac><mo>]</mo></math>`,
		`[ mat(delim: #none, a; b) ]`)
}

func TestCasesStackNeedsTwoRows(t *testing.T) {
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mo>{</mo><mpadded voffset="1pt"><mrow><mpadded lspace="0pt" voffset="1pt"><mi>a</mi></mpadded><mpadded lspace="9pt" voffset="1pt"><mi>b</mi></mpadded></mrow></mpadded></math>`,
		`{ a b`)
}

// Stacked alignments (papers3/0528 widetext aligned with \left\{ continuations,
// papers4/1035 equation+split): positioned mpadded chunks, rows by voffset, cells by
// the lspace columns.
func TestStackedAlignmentRowsAndCells(t *testing.T) {
	convertMathml(t, `<math display="block" xmlns="http://www.w3.org/1998/Math/MathML"><mrow><mpadded lspace="0pt" voffset="20pt"><mrow><mi>V</mi><mo>=</mo><mi>x</mi></mrow></mpadded><mpadded lspace="61pt" voffset="20pt"><mrow><mo>{</mo><mi>a</mi></mrow></mpadded><mpadded lspace="0pt" voffset="10pt"><mrow><mi>V</mi><mo>=</mo><mi>y</mi></mrow></mpadded><mpadded lspace="61pt" voffset="10pt"><mrow><mi>b</mi><mo>=</mo><mi>z</mi></mrow></mpadded><mpadded lspace="0pt" voffset="0pt"><mrow><mi>V</mi><mo>=</mo><mi>w</mi></mrow></mpadded><mpadded lspace="61pt" voffset="0pt"><mi>c</mi></mpadded></mrow></math>`,
		"V = x & { a \\\n  V = y & b = z \\\n  V = w & c")
	// A phantom at a cell's start keeps its width inside the cell (books/0006).
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mrow><mpadded lspace="0pt" voffset="10pt"><mspace width="5pt"/></mpadded><mpadded lspace="0pt" voffset="10pt"><mi>x</mi></mpadded><mpadded lspace="20pt" voffset="10pt"><mi>y</mi></mpadded><mpadded lspace="0pt" voffset="0pt"><mi>a</mi></mpadded><mpadded lspace="20pt" voffset="0pt"><mi>b</mi></mpadded></mrow></math>`,
		"thick x & y \\\n  a & b")
	// Two boxes of display style, one over the other, are two lines of the display (papers3/0757 eq. (27)).
	line := func(voffset, body string) string {
		return `<mpadded lspace="0pt" voffset="` + voffset + `"><mpadded width="300pt"><mrow><mstyle displaystyle="true" scriptlevel="0"><mrow>` + body + `</mrow></mstyle></mrow></mpadded></mpadded>`
	}
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mrow>`+line("20pt", `<mi>a</mi><mo>=</mo><mi>b</mi>`)+line("0pt", `<mi>c</mi><mo>=</mo><mi>d</mi>`)+`</mrow></math>`,
		"display(a = b) \\\n  display(c = d)")
	// Refusal: a two-row, one-column stack (a label under its base) stays flattened.
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mrow><mpadded lspace="0pt" voffset="10pt"><mi>a</mi></mpadded><mpadded lspace="0pt" voffset="0pt"><mi>b</mi></mpadded></mrow></math>`,
		`a b`)
}

// Repeated spacing is one exact space; trailing spacing at an equation's end drops
// (papers/0060 continuations, papers2/0438's trailing "thick thick quad").
func TestSpacingRunsCoalesceAndTrailOff(t *testing.T) {
	run := strings.Repeat(`<mspace width="2.491pt"/>`, 18)
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>x</mi>`+run+`<mi>y</mi></math>`,
		`x #h(44.838pt) y`)
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>x</mi><mspace width="20pt"/><mi>y</mi></math>`,
		`x #h(20pt) y`)
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>x</mi><mo>=</mo><mi>y</mi><mo>,</mo><mspace width="5pt"/><mspace width="5pt"/></math>`,
		`x = y ,`)
	// Refusal: a negative run is cursor glue, unchanged (prints nothing).
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>x</mi><mspace width="-2pt"/><mi>y</mi></math>`,
		`x y`)
	// A sub-sequence whose first piece is a wide exact space is formula, not a
	// trailing space token: it must survive as the outer sequence's last token
	// (papers/0060's align continuation cells, wrapped mrow in mstyle in mrow).
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mrow><mrow><mspace width="20pt"/><mn>2</mn><mi>x</mi></mrow></mrow></math>`,
		`#h(20pt) 2 x`)
}

// IOPart \cases (papers5/1280): an mspace stands between the brace and the stacked
// rows, and a text condition prints as text.
func TestCasesStackSkipsSpaceAfterBrace(t *testing.T) {
	convertMathml(t, `<math display="block" xmlns="http://www.w3.org/1998/Math/MathML"><mrow><mo>=</mo><mrow><mo>{</mo><mspace width="1.67pt"/><mpadded><mrow><mpadded lspace="0pt" voffset="6pt"><mrow><mi>x</mi><mo>=</mo><mn>0</mn></mrow></mpadded><mpadded lspace="50pt" voffset="6pt"><mtext>if x</mtext></mpadded><mpadded lspace="0pt" voffset="-6pt"><mrow><mi>y</mi><mo>=</mo><mn>1</mn></mrow></mpadded><mpadded lspace="50pt" voffset="-6pt"><mtext>else</mtext></mpadded></mrow></mpadded><mspace width="1.67pt"/></mrow></mrow></math>`,
		`= cases(x = 0 & "if x", y = 1 & "else")`)
}

// Accent glyphs the store audit found as real accents (papers5/1185 ring over a phantom,
// acute/grave/arrows over scripted bases) convert instead of printing as glyphs.
func TestRingAndArrowAccents(t *testing.T) {
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mrow><mover><mrow><mspace depth="0.000000pt" height="4.289457pt" width="5.693919pt"/><mspace width="0.553pt"/></mrow><mo>˚</mo></mover><mspace width="-0.553pt"/><mspace width="-5.694pt"/></mrow><msub><mi>𝑥</mi><mi>𝑙</mi></msub></math>`,
		`circle(x)_l`)
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mover><mi>𝑥</mi><mo>˚</mo></mover></math>`,
		`circle(x)`)
	convertMathml(t, "<math xmlns=\"http://www.w3.org/1998/Math/MathML\"><mover><mi>𝑥</mi><mo>`</mo></mover></math>",
		"grave(x)")
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mover><mi>𝑥</mi><mo>´</mo></mover></math>`,
		`acute(x)`)
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mover><mi>𝑥</mi><mo>←</mo></mover></math>`,
		`arrow.l(x)`)
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mover><mi>𝑥</mi><mo>↔</mo></mover></math>`,
		`arrow.l.r(x)`)
	// Refusal: tilde-like U+223C prints as an operator now (label uses such as papers2/0310's ~),
	// unchanged as a plain infix.
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>𝑚</mi><mo>∼</mo><mi>𝑛</mi></math>`,
		`m tilde.op n`)
}

// Bold script, bold fraktur and bold sans alphabets (papers5/1355: 𝓦 printed as plain
// script 𝒲): Typst has no such alphabet functions, so bold(...) nests the plain style.
func TestBoldAlphabetsNestBold(t *testing.T) {
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>𝓦</mi></math>`,
		`bold(cal(W))`)
	convertMathml(t, "<math xmlns=\"http://www.w3.org/1998/Math/MathML\"><mi>\U0001D572</mi></math>",
		`bold(frak(G))`)
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>𝗔</mi></math>`,
		`bold(sans(A))`)
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>𝘼</mi></math>`,
		`bold(italic(sans(A)))`)
	// A word in one bold alphabet keeps it, as one call.
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>𝓦𝓐</mi></math>`,
		`bold(cal("WA"))`)
	// Refusals: the plain script and fraktur alphabets stay single calls.
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>𝒲</mi></math>`,
		`cal(W)`)
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>𝔊</mi></math>`,
		`frak(G)`)
}

// A phantom accent over a primed, subscripted base keeps both (\dot{x}'_0, as scripts).
func TestPhantomAccentPrimeSubscriptOrder(t *testing.T) {
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mrow><mover><mrow><mspace depth="0.000000pt" height="4.289457pt" width="5.693919pt"/><mspace width="0.553pt"/></mrow><mo>˙</mo></mover><mspace width="-0.553pt"/><mspace width="-5.694pt"/></mrow><msubsup><mi>𝑥</mi><mn>0</mn><mo>′</mo></msubsup></math>`,
		`dot(x)'_0`)
}

// Nth roots and prescripts (mmultiscripts): elements the writer used to refuse whole.
// Typst's root(index, radicand) and attach tl:/bl: print exactly their characters.
func TestRootAndPrescripts(t *testing.T) {
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mroot><mi>𝑥</mi><mn>3</mn></mroot></math>`,
		`root(3, x)`)
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mmultiscripts><mi>𝑋</mi><mi>𝑎</mi><mi>𝑏</mi><mprescripts/><mi>𝑐</mi><mi>𝑑</mi></mmultiscripts></math>`,
		`attach(X, bl: c, tl: d, br: a, tr: b)`)
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mmultiscripts><mi>𝑋</mi><none/><mi>𝑏</mi><mprescripts/></mmultiscripts></math>`,
		`attach(X, tr: b)`)
}

// A fixed (non-stretchy) arrow over a base is \overset, not an accent: the arrow
// keeps its own width instead of being compressed onto the glyph
// (\overset{\leftrightarrow}{\partial}^\mu, papers6/0378). A stretchy arrow
// (\vec) stays the accent drawn to the base's width.
func TestOversetArrowKeepsItsWidth(t *testing.T) {
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mover><mo lspace="0" rspace="0">∂</mo><mo lspace="0" rspace="0" stretchy="false">↔</mo></mover></math>`,
		`attach(partial, t: <->, tr: "", b: "")`)
	// The script attaches to the whole over-arrow construct, as LaTeX prints it.
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mover><mo lspace="0" rspace="0">∂</mo><mo lspace="0" rspace="0" stretchy="false">↔</mo></mover><mi>𝜇</mi></msup></math>`,
		`attach(partial, t: <->, tr: "", b: "")^(mu)`)
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><msubsup><mover><mo lspace="0" rspace="0">∂</mo><mo lspace="0" rspace="0" stretchy="false">↔</mo></mover><mi>𝑖</mi><mi>𝜇</mi></msubsup></math>`,
		`attach(partial, t: <->, tr: "", b: "")_i^(mu)`)
	// Any fixed arrow of \overset keeps its width, and stands over a base with a script, not beside it.
	const over = `<mo lspace="0" rspace="0" stretchy="false">→</mo></mover></math>`
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mover><mi>𝑥</mi>`+over, `attach(x, t: ->, tr: "", b: "")`)
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mover><msup><mi>𝑥</mi><mo>′</mo></msup>`+over,
		`attach(limits(x'), t: ->, tr: "", b: "")`)
	// \vec of unicode-math states no spaces: the short arrow close to its base (books/0003, \vec{w'}).
	const vector = `<mo stretchy="false">→</mo></mover></math>`
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mover><mi>𝑥</mi>`+vector, `arrow(x)`)
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mover><msup><mi>𝑤</mi><mo>′</mo></msup>`+vector, `arrow(size: #0pt, w')`)
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mover><mi>𝑥</mi><mo stretchy="false">←</mo></mover></math>`,
		`attach(x, t: <-, tr: "", b: "")`)
	// Non-arrow fixed marks keep the limits path (\overset{!}{=}, \overset{\sim}{}).
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mover><mo>=</mo><mo stretchy="false">!</mo></mover></math>`,
		`limits(=)^(!)`)
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mover><mi>𝑥</mi><mo stretchy="false">∼</mo></mover></math>`,
		`limits(x)^(tilde.op)`)
	// A mover marked as an accent stays an accent even when non-stretchy.
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mover accent="true"><mi>𝑥</mi><mo stretchy="false">→</mo></mover></math>`,
		`arrow(x)`)
	// Refusals: stretchy arrows (\vec and \overrightarrow) stay accents.
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mover><mi>𝑥</mi><mo>→</mo></mover></math>`,
		`arrow(x)`)
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mover accent="true"><mi>𝑥</mi><mo stretchy="true">→</mo></mover></math>`,
		`arrow(x)`)
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mover><mi>𝑥</mi><mo>→</mo></mover><mi>𝜇</mi></msup></math>`,
		`arrow(x)^(mu)`)
}

// An inline display style (mathparpagebreakable) lays its rules out as rows that wrap at
// the recorded top-level wide spaces (books/0007 p. 422). A block display and an ordinary
// inline formula keep the plain exact space.
func TestInlineDisplayStyleWideSpaceBreaks(t *testing.T) {
	got := (&MathWriter{}).Convert(`<math xmlns="http://www.w3.org/1998/Math/MathML"><mstyle displaystyle="true"><mi>a</mi><mspace width="21.818pt"/><mi>b</mi></mstyle></math>`)
	for _, want := range []string{`let parts = ("display(a)", "display(b)",)`, `let gaps = (21.818pt,)`, `let gap-text = ("21.818pt",)`, `measure(eval(part, mode: "math").body).width`, `eval("mat(delim: #none, align: #center, row-gap: #0.6em, " + rows.join("; ") + ")", mode: "math").body`} {
		if !strings.Contains(got, want) {
			t.Errorf("wide display layout %q missing %q", got, want)
		}
	}
	if strings.Contains(got, "marker-width") || strings.Contains(got, "measure([$ $])") {
		t.Errorf("wide display layout knows about the math probe: %q", got)
	}
	convertMathml(t, `<math display="block" xmlns="http://www.w3.org/1998/Math/MathML"><mstyle displaystyle="true"><mi>a</mi><mspace width="21.818pt"/><mi>b</mi></mstyle></math>`,
		`a #h(21.818pt) b`)
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>a</mi><mspace width="21.818pt"/><mi>b</mi></math>`,
		`a #h(21.818pt) b`)
	// A trailing wide space is dropped, not turned into a break.
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mstyle displaystyle="true"><mi>a</mi><mspace width="21.818pt"/></mstyle></math>`,
		`display(a)`)
}

// A recorded space breaks its inline display only from 1em (a \quad, reviewer boundary):
// 0.9em stays an ordinary space, 1em and a recorded \quad (10pt in big points) break.
func TestInlineDisplayStyleBreakWidthBoundary(t *testing.T) {
	for _, test := range []struct {
		width  string
		breaks bool
	}{
		{"0.9em", false},
		{"1em", true},
		{"9.963pt", true},
	} {
		writer := &MathWriter{TextWidth: 1}
		got := writer.Convert(`<math xmlns="http://www.w3.org/1998/Math/MathML"><mstyle displaystyle="true"><mi>a</mi><mspace width="` + test.width + `"/><mi>b</mi></mstyle></math>`)
		breaks := strings.HasPrefix(got, "#{")
		if breaks != test.breaks {
			t.Errorf("space %s breaks = %v, want %v (got %q)", test.width, breaks, test.breaks, got)
		}
		if !test.breaks && !strings.Contains(got, "display(a") {
			t.Errorf("space %s should keep the old display output, got %q", test.width, got)
		}
	}
}

// A display whose recorded width fits the text width prints exactly as before.
func TestInlineDisplayStyleFitsUnchanged(t *testing.T) {
	mathml := `<math xmlns="http://www.w3.org/1998/Math/MathML"><mstyle displaystyle="true"><mpadded width="40pt"><mi>a</mi></mpadded><mspace width="21.818pt"/><mpadded width="30pt"><mi>b</mi></mpadded></mstyle></math>`
	got := (&MathWriter{TextWidth: 100}).Convert(mathml)
	if want := `display(a #h(21.818pt) b)`; got != want {
		t.Errorf("fitting display = %q, want byte-identical %q", got, want)
	}
	narrow := (&MathWriter{TextWidth: 80}).Convert(mathml)
	if !strings.HasPrefix(narrow, "#{") {
		t.Errorf("display wider than its text width did not lay out its rows: %q", narrow)
	}
}

// cases followed by punctuation is still cases(): the closing token may be a comma,
// period or semicolon, not only a missing close. A real closing brace stays a fenced
// matrix, and a missing close still emits cases.
func TestCasesFollowedByPunctuation(t *testing.T) {
	table := `<mo>{</mo><mtable><mtr><mtd><mi>𝑥</mi></mtd><mtd><mi>𝑦</mi></mtd></mtr></mtable>`
	for _, entry := range [][2]string{{",", ","}, {".", "."}, {";", `\;`}} {
		convertMathml(t, mathOpen+table+`<mo>`+entry[0]+`</mo></math>`,
			`display(cases(x & quad y)) `+entry[1])
	}
	convertMathml(t, mathOpen+table+`<mo>}</mo></math>`, `display(mat(delim: "{", x, y))`)
	convertMathml(t, mathOpen+table+`</math>`, `display(cases(x & quad y))`)
}

// ~ in math is escaped so Typst prints the tilde, not its non-breaking space or a
// same-looking operator.
func TestTildeInMathIsEscaped(t *testing.T) {
	convertAndCompile(t, [][3]string{
		{mathOpen + `<mo>~</mo></math>`, `\~`, "~"},
		{mathOpen + `<mi>~</mi></math>`, `\~`, "~"},
	})
	convertMathml(t, mathOpen+`<mi>𝑎</mi><mo>~</mo><mi>𝑏</mi></math>`, `a \~ b`)
}

// Multi-letter alphabetic mo tokens are quoted (diag would be an unknown variable, in
// the set membership symbol); operator names stay operators and single letters stay bare.
func TestMultiLetterOperatorMoIsQuoted(t *testing.T) {
	convertMathml(t, mathOpen+`<mo>diag</mo></math>`, `"diag"`)
	convertMathml(t, mathOpen+`<mo>Var</mo></math>`, `"Var"`)
	convertMathml(t, mathOpen+`<mo>and</mo></math>`, `"and"`)
	convertMathml(t, mathOpen+`<mo>in</mo></math>`, `"in"`)
	convertMathml(t, mathOpen+`<mo>sin</mo></math>`, `sin`)
	convertMathml(t, mathOpen+`<mo>x</mo></math>`, `x`)
	convertAndCompile(t, [][3]string{
		{mathOpen + `<mo>diag</mo></math>`, `"diag"`, "diag"},
		{mathOpen + `<mo>in</mo></math>`, `"in"`, "in"},
		{mathOpen + `<mo>and</mo></math>`, `"and"`, "and"},
	})
}

// mmultiscripts: children before mprescripts are postscripts (right of the base), after
// it prescripts (left). Compile the Typst and check the glyph boxes.
func TestMultiScriptsPrescriptsLeftPostscriptsRight(t *testing.T) {
	text := (&MathWriter{}).Convert(mathOpen + `<mmultiscripts><mi>𝑋</mi><mi>𝑎</mi><mi>𝑏</mi><mprescripts/><mi>𝑐</mi><mi>𝑑</mi></mmultiscripts></math>`)
	if want := `attach(X, bl: c, tl: d, br: a, tr: b)`; text != want {
		t.Fatalf("convert = %q, want %q", text, want)
	}
	typst, errTypst := exec.LookPath("typst")
	pdftotext, errText := exec.LookPath("pdftotext")
	if errTypst != nil || errText != nil {
		t.Skip("typst or pdftotext is not installed")
	}
	dir := t.TempDir()
	source := filepath.Join(dir, "main.typ")
	page := "#set page(width: auto, height: auto, margin: 20pt)\n$" + text + "$\n"
	if err := os.WriteFile(source, []byte(page), 0o600); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command(typst, "compile", "--ignore-system-fonts", source).CombinedOutput(); err != nil {
		t.Fatalf("typst compile %q: %v\n%s", text, err, output)
	}
	output, err := exec.Command(pdftotext, "-bbox", filepath.Join(dir, "main.pdf"), "-").Output()
	if err != nil {
		t.Fatal(err)
	}
	word := regexp.MustCompile(`<word xMin="([0-9.]+)"[^>]*xMax="([0-9.]+)"[^>]*>([^<]+)</word>`)
	type box struct{ left, right float64 }
	boxes := map[string]box{}
	for _, match := range word.FindAllStringSubmatch(string(output), -1) {
		glyph := []rune(match[3])[0]
		left, _ := strconv.ParseFloat(match[1], 64)
		right, _ := strconv.ParseFloat(match[2], 64)
		boxes[string(glyph)] = box{left, right}
	}
	base, ok := boxes["𝑋"]
	if !ok {
		t.Fatalf("base X missing from %q", output)
	}
	center := (base.left + base.right) / 2
	for _, glyph := range []string{"𝑐", "𝑑"} {
		script, ok := boxes[glyph]
		if !ok {
			t.Fatalf("prescript %s missing from %q", glyph, output)
		}
		if (script.left+script.right)/2 >= center {
			t.Errorf("prescript %s is not left of X: %v vs %v", glyph, script, base)
		}
	}
	for _, glyph := range []string{"𝑎", "𝑏"} {
		script, ok := boxes[glyph]
		if !ok {
			t.Fatalf("postscript %s missing from %q", glyph, output)
		}
		if (script.left+script.right)/2 <= center {
			t.Errorf("postscript %s is not right of X: %v vs %v", glyph, script, base)
		}
	}
}

// Styled alphabets decode through mathtokens.DecodeAlphabet: every Greek and digit
// block, the script letterlike letters, and the bold/sans italic distinctions. The
// named special letters keep their identity.
func TestStyledAlphabetsDecodeThroughMathtokens(t *testing.T) {
	conversions := map[string]string{
		`<mi>𝚪</mi>`: `bold(Gamma)`,
		`<mi>𝜞</mi>`: `bold(italic(Gamma))`,
		`<mi>𝟙</mi>`: `bb(1)`,
		`<mi>𝟣</mi>`: `sans(1)`,
		`<mi>𝟷</mi>`: `mono(1)`,
		`<mi>𝟊</mi>`: `bold(Ϝ)`,
		`<mi>𝘈</mi>`: `italic(sans(A))`,
		`<mi>𝘼</mi>`: `bold(italic(sans(A)))`,
		`<mi>ℯ</mi>`: `cal(e)`,
		`<mi>ℊ</mi>`: `cal(g)`,
		`<mi>ℴ</mi>`: `cal(o)`,
		`<mi>ℓ</mi>`: `ell`,
		`<mi>𝚤</mi>`: `dotless.i`,
	}
	for element, want := range conversions {
		convertMathml(t, mathOpen+element+`</math>`, want)
	}
	convertAndCompile(t, [][3]string{
		{mathOpen + `<mi>𝚪</mi></math>`, `bold(Gamma)`, "𝚪"},
		{mathOpen + `<mi>𝜞</mi></math>`, `bold(italic(Gamma))`, "𝜞"},
		{mathOpen + `<mi>𝟙</mi></math>`, `bb(1)`, "𝟙"},
		{mathOpen + `<mi>𝟣</mi></math>`, `sans(1)`, "𝟣"},
		{mathOpen + `<mi>𝟷</mi></math>`, `mono(1)`, "𝟷"},
		{mathOpen + `<mi>𝘈</mi></math>`, `italic(sans(A))`, "𝘈"},
		{mathOpen + `<mi>𝘼</mi></math>`, `bold(italic(sans(A)))`, "𝘼"},
		{mathOpen + `<mi>𝟊</mi></math>`, `bold(Ϝ)`, "𝟊"},
	})
	// Script letterlike letters print the same character (Typst adds a variation
	// selector, which the math check ignores).
	printed := compiledMath(t, `cal(e)`, `cal(g)`, `cal(o)`)
	for index, want := range []string{"ℯ", "ℊ", "ℴ"} {
		if got := strings.ReplaceAll(printed[index], "\ufe00", ""); got != want {
			t.Errorf("script letterlike printed %q, want %q", got, want)
		}
	}
}

// An array with column distances of its own stands in a row between the spaces at its sides, and is still the table of its brace.
func TestABraceBeforeATableBetweenSpaces(t *testing.T) {
	table := `<mtable columnalign="left left"><mtr><mtd><mi>a</mi></mtd><mtd><mi>b</mi></mtd></mtr><mtr><mtd><mi>c</mi></mtd><mtd><mi>d</mi></mtd></mtr></mtable>`
	brace := `<math xmlns="http://www.w3.org/1998/Math/MathML"><mrow><mo stretchy="true">{</mo>`
	convertMathml(t, brace+table+`</mrow></math>`, "display(cases(a & quad b, c & quad d))")
	convertMathml(t, brace+`<mrow>`+table+`<mspace width="0.5000em"/></mrow></mrow></math>`, "display(cases(a & quad b, c & quad d))")
	// A letter beside the table stays.
	convertMathml(t, brace+`<mrow>`+table+`<mi>x</mi></mrow></mrow></math>`, "{ display(mat(delim: #none, & a, & b; & c, & d)) x")
}

package typstsource

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// The six Typst math writer defects of the 2026-12-11 audit, from the real MathML in the
// stored document models (plans/status/typst-audit-2026-12-11). Each fix keeps its refusal
// case: markup the fix does not recognise converts exactly as before.

func convertMathml(t *testing.T, mathml, want string) {
	t.Helper()
	if got := (&mathWriter{}).convert(mathml); got != want {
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
		`mat(delim: #none, x; y)`)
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
		`"not enough food" & equiv & x`)
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mtable class="aligned"><mtr><mtd><mi>𝑥</mi></mtd><mtd><mo>=</mo></mtd><mtd><mi>𝑦</mi></mtd></mtr><mtr><mtd><mi>𝑎</mi></mtd><mtd><mo>=</mo></mtd><mtd><mi>𝑏</mi></mtd></mtr></mtable></math>`,
		"x & = & y \\\n  a & = & b")
	// An aligned nested in an align has no class, only alternating column alignment.
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mtable columnalign="right left right"><mtr><mtd><mi>𝑥</mi></mtd><mtd><mo>=</mo></mtd><mtd><mi>𝑦</mi></mtd></mtr><mtr><mtd><mi>𝑎</mi></mtd><mtd><mo>=</mo></mtd><mtd><mi>𝑏</mi></mtd></mtr></mtable></math>`,
		"x & = & y \\\n  a & = & b")
	// Refusals: an unclassed table, and a uniformly centred matrix, stay matrices.
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mtable><mtr><mtd><mi>𝑥</mi></mtd><mtd><mi>𝑦</mi></mtd></mtr><mtr><mtd><mi>𝑎</mi></mtd><mtd><mi>𝑏</mi></mtd></mtr></mtable></math>`,
		`mat(delim: #none, x, y; a, b)`)
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mtable columnalign="center center"><mtr><mtd><mi>𝑥</mi></mtd><mtd><mi>𝑦</mi></mtd></mtr></mtable></math>`,
		`mat(delim: #none, x, y)`)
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
		`[ mat(delim: #none, a; b) \; mat(delim: #none, c; d) ]`)
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mo>[</mo><mtable><mtr><mtd><mi>a</mi></mtd></mtr><mtr><mtd><mi>b</mi></mtd></mtr></mtable><mo>]</mo></math>`,
		`mat(delim: "[", a; b)`)
}

// The rows' equation labels (papers3/0846's multline tags): rows drops the cells,
// labelTags reads them back, an empty cell leaves its row unlabelled.
func TestLabelTagsFromEquationLabelCells(t *testing.T) {
	got := (&mathWriter{}).labelTags(`<math display="block" xmlns="http://www.w3.org/1998/Math/MathML"><mtable class="multline"><mtr><mtd intent=":equation-label"><mtext>(2.38)</mtext></mtd><mtd><mi>x</mi></mtd></mtr><mtr><mtd intent=":equation-label"><mtext></mtext></mtd><mtd><mi>y</mi></mtd></mtr></mtable></math>`)
	if len(got) != 2 || got[0] != "(2.38)" || got[1] != "" {
		t.Errorf("labelTags = %q, want [\"(2.38)\" \"\"]", got)
	}
	if got := (&mathWriter{}).labelTags(`<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>x</mi></math>`); len(got) != 0 {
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

// Consecutive per-row align displays (papers/0060, papers2/0252) and one display
// whose rows are each numbered print as one display, its tags as final cells.
func TestMergedAlignmentDisplay(t *testing.T) {
	entity := int64(7)
	env := "align"
	row := func(id, tag string) *paperdoc.Node {
		return &paperdoc.Node{ID: id, Type: "math_row", Tag: &tag, HasTag: true}
	}
	math := func(id, tag, left, right string) *paperdoc.Node {
		mathml := `<math display="block" xmlns="http://www.w3.org/1998/Math/MathML"><mtable class="align"><mtr><mtd intent=":equation-label"><mtext>` + tag + `</mtext></mtd><mtd><mi>` + left + `</mi></mtd><mtd><mrow><mo>=</mo><mi>` + right + `</mi></mrow></mtd></mtr></mtable></math>`
		return &paperdoc.Node{ID: id, Type: "math", MathML: &mathml}
	}
	display := func(id, mathID string) *paperdoc.Node {
		return &paperdoc.Node{ID: id, Type: "display_math", Semantics: &paperdoc.Semantics{Entity: &entity, Environment: &env},
			Content: []*paperdoc.Span{{Type: "math", Node: &mathID}}}
	}
	d1, d2 := display("d1", "m1"), display("d2", "m2")
	nodes := map[string]*paperdoc.Node{
		"m1": math("m1", "(1)", "x", "y"), "r1": row("r1", "(1)"),
		"m2": math("m2", "(2)", "a", "b"), "r2": row("r2", "(2)"),
		"d1": d1, "d2": d2, "root": {ID: "root", Type: "section", Children: []string{"d1", "d2"}},
	}
	nodes["m1"].Children = []string{"r1"}
	nodes["m2"].Children = []string{"r2"}
	e := &exporter{nodes: nodes, math: &mathWriter{}, parents: map[string]string{"d1": "root", "d2": "root"},
		labels:         map[string]string{"eq:x": "eq-x", "eq:a": "eq-a"},
		labelsByTarget: map[string][]string{"r1": {"eq:x"}, "r2": {"eq:a"}},
		tags:           map[string][]string{}, tagLabels: map[string][]string{}, consumed: map[string]bool{},
		placed: map[string]string{}, claimedLabels: map[string]bool{}, labelNumbers: map[string]string{}}
	got := e.display(d1)
	want := "#block(breakable: false, width: 100%)[#ltd-aligned-tags((\"(1)\", \"(2)\",), math.equation(block: true, numbering: none, $ x & = y \\\n  a & = b $), pad => [$ x & = y & #h(pad) \"(1)\" \\\n  a & = b & #h(pad) \"(2)\" $ <ltd-aligned>])]\n#metadata(none) <eq-x> #metadata(none) <eq-a>"
	if got != want {
		t.Errorf("display = %q, want %q", got, want)
	}
	if !e.consumed["d2"] {
		t.Errorf("the follower display was not consumed")
	}
	if e.labelNumbers["eq:x"] != "1" || e.labelNumbers["eq:a"] != "2" {
		t.Errorf("labelNumbers = %v, want eq:x=1 eq:a=2", e.labelNumbers)
	}
	// One display whose two rows are each numbered merges the same way.
	two := `<math display="block" xmlns="http://www.w3.org/1998/Math/MathML"><mtable class="align"><mtr><mtd intent=":equation-label"><mtext>(1)</mtext></mtd><mtd><mi>x</mi></mtd></mtr><mtr><mtd intent=":equation-label"><mtext>(2)</mtext></mtd><mtd><mo>[</mo><mi>a</mi></mtd></mtr></mtable></math>`
	solo := &paperdoc.Node{ID: "dm", Type: "math", MathML: &two, Children: []string{"s1", "s2"}}
	sd := &paperdoc.Node{ID: "sd", Type: "display_math", Content: []*paperdoc.Span{{Type: "math", Node: func() *string { id := "dm"; return &id }()}}}
	e.nodes["dm"], e.nodes["s1"], e.nodes["s2"], e.nodes["sd"] = solo, row("s1", "(1)"), row("s2", "(second note) (2)"), sd
	e.parents["sd"] = "root"
	// A tag carrying words (papers6/0519's annotation tags) prints quoted: bare
	// in math it would be unknown variables and the document would not compile.
	// A bare [ would open a Typst content block and swallow the row break:
	// merged cells quote it (papers/0060).
	if got := e.display(sd); got != "#block(breakable: false, width: 100%)[#ltd-aligned-tags((\"(1)\", \"(second note) (2)\",), math.equation(block: true, numbering: none, $ x \\\n  \"[\" a $), pad => [$ x & #h(pad) \"(1)\" \\\n  \"[\" a & #h(pad) \"(second note) (2)\" $ <ltd-aligned>])]" {
		t.Errorf("single multi-row display = %q", got)
	}
	// A balanced pair in one cell stays bare: quoting it prints the enclosing
	// group with fence parens (papers6/0519's ||_(e [ x ])) and exposes the
	// pair's commas as function-argument separators (papers6/0496). Escaped
	// brackets stay as they are.
	if got, want := quoteBrackets(`||_(e [ x \/ u ])^cal(I) \[`), `||_(e [ x \/ u ])^cal(I) \[`; got != want {
		t.Errorf("quoteBrackets = %q, want %q", got, want)
	}
	// The 0496 shape: a comma inside a balanced pair in frac's second
	// argument is inside the pair, not a separator, and stays bare.
	if got, want := quoteBrackets(`frac(a, N - bb(E) thin [ U^(( k )) | cal(C) , hat(beta)^(( k )) ] + 1)`), `frac(a, N - bb(E) thin [ U^(( k )) | cal(C) , hat(beta)^(( k )) ] + 1)`; got != want {
		t.Errorf("quoteBrackets balanced comma = %q, want %q", got, want)
	}
	// An unbalanced [ is quoted, and a comma at its own level inside a call
	// is escaped so it cannot split the call's arguments; the ] closing it
	// in a later cell is quoted with it (the quoter carries the display).
	quoter := newBracketQuoter()
	if got, want := quoter.quote(`frac(a, [ x , y`), `frac(a, "[" x \, y`; got != want {
		t.Errorf("quoteBrackets unbalanced = %q, want %q", got, want)
	}
	if got, want := quoter.quote(`z , w ] + b)`), `z \, w "]" + b)`; got != want {
		t.Errorf("quoteBrackets closer cell = %q, want %q", got, want)
	}
	// A comma inside a nested group under a quoted [ is no separator and
	// stays bare; a comma at the quoted level after it is escaped.
	if got, want := quoteBrackets(`frac(a, [ x_( u , v ) , y`), `frac(a, "[" x_( u , v ) \, y`; got != want {
		t.Errorf("quoteBrackets nested = %q, want %q", got, want)
	}
	// A fence ] closing a ( stays bare: quoting it uncloses the delimiter
	// (papers/0060's integral_((0,t])), and a [ glued to the ( before it is a
	// fence (integral_([u,oo))), not a content block: quoting it loses the
	// enclosing frac's denominator argument.
	if got, want := quoteBrackets(`integral_(( 0 , t ])`), `integral_(( 0 , t ])`; got != want {
		t.Errorf("quoteBrackets fence = %q, want %q", got, want)
	}
	if got, want := quoteBrackets(`frac(integral_([ u , oo )) b, c)`), `frac(integral_([ u , oo )) b, c)`; got != want {
		t.Errorf("quoteBrackets glued = %q, want %q", got, want)
	}
	// A half-open interval [0,u) inside a call (papers/0101): the [ is a glyph
	// of the interval, the ) that closes it leaves the bracket's level, and
	// the call's own separator after it stays bare — escaping it made frac
	// read the rest as its first argument and fail for a denominator.
	if got, want := quoteBrackets(`frac(2 thin sup_(w in [ 0 , u_(max) )) thin { x } , u)`), `frac(2 thin sup_(w in [ 0 , u_(max) )) thin { x } , u)`; got != want {
		t.Errorf("quoteBrackets half-open = %q, want %q", got, want)
	}
	if got, want := quoteBrackets(`sup_([ 0 , u ) , b)`), `sup_([ 0 , u ) , b)`; got != want {
		t.Errorf("quoteBrackets half-open separator = %q, want %q", got, want)
	}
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
		`bold(sans(A))`)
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
		`attach(X, bl: a, tl: b, b: c, t: d)`)
	convertMathml(t, `<math xmlns="http://www.w3.org/1998/Math/MathML"><mmultiscripts><mi>𝑋</mi><none/><mi>𝑏</mi><mprescripts/></mmultiscripts></math>`,
		`attach(X, tl: b)`)
}

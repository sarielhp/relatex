package typstmath

import (
	"strings"
	"testing"
)

const (
	sumBeside  = `<munder><mo movablelimits="true">∑</mo><mi>i</mi></munder>`
	sumStacked = `<munder><mo movablelimits="false">∑</mo><mi>i</mi></munder>`
	bigSum     = `<mstyle displaystyle="true" scriptlevel="0">` + sumBeside + `</mstyle>`
)

func display(content string) string {
	return `<math display="block" xmlns="http://www.w3.org/1998/Math/MathML">` + content + `</math>`
}

func inText(content string) string {
	return `<math xmlns="http://www.w3.org/1998/Math/MathML">` + content + `</math>`
}

// The limits of an operator stand where LaTeX sets them: \sum\limits over and under in running text too
// (papers4/0865), the others beside the operator there, a named operator's as well (papers2/0512).
func TestLimitsStandWhereLaTeXSetsThem(t *testing.T) {
	convertMathml(t, inText(sumStacked), "limits(sum)_i")
	convertMathml(t, inText(sumBeside), "sum_i")
	convertMathml(t, display(sumBeside), "sum_i")
	convertMathml(t, inText(`<munder><mrow><mi mathvariant="normal">arg</mi><mspace width="0.167em"/><mi mathvariant="normal">max</mi></mrow><mi>k</mi></munder>`),
		"scripts(arg thin max)_k")
	convertMathml(t, `<math display="block"><mtable><mtr><mtd><mstyle displaystyle="true" scriptlevel="0"><munder><mi movablelimits="false">lim</mi><mi>t</mi></munder></mstyle></mtd></mtr><mtr><mtd><mi>a</mi></mtd></mtr></mtable></math>`,
		"mat(delim: #none, display(lim_t); a)") // papers2/0338
	convertMathml(t, inText(`<munder><mrow><mi>lim</mi></mrow><mo stretchy="true">←</mo></munder>`), "limits(lim)_(<-)") // papers/0051
}

// Typst sets the parts of a fraction and the cells of cases a size smaller; a part the model holds in display size is
// written in it (papers6/1525, papers2/0256).
func TestPartsKeepTheirSize(t *testing.T) {
	convertMathml(t, display("<mfrac>"+bigSum+sumBeside+"</mfrac>"), "frac(display(sum_i), sum_i)")
	convertMathml(t, display("<mfrac><mstyle displaystyle=\"true\" scriptlevel=\"0\"><mi>a</mi></mstyle><mi>b</mi></mfrac>"), "frac(a, b)")
	cell := func(content string) string { return "<mtd>" + content + "</mtd>" }
	table := `<mo fence="true">{</mo><mtable><mtr>` + cell(bigSum) + cell("<mi>a</mi>") + `</mtr><mtr>` + cell(sumBeside) + cell("<mi>b</mi>") + `</mtr></mtable>`
	convertMathml(t, display("<mrow>"+table+"</mrow>"), "cases(display(sum_i) & quad a, sum_i & quad b)")
}

// A table of one cell is its cell: Typst sets a matrix in the size of running text (papers6/0284).
func TestOneCellTableIsItsCell(t *testing.T) {
	table := `<mtable displaystyle="true"><mtr><mtd>` + bigSum + `</mtd></mtr></mtable>`
	if got := (&MathWriter{}).Convert(display(table)); strings.Contains(got, "mat(") {
		t.Errorf("one cell = %q, want no matrix", got)
	}
}

// A size without content is that of what follows it: the denominator of a \nicefrac (papers2/0252).
func TestSizeSwitchHoldsForWhatFollows(t *testing.T) {
	small := `<mstyle displaystyle="false" scriptlevel="1">`
	convertMathml(t, inText(`<mrow>`+small+`<mi>R</mi></mstyle></mrow><mo>/</mo><mrow>`+small+`</mstyle><mn>3</mn></mrow><mo>+</mo><mi>x</mi>`),
		`script(R) \/ script(3) + x`)
}

// A display set in a line of text keeps its size (papers5/1263).
func TestDisplayInALineKeepsItsSize(t *testing.T) {
	if got := (&MathWriter{}).ConvertInLine(display(sumBeside)); got != "display(sum_i)" {
		t.Errorf("in line = %q", got)
	}
	if got := (&MathWriter{}).ConvertInLine(inText(sumBeside)); got != "sum_i" {
		t.Errorf("text in line = %q", got)
	}
}

// The labels of a \bordermatrix stand outside its parentheses (papers/0097).
func TestBorderedMatrix(t *testing.T) {
	stack := placed("0", "20", "<mspace width=\"24pt\"/>") + placed("20", "20", "<mn>1</mn>") + placed("40", "20", "<mn>2</mn>") +
		placed("1", "5", "<mn>3</mn>") + placed("20", "5", "<mi>a</mi>") + placed("40", "5", "<mi>b</mi>") +
		placed("1", "-10", "<mn>4</mn>") + placed("20", "-10", "<mi>c</mi>") + placed("40", "-10", "<mi>d</mi>")
	mathml := display(`<mrow><mo fence="true">(</mo><mspace width="-16.8pt"/><mpadded depth="10pt" height="30pt" width="50pt"><mrow>` +
		stack + `</mrow></mpadded><mo fence="true">)</mo></mrow>`)
	got := (&MathWriter{}).Convert(mathml)
	for _, want := range []string{
		`grid.cell(x: 1, y: 1, rowspan: 2, $stretch(\(, size: #2.8em)$)`, `grid.cell(x: 4, y: 1, rowspan: 2, $stretch(\), size: #2.8em)$)`,
		`grid.cell(x: 2, y: 0)[$1$]`, `grid.cell(x: 0, y: 1)[$3$]`, `grid.cell(x: 2, y: 1)[$a$]`, `grid.cell(x: 3, y: 2)[$d$]`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("bordered matrix lacks %q: %q", want, got)
		}
	}
}

// Boxes of one line of a stack are one row, the box of a fraction or a bracket before one being placed by its first
// character (papers2/0511); a left side on the first of two lines makes a column (papers3/0643).
func TestRowsFollowTheBaseline(t *testing.T) {
	fraction := func(top string) string {
		return `<mrow><mo fence="true">(</mo><mfrac><mi>` + top + `</mi><mi>n</mi></mfrac><mo fence="true">)</mo></mrow>`
	}
	stack := func(chunks string) string {
		return `<mpadded depth="30pt" height="40pt" width="120pt"><mrow>` + chunks + `</mrow></mpadded>`
	}
	convertMathml(t, display(`<mrow><mo fence="true">{</mo>`+stack(placed("0", "36.5", fraction("a"))+placed("60", "23.2", "<mi>b</mi>")+
		placed("0", "-2.8", fraction("c"))+placed("60", "-19.6", "<mi>d</mi>"))+`</mrow>`),
		"cases(( frac(a, n) ) & quad b, ( frac(c, n) ) & quad d)")
	convertMathml(t, display(stack(placed("5", "9.5", "<mrow><mi>a</mi><mo>=</mo></mrow>")+placed("49", "9.5", "<mi>b</mi>")+placed("49", "-13.8", "<mi>c</mi>"))),
		"a = & b \\\n   & c")
}

// A matrix in running text has its cells in the size of the text, as TeX sets them (papers4/0942); in a display Typst does so by
// itself, and one in a script or of small cells, a smallmatrix, stays as it is.
func TestCellsOfAMatrixInALineAreAsLargeAsTheText(t *testing.T) {
	table := `<mo>(</mo><mtable><mtr><mtd><mi>a</mi></mtd></mtr><mtr><mtd>` + `<mfrac><mi>b</mi><mn>3</mn></mfrac>` + `</mtd></mtr></mtable><mo>)</mo>`
	convertMathml(t, inText(table), `display(mat(delim: "(", a; frac(b, 3)))`)
	convertMathml(t, display(table), `mat(delim: "(", a; frac(b, 3))`)
	convertMathml(t, inText(`<mstyle displaystyle="false" scriptlevel="1">`+table+`</mstyle>`), `script(mat(delim: "(", a; frac(b, 3)))`)
	small := `<mtd><mstyle displaystyle="false" scriptlevel="1"><mi>a</mi></mstyle></mtd>`
	convertMathml(t, inText(`<mtable><mtr>`+small+small+`</mtr><mtr><mtd/>`+small+`</mtr></mtable>`), `mat(delim: #none, a, a; "", a)`)
	convertMathml(t, display(`<mfrac><mrow>`+table+`</mrow><mn>2</mn></mfrac>`), `frac(display(mat(delim: "(", a; frac(b, 3))), 2)`)
}

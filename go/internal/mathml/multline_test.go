package mathml

import (
	"strings"
	"testing"
)

const (
	multlineHead = `<math display="block" xmlns="http://www.w3.org/1998/Math/MathML"><mtable class="multline">`
	firstLine    = `<mtr><mtd intent=":equation-label"><mtext></mtext></mtd><mtd columnalign="left"><mrow><mi>a</mi></mrow></mtd></mtr>`
	matrixLine   = `<mtr><mtd intent=":equation-label"><mtext>(20)</mtext></mtd><mtd columnalign="left"><mrow><mo>+</mo>` +
		`<mtable><mtr><mtd><mi>b</mi></mtd></mtr><mtr><mtd><mi>c</mi></mtd></mtr></mtable></mrow></mtd></mtr>`
)

func multline(rows ...string) string {
	var table strings.Builder
	table.WriteString(multlineHead)
	for _, row := range rows {
		table.WriteString(row)
	}
	return table.String() + `</mtable></math>`
}

// A multline whose two lines the collector recorded as two formulas (papers6/1110: the first line
// ended a column) joins into the table the collector writes for a whole multline: the first line
// flush left, the last flush right with the number it printed, a matrix in a line kept whole.
func TestJoinMultlineIsTheWholeMultline(t *testing.T) {
	joined, ok := JoinMultline([]string{multline(firstLine), multline(matrixLine)})
	whole := multlineHead + firstLine + `<mtr><mtd intent=":equation-label"><mtext>(20)</mtext></mtd><mtd columnalign="right"><mrow><mo>+</mo>` +
		`<mtable><mtr><mtd><mi>b</mi></mtd></mtr><mtr><mtd><mi>c</mi></mtd></mtr></mtable></mrow></mtd></mtr></mtable></math>`
	if !ok || joined != whole {
		t.Fatalf("joined %v %s\nwant %s", ok, joined, whole)
	}
	// A part holding two lines and a third line: left, centre, right.
	three, ok := JoinMultline([]string{multline(firstLine, firstLine), multline(firstLine)})
	if !ok || three != multlineHead+firstLine+
		`<mtr><mtd intent=":equation-label"><mtext></mtext></mtd><mtd columnalign="center"><mrow><mi>a</mi></mrow></mtd></mtr>`+
		`<mtr><mtd intent=":equation-label"><mtext></mtext></mtd><mtd columnalign="right"><mrow><mi>a</mi></mrow></mtd></mtr></mtable></math>` {
		t.Fatalf("three lines %v %s", ok, three)
	}
}

// An IEEEeqnarray's cells (each its own inline formula, papers6/0519) join into one eqnarray
// row: an empty label cell and each cell's math in its own cell.
func TestJoinEqnarrayCellsIsOneRow(t *testing.T) {
	cell := func(text string) string {
		return `<math xmlns="http://www.w3.org/1998/Math/MathML"><mstyle displaystyle="true"><mi>` + text + `</mi></mstyle></math>`
	}
	want := `<math xmlns="http://www.w3.org/1998/Math/MathML" display="block"><mtable class="eqnarray"><mtr>` +
		`<mtd intent=":equation-label"><mtext></mtext></mtd>` +
		`<mtd><mrow><mstyle displaystyle="true"><mi>a</mi></mstyle></mrow></mtd>` +
		`<mtd><mrow><mstyle displaystyle="true"><mi>=</mi></mstyle></mrow></mtd>` +
		`<mtd><mrow><mstyle displaystyle="true"><mi>b</mi></mstyle></mrow></mtd></mtr></mtable></math>`
	joined, ok := JoinEqnarrayCells([]string{cell("a"), cell("="), cell("b")})
	if !ok || joined != want {
		t.Fatalf("joined %v %s\nwant %s", ok, joined, want)
	}
	for _, parts := range [][]string{
		{},
		{`<math></math>`},
		{multline(firstLine)},
		{cell("a"), "bare"},
	} {
		if joined, ok := JoinEqnarrayCells(parts); ok {
			t.Errorf("%v joined into %s", parts, joined)
		}
	}
}

// Only multline tables join: an align row, a bare formula or a table with text between rows does not.
func TestJoinMultlineRefusesOtherFormulas(t *testing.T) {
	align := `<math display="block"><mtable class="align">` + firstLine + `</mtable></math>`
	for _, parts := range [][]string{
		{multline(firstLine), align},
		{multline(firstLine), `<math><mi>x</mi></math>`},
		{multline(firstLine), multlineHead + `<mi>x</mi>` + firstLine + `</mtable></math>`},
		{multline(firstLine), multline(`<mtr><mtd intent=":equation-label"><mtext></mtext></mtd></mtr>`)},
		{},
	} {
		if joined, ok := JoinMultline(parts); ok {
			t.Errorf("%v joined into %s", parts, joined)
		}
	}
}

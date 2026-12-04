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

// A lone hyphen in an earlier multline row's label is a discretionary break the collector read as
// the line's tag (papers6/0689: \mbox{\small b-b} in a superscript): it is blanked, while the last
// row keeps the number it printed.
func TestClearStrayMultlineLabels(t *testing.T) {
	hyphen := `<mtr><mtd intent=":equation-label"><mtext>-</mtext></mtd><mtd columnalign="left"><mrow><mi>a</mi></mrow></mtd></mtr>`
	number := `<mtr><mtd intent=":equation-label"><mtext>(8)</mtext></mtd><mtd columnalign="right"><mrow><mi>b</mi></mrow></mtd></mtr>`
	if got, want := ClearStrayMultlineLabels(multline(hyphen, number)), multline(firstLine, number); got != want {
		t.Fatalf("cleared %s\nwant %s", got, want)
	}
}

// The last row's label is never blanked, so a printed tag stays; a label that is not one hyphen, and
// anything but a multline table, is left alone.
func TestClearStrayMultlineLabelsKeepsTheRest(t *testing.T) {
	hyphen := `<mtr><mtd intent=":equation-label"><mtext>-</mtext></mtd><mtd columnalign="right"><mrow><mi>b</mi></mrow></mtd></mtr>`
	tagged := `<mtr><mtd intent=":equation-label"><mtext>(7)</mtext></mtd><mtd columnalign="left"><mrow><mi>a</mi></mrow></mtd></mtr>`
	words := `<mtr><mtd intent=":equation-label"><mtext>b-b</mtext></mtd><mtd columnalign="left"><mrow><mi>a</mi></mrow></mtd></mtr>`
	for _, source := range []string{
		multline(firstLine, hyphen),
		multline(tagged, firstLine),
		multline(words, firstLine),
		`<math display="block"><mtable class="align">` + firstLine + `</mtable></math>`,
		`<math><mi>x</mi></math>`,
	} {
		if got := ClearStrayMultlineLabels(source); got != source {
			t.Errorf("changed %s into %s", source, got)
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

package typstmath

import "testing"

// The lines of a multlined[t] are lines of the alignment around it, the first beside the left side; a table whose middle stands on the
// line, and one of another shape, stay tables.
func TestLinesOfATableThatHangsFromItsFirstLine(t *testing.T) {
	cell := func(content string) string {
		return `<mtr><mtd><mrow><mstyle displaystyle="true" scriptlevel="0">` + content + `</mstyle></mrow></mtd></mtr>`
	}
	table := func(place, last string) string {
		return `<math display="block" xmlns="http://www.w3.org/1998/Math/MathML"><mpadded height="13pt" depth="36pt"` + place + `><mtable columnalign="center">` +
			cell(`<mi>a</mi><mspace width="9.963pt"/>`) + `<mtr><mtd><mspace width="148pt"/></mtd></mtr>` + cell(last) + `</mtable></mpadded></math>`
	}
	hanging, gap := ` voffset="-14pt"`, `<mspace width="9.963pt"/>`
	convertMathml(t, table(hanging, gap+`<mi>b</mi>`), "a \\\n  quad b")
	convertMathml(t, table("", gap+`<mi>b</mi>`), `mat(delim: #none, a; ""; quad b)`)
	convertMathml(t, table(hanging, `<mi>b</mi>`), `mat(delim: #none, a; ""; b)`)
}

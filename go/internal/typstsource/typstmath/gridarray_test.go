package typstmath

import (
	"strings"
	"testing"
)

func plainStack(width, chunks string) string {
	return `<math xmlns="http://www.w3.org/1998/Math/MathML"><mrow><mpadded depth="10pt" height="20pt" width="` + width + `pt"><mrow>` +
		chunks + `</mrow></mpadded></mrow></math>`
}

func number(lspace, voffset, digits string) string {
	return placed(lspace, voffset, "<mn>"+digits+"</mn>")
}

// Numbers set flush right (papers5/1307): a narrow one starts in the right half of its column, by the whole width it
// lacks, and is in the column of the wide one below it.
func TestNumbersFlushRightAreOneColumn(t *testing.T) {
	rows := number("5", "9", "1") + number("35", "9", "28") + number("5", "-4", "0") + number("20", "-4", "23208")
	convertMathml(t, strings.Replace(fencedStack(rows), `width="40pt"`, `width="50pt"`, 1), `display(mat(delim: "(", 1, 28 &; 0, 23208 &))`)
	convertMathml(t, plainStack("50", across("20", "50")+rows+across("-8", "50")),
		`#box(baseline: 50% - 0.25em)[#set par(leading: 0pt);#grid(columns: 2, align: (center + horizon, right + horizon,), `+
			`inset: (x: 0.4em, y: 0.3em), grid.hline(y: 0, stroke: 0.4pt), grid.hline(y: 2, stroke: 0.4pt), $1$, $28$, $0$, $23208$)]""`)
	// Centred, the narrow one starts half of that further on; and one that starts elsewhere is in a column of its own.
	convertMathml(t, strings.Replace(fencedStack(number("5", "9", "1")+number("27.5", "9", "28")+number("5", "-4", "0")+number("20", "-4", "23208")), `width="40pt"`, `width="50pt"`, 1),
		`display(mat(delim: "(", 1, 28; 0, 23208))`)
}

// Entries of different widths that start together are flush left.
func TestEntriesThatStartTogetherAreFlushLeft(t *testing.T) {
	convertMathml(t, fencedStack(placed("5", "9", "<mi>a</mi>")+placed("5", "-4", "<mi>abcd</mi>")), `display(mat(delim: "(", & a; & "abcd"))`)
	convertMathml(t, fencedStack(placed("5", "9", "<mi>a</mi>")+placed("5", "-4", "<mi>b</mi>")), `display(mat(delim: "(", a; b))`)
}

// The columns of an array without lines and fences are kept apart (papers2/0250), where the sides of an equation
// belong together.
func TestArrayWithoutFencesKeepsItsColumns(t *testing.T) {
	row := func(voffset, first, second string) string {
		return placed("5", voffset, first) + placed("30", voffset, second)
	}
	convertMathml(t, plainStack("45", row("6", "<mi>a</mi>", "<mi>b</mi>")+row("-6", "<mi>c</mi>", "<mi>d</mi>")),
		"display(mat(delim: #none, a, b; c, d))")
	equation := (&MathWriter{}).Convert(plainStack("45", row("6", "<mi>a</mi>", "<mrow><mo>=</mo><mi>b</mi></mrow>")+
		row("-6", "<mi>c</mi>", "<mrow><mo>=</mo><mi>d</mi></mrow>")))
	if strings.Contains(equation, "mat(") {
		t.Errorf("convert = %q, want no matrix", equation)
	}
}

// \ddots is three periods, each lower and further right.
func TestPlacedDiagonalDotsAreOneEntry(t *testing.T) {
	dot := func(voffset string) string {
		return `<mpadded voffset="` + voffset + `pt"><mtext>.</mtext></mpadded>`
	}
	got := (&MathWriter{}).Convert(`<math xmlns="http://www.w3.org/1998/Math/MathML"><mrow>` + dot("7") + `<mspace width="0.2em"/>` +
		dot("4") + `<mspace width="0.2em"/>` + dot("1") + `</mrow></math>`)
	if strings.Count(got, "#place(") != 3 || strings.Contains(got, `"..."`) {
		t.Errorf("convert = %q, want three placed periods", got)
	}
}

// The columns of a cases recorded as a stack stand a \quad apart, and a tall entry inside fences stays in its row
// (papers/0198).
func TestCasesOfPlacedEntriesKeepTheirRows(t *testing.T) {
	braced := func(chunks string) string {
		return `<math xmlns="http://www.w3.org/1998/Math/MathML"><mrow><mo>{</mo><mpadded depth="16pt" height="24pt" width="90pt"><mrow>` +
			chunks + `</mrow></mpadded></mrow></math>`
	}
	word := func(voffset, text string) string { return placed("50", voffset, "<mtext>"+text+"</mtext>") }
	convertMathml(t, braced(number("0", "9", "1")+word("9", "if odd")+number("0", "-6", "0")+word("-6", "if even")),
		`display(cases(1 & quad "if odd", 0 & quad "if even"))`)
	tall := `<mrow><mo fence="true">[</mo><mrow><mn>1</mn><mstyle><mfrac><mi>a</mi><mi>b</mi></mfrac></mstyle></mrow><mo fence="true">]</mo></mrow>`
	convertMathml(t, braced(placed("0", "24", tall)+word("9", "if odd")+placed("0", "-6", "<mi>c</mi>")+word("-6", "if even")),
		`display(cases(lr(size: #100%, [ 1 frac(a, b) ]) & quad "if odd", c & quad "if even"))`)
}

package typstmath

import (
	"strconv"
	"strings"
	"testing"
)

func placed(lspace, voffset, content string) string {
	return `<mpadded depth="0pt" height="0pt" lspace="` + lspace + `pt" voffset="` + voffset + `pt" width="0pt">` + content + `</mpadded>`
}

func fencedStack(chunks string) string {
	return `<math xmlns="http://www.w3.org/1998/Math/MathML"><mrow><mo>(</mo><mpadded depth="10pt" height="20pt" width="40pt"><mrow>` +
		chunks + `</mrow></mpadded><mo>)</mo></mrow></math>`
}

// Placed entries between fences are a matrix (papers4/1059), its rows kept apart from the struts TeX places
// at voffsets of their own, and a fraction, whose voffset is its numerator's, staying in its row (papers2/0487).
func TestPlacedEntriesBetweenFencesAreAMatrix(t *testing.T) {
	strut := placed("9", "7", `<mspace height="5pt" width="8pt"/>`)
	convertMathml(t, fencedStack(placed("5", "9", "<mi>a</mi>")+strut+placed("24", "9", "<mi>b</mi>")+
		placed("5", "-11", "<mi>c</mi>")+placed("24", "0", "<mfrac><mi>d</mi><mn>2</mn></mfrac>")),
		`display(mat(delim: "(", a, b; c, frac(d, 2)))`)
	convertMathml(t, fencedStack(placed("5", "9", "<mi>a</mi>")+placed("24", "20", "<mfrac><mi>b</mi><mn>2</mn></mfrac>")+
		placed("6", "0", "<mn>0</mn>")+placed("24", "0", "<mi>d</mi>")),
		`display(mat(delim: "(", a, frac(b, 2); 0, d))`)
	// Two rows a line of text apart are two, though the second starts further right (papers6/0792).
	convertMathml(t, strings.Replace(fencedStack(placed("5", "6", "<mi>a</mi>")+placed("85", "6", "<mi>bcd</mi>")+placed("95", "-5.9", "<mi>d</mi>")), `width="40pt"`, `width="120pt"`, 1),
		`display(mat(delim: "(", a, "bcd"; "", d))`)
	// A column: its narrower entry starts further right than the one above.
	convertMathml(t, fencedStack(placed("5", "9", "<mi>abc</mi>")+placed("8", "-4", "<mi>b</mi>")),
		`display(mat(delim: "(", "abc"; b))`)
	// A shorter row's entry takes the column it starts nearest.
	convertMathml(t, fencedStack(placed("5", "9", "<mi>a</mi>")+placed("24", "9", "<mi>b</mi>")+placed("30", "-11", "<mi>d</mi>")),
		`display(mat(delim: "(", a, b; "", d))`)
}

// \vdots is three periods placed one above another: they stay one entry, and the code ends before a
// separator (papers3/0829).
func TestPlacedDotsAreOneEntry(t *testing.T) {
	for _, period := range []string{"<mtext>.</mtext>", `<mstyle scriptlevel="0"><mrow><mo>.</mo></mrow></mstyle>`} { // small ones: papers/0097
		dot := func(voffset string) string { return placed("0", voffset, period) }
		mathml := `<math xmlns="http://www.w3.org/1998/Math/MathML"><mrow>` + dot("8") + dot("4") + dot("0") + `</mrow></math>`
		got := (&MathWriter{}).Convert(mathml)
		if !strings.HasPrefix(got, "#box(") || !strings.HasSuffix(got, `]""`) || strings.Count(got, "#place(") != 3 {
			t.Errorf("convert = %q, want one box of three placed periods", got)
		}
		if !strings.Contains(got, `[#set text(bottom-edge: "baseline"); #place(`) { // in a cell a line reaches below its baseline: papers2/0344
			t.Errorf("convert = %q, want the periods placed by their baseline", got)
		}
	}
}

// A row of leader periods (\hdotsfor) spans the columns and starts none (books/0002); a leader beside
// entries leaves the columns unknown, and the stack is not taken for a matrix.
func TestLeaderRowStartsNoColumn(t *testing.T) {
	entries := placed("5", "9", "<mi>a</mi>") + placed("24", "9", "<mi>b</mi>")
	dots := func(from int) string {
		var row strings.Builder
		for at := from; at < from+9; at++ {
			row.WriteString(placed(strconv.Itoa(5+at*3), "-4", "<mtext>.</mtext>"))
		}
		return row.String()
	}
	convertMathml(t, fencedStack(entries+dots(0)), `display(mat(delim: "(", a, b; . . . ., . . . . .))`)
	beside := (&MathWriter{}).Convert(fencedStack(entries + placed("2", "-4", "<mi>c</mi>") + dots(1)))
	if strings.Contains(beside, "mat(") {
		t.Errorf("convert = %q, want no matrix", beside)
	}
}

// A mat's delimiter is one character: ‖ is itself, "||" does not compile (books/0002).
func TestMatrixNormDelimiterIsOneCharacter(t *testing.T) {
	column := fencedStack(placed("5", "9", "<mi>abc</mi>") + placed("8", "-4", "<mi>b</mi>"))
	convertMathml(t, strings.NewReplacer("<mo>(</mo>", "<mo>‖</mo>", "<mo>)</mo>", "<mo>‖</mo>").Replace(column),
		`display(mat(delim: "‖", "abc"; b))`)
}

// An entry between two columns has its own, and a wide entry centred in its column starts left of the
// narrow entry above it (papers3/0765, papers3/0770).
func TestMatrixColumnsFollowTheCentring(t *testing.T) {
	convertMathml(t, fencedStack(placed("5", "20", "<mi>a</mi>")+placed("24", "20", "<mi>b</mi>")+
		placed("14.5", "9", "<mn>1</mn>")+placed("5", "-4", "<mi>c</mi>")+placed("24", "-4", "<mi>d</mi>")),
		`display(mat(delim: "(", a, "", b; "", 1, ""; c, "", d))`)
	convertMathml(t, fencedStack(placed("12", "9", "<mi>a</mi>")+placed("30", "9", "<mi>b</mi>")+
		placed("5", "-4", "<mi>abc</mi>")),
		`display(mat(delim: "(", a, b; "abc", ""))`)
}

// The columns of a smallmatrix are nearer than those of an array (papers3/0596), and those of an array whose first
// column is blank do not show its margin (papers3/0829).
func TestMatrixColumnSpaces(t *testing.T) {
	small := func(entry string) string {
		return `<mrow><mstyle displaystyle="false" scriptlevel="1">` + entry + `</mstyle></mrow>`
	}
	stack := strings.Replace(fencedStack(placed("0", "6", small("<mi>x</mi>"))+placed("7.3", "0", small("<mi>y</mi>"))), `width="40pt"`, `width="11.6pt"`, 1)
	convertMathml(t, stack, `mat(delim: "(", x, ""; "", y)`)
	convertMathml(t, fencedStack(placed("15", "9", "<mi>a</mi>")+placed("29.5", "9", "<mi>b</mi>")+
		placed("15", "-4", "<mi>c</mi>")+placed("29.5", "-4", "<mi>d</mi>")), `display(mat(delim: "(", a, b; c, d))`)
}

// The entries of a diagonal are not one column: the first is too narrow to fill it (papers3/0596).
func TestDiagonalIsNoColumn(t *testing.T) {
	convertMathml(t, fencedStack(placed("5", "9", "<mi>g</mi>")+placed("24", "-4", "<mi>h</mi>")),
		`display(mat(delim: "(", g, ""; "", h))`)
}

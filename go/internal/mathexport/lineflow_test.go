package mathexport

import (
	"strings"
	"testing"
)

func pinned(start, offset, inner string) string {
	return `<mpadded width="0pt" height="0pt" depth="0pt" lspace="` + start + `" voffset="` + offset + `">` + inner + `</mpadded>`
}

func sized(width, inner string) string {
	return `<mpadded width="` + width + `" height="7pt" depth="2pt">` + inner + `</mpadded>`
}

func flowed(inner string) string {
	root := ParsePaper(mathOpen + inner + `</math>`)
	for _, line := range linesOf(root) {
		line.flow()
	}
	return root.String()
}

// The words of a \text box follow each other, each at least as wide as TeX's distance to the next (papers2/0373: the
// parenthesis after a name stood on its last letter).
func TestPiecesOfALineFollowEachOther(t *testing.T) {
	got := flowed(sized("60pt", `<mrow>`+pinned("3pt", "0pt", `<mtext>rate</mtext>`)+pinned("33pt", "0pt", `<mi>x</mi>`)+pinned("40pt", "4pt", `<mtext>of it</mtext>`)+`</mrow>`))
	for _, want := range []string{
		`style='min-width:max-content' width='60pt'><mrow>`,
		`style='padding-inline-start:3pt;min-width:max-content' voffset='0pt' width='30.000000pt'><mtext>rate`,
		`style='min-width:max-content' voffset='0pt' width='7.000000pt'><mi>x`,
		`style='min-width:max-content' voffset='4pt' width='20.000000pt'><mtext>of it`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("no %s in %s", want, got)
		}
	}
}

// The bars at the ends of a framed formula stand on their feet, below the line (papers6/0519: the number after the formula
// stood on its last sign).
func TestBarsBelongToTheirLine(t *testing.T) {
	bar := `<mspace width="0.4pt" height="15pt" depth="0pt" mathbackground="#000000"/>`
	got := flowed(sized("60pt", pinned("0pt", "-6.5pt", bar)+pinned("4pt", "0pt", `<mi>x</mi>`)+pinned("59.6pt", "-6.5pt", bar)))
	if strings.Count(got, "min-width:max-content") != 2 || !strings.Contains(got, `width='55.600000pt'><mi>x`) {
		t.Errorf("the bars do not follow the formula: %s", got)
	}
	// Its lines above and below are as wide as the box on the page (they stopped the box from growing once).
	edge := `<mspace width="60pt" height="0.4pt" depth="0pt" mathbackground="#000000"/>`
	framed := flowed(sized("60pt", pinned("0pt", "8.6pt", edge)+pinned("0pt", "-6.5pt", bar)+pinned("4pt", "0pt", `<mi>x</mi>`)+pinned("59.6pt", "-6.5pt", bar)+pinned("0pt", "-6.9pt", edge)))
	if strings.Count(framed, "min-width:max-content") != 2 || strings.Count(framed, "linear-gradient") != 4 || strings.Count(framed, "visibility:hidden") != 2 ||
		!strings.Contains(framed, " left 0 bottom 10.600000pt/100% max(1px,0.400000pt) ") ||
		!strings.Contains(framed, " right 0 bottom ") {
		t.Errorf("the frame does not grow with its formula: %s", framed)
	}
	// The line behind the signs goes back by its width: a display would scroll as far as it reaches.
	if strings.Count(framed, "transform:translateX(-60pt)") != 1 {
		t.Errorf("the closing line reaches out of its box: %s", framed)
	}
	under := `<mspace width="40pt" height="0.4pt" depth="0pt" mathbackground="#000000"/>`
	if got := flowed(sized("60pt", pinned("0pt", "0pt", `<mi>x</mi>`)+pinned("0pt", "-9pt", under))); strings.Contains(got, "max-content") {
		t.Errorf("a rule under the formula is in its line: %s", got)
	}
}

// The box of a \bigr\} is as wide as the brace of the page's font: a paper in Times has narrower ones, and its subscript stood on
// the page's brace (papers4/1014).
func TestASizedDelimiterHasTheRoomOfItsSign(t *testing.T) {
	got := flowed(sized("3.9pt", pinned("0pt", "0pt", `<mrow><mo minsize="12pt">}</mo></mrow>`)))
	if strings.Count(got, "min-width:max-content") != 2 || !strings.Contains(got, `width='3.900000pt'><mrow><mo minsize='12pt'>`) {
		t.Errorf("the brace may stand on the sign after it: %s", got)
	}
}

// Lines of an array and pieces set over each other by their author stay where TeX put them.
func TestPiecesThatDoNotFollowEachOther(t *testing.T) {
	for name, inner := range map[string]string{
		"two lines":           pinned("0pt", "14pt", `<mi>a</mi>`) + pinned("20pt", "0pt", `<mi>b</mi>`),
		"back to the left":    pinned("20pt", "0pt", `<mi>a</mi>`) + pinned("0pt", "0pt", `<mi>b</mi>`),
		"out of its box left": pinned("-9pt", "0pt", `<mi>a</mi>`),
	} {
		if got := flowed(sized("60pt", inner)); strings.Contains(got, "max-content") {
			t.Errorf("%s: %s", name, got)
		}
	}
	over := flowed(sized("60pt", pinned("0pt", "0pt", sized("12pt", `<mi>L</mi>`))+pinned("5pt", "0pt", `<mtext>slashed</mtext>`)))
	if !strings.Contains(over, `<mpadded depth='0pt' height='0pt' voffset='0pt' width='5.000000pt'>`) {
		t.Errorf("a piece its author set over the next one takes room: %s", over)
	}
}

// The first column of aligned lines ends where the next one begins and grows to the left (papers4/1014: the last sign
// before the equals sign stood on it).
func TestColumnFlushRightGrowsToTheLeft(t *testing.T) {
	cell := func(width string) string { return sized(width, pinned("0pt", "0pt", `<mi>a</mi>`)) }
	got := flowed(sized("90pt", pinned("0pt", "14pt", cell("40pt"))+pinned("40pt", "14pt", cell("50pt"))+
		pinned("10pt", "0pt", cell("30pt"))+pinned("40pt", "0pt", cell("20pt"))))
	for width, count := range map[string]int{"40pt": 1, "30pt": 1, "50pt": 0, "20pt": 0} {
		if strings.Count(got, "transform:translateX(calc("+width+" - 100%))") != count {
			t.Errorf("column of %s: %s", width, got)
		}
	}
}

// The uprights of a sign made of lines stand inside its box: they are no sides of a frame (papers/0059, a sign of independence with four of them).
func TestTheStrokesOfASignAreNoFrame(t *testing.T) {
	stroke := `<mspace width="0.4pt" height="8pt" depth="0pt" mathbackground="#000000"/>`
	foot := `<mspace width="9pt" height="0.2pt" depth="0.2pt" mathbackground="#000000"/>`
	got := flowed(sized("9pt", pinned("0pt", "0pt", foot)+pinned("2.8pt", "0pt", stroke)+pinned("5.8pt", "0pt", stroke)))
	if strings.Count(got, "linear-gradient") != 1 || strings.Count(got, "visibility:hidden") != 1 {
		t.Errorf("the sign has lines at its sides: %s", got)
	}
}

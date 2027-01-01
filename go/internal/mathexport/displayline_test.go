package mathexport

import (
	"strings"
	"testing"
)

func displayed(inner string) string {
	root := ParsePaper(strings.Replace(mathOpen, "<math", `<math display="block"`, 1) + inner + `</math>`)
	display := displayLine(root)
	for _, line := range linesOf(root) {
		if line.box == display {
			line.atPage()
		}
		line.flow()
	}
	return root.String()
}

// A display printed at the left of a line wider than the page's room left no place for its number (papers2/0438: 82 numbers
// stood under their formulas).
func TestADisplayLeavesRoomForItsNumber(t *testing.T) {
	left := displayed(sized("674.8pt", pinned("0pt", "0pt", `<mi>x</mi>`)))
	for _, want := range []string{`style='width:min(674.8pt,100%);min-width:max-content'`, `style='width:max-content`} {
		if !strings.Contains(left, want) {
			t.Errorf("no %s in %s", want, left)
		}
	}
	// The indentation stays.
	if indented := displayed(sized("674.8pt", pinned("25pt", "0pt", sized("100pt", `<mi>x</mi>`)))); !strings.Contains(indented, "width:min(674.8pt,100%)") || !strings.Contains(indented, "padding-inline-start:25pt") {
		t.Errorf("an indented formula lost its place: %s", indented)
	}
}

// The browser centres a display itself, in the room it has.
func TestACentredDisplayGivesUpItsIndentation(t *testing.T) {
	got := displayed(sized("600pt", pinned("250pt", "0pt", sized("100pt", `<mi>x</mi>`))))
	if !strings.Contains(got, `style='width:max-content;margin-inline-start:-250pt;min-width:max-content' width='600pt'`) || !strings.Contains(got, `style='width:max-content;padding-inline-start:250pt`) {
		t.Errorf("a centred formula keeps the printed line: %s", got)
	}
	// Beside a number at the left it stands in the middle of the room that is left (papers6/0598).
	if beside := displayed(sized("600pt", pinned("260pt", "0pt", sized("100pt", `<mi>x</mi>`)))); !strings.Contains(beside, "margin-inline-start:-260pt") {
		t.Errorf("beside a number at the left it keeps the printed line: %s", beside)
	}
	// In a row of its own as well (papers5/1273).
	if inRow := displayed(`<mrow>` + sized("600pt", pinned("250pt", "0pt", sized("100pt", `<mi>x</mi>`))) + `</mrow>`); !strings.Contains(inRow, "margin-inline-start:-250pt") {
		t.Errorf("in a row it keeps the printed line: %s", inRow)
	}
}

// An empty box without a size beside the line is not in its way (papers3/0786: the numbers of two equations stood under them); one
// with a size, or with a sign, is.
func TestAnEmptyBoxBesideTheLine(t *testing.T) {
	line := sized("600pt", pinned("250pt", "0pt", sized("100pt", `<mi>x</mi>`)))
	box := func(width, inner string) string {
		return `<mpadded width="` + width + `" height="0pt" depth="0pt">` + inner + `</mpadded>`
	}
	for before, fitted := range map[string]bool{box("0pt", ""): true, box("0pt", "<mrow></mrow>"): true, box("9pt", ""): false, box("0pt", "<mi>y</mi>"): false} {
		if got := displayed(`<mrow>` + before + line + `</mrow>`); strings.Contains(got, "margin-inline-start:-250pt") != fitted {
			t.Errorf("after %s the line fits the page: %v, want %v: %s", before, !fitted, fitted, got)
		}
	}
}

// Several pieces keep the places TeX gave them.
func TestALineOfSeveralPiecesStays(t *testing.T) {
	got := displayed(sized("600pt", `<mrow>`+pinned("0pt", "0pt", `<mi>x</mi>`)+pinned("300pt", "0pt", `<mi>y</mi>`)+`</mrow>`))
	if strings.Contains(got, "100%)") || !strings.Contains(got, "600pt") {
		t.Errorf("the line changed: %s", got)
	}
}

// The empty box a fraction ends with hangs below the line, and the display scrolled down to it (papers2/0254, papers2/0438).
func TestEmptyPiecesDoNotHangBelowADisplay(t *testing.T) {
	got := displayed(sized("674.8pt", `<mrow>`+pinned("0pt", "0pt", `<mi>x</mi>`)+pinned("50pt", "16.8pt", `<mspace width="1.6pt"/>`)+`</mrow>`))
	if strings.Count(got, "display:none") != 1 {
		t.Errorf("the empty piece is still in the way: %s", got)
	}
}

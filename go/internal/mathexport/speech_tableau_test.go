package mathexport

import (
	"fmt"
	"strings"
	"testing"
)

// drawnBox is a box of ytableau at a column and row, counted from 0, with what it holds.
func drawnBox(column, row int, held string) string {
	pin := func(x, y float64, part string) string {
		return fmt.Sprintf(`<mpadded width="0pt" height="0pt" depth="0pt" lspace="%.2fpt" voffset="%.2fpt">%s</mpadded>`, x, y, part)
	}
	line := func(width, height float64) string {
		return fmt.Sprintf(`<mspace mathbackground="#000000" width="%.2fpt" height="%.2fpt" depth="0pt"/>`, width, height)
	}
	x, y := float64(15*column), float64(-15*row)
	if held == "" {
		held = `<mspace width="14pt" height="9pt" depth="3pt"/>`
	}
	return pin(x+4, y+6, held) + pin(x, y, line(0.4, 15)) + pin(x+15, y, line(0.4, 15)) +
		pin(x, y+15, line(15.4, 0.4)) + pin(x, y-0.2, line(15.4, 0.4))
}

// A diagram was silent, and a tableau was its numbers in a row (papers/0187).
func TestATableauIsNamedByItsBoxes(t *testing.T) {
	for want, boxes := range map[string]string{
		"Young diagram with rows of 2 and 1":                    drawnBox(0, 0, "") + drawnBox(1, 0, "") + drawnBox(0, 1, ""),
		"Young diagram with one row of 2":                       drawnBox(0, 0, "") + drawnBox(1, 0, ""),
		"skew diagram with rows in columns 2 to 3 and column 1": drawnBox(1, 0, "") + drawnBox(2, 0, "") + drawnBox(0, 1, ""),
		"box": drawnBox(0, 0, ""),
		"Young tableau, first row 1, 2, second row 3, end tableau":                             drawnBox(0, 0, "<mn>1</mn>") + drawnBox(1, 0, "<mn>2</mn>") + drawnBox(0, 1, "<mn>3</mn>"),
		"Young tableau, first row from the second column 1, second row empty box, end tableau": drawnBox(1, 0, "<mn>1</mn>") + drawnBox(0, 1, ""),
		"1": drawnBox(0, 0, "<mn>1</mn>"),
	} {
		root := ParsePaper(`<math xmlns="http://www.w3.org/1998/Math/MathML"><mrow>` + boxes + `</mrow></math>`)
		if got := AltText(root); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}

// MathCAT drops a part that shows only lines, and its name with it.
func TestADiagramHoldsItsName(t *testing.T) {
	root := ParsePaper(`<math xmlns="http://www.w3.org/1998/Math/MathML"><mrow>` + drawnBox(0, 0, "") + drawnBox(1, 0, "") + `</mrow></math>`)
	cleanSpeech(root)
	if !strings.Contains(root.String(), "<mtext>\u200b</mtext>") {
		t.Errorf("nothing holds the name: %s", root)
	}
}

// Boxes with a gap in a row, or anything beside the boxes, are no tableau.
func TestOtherBoxesHaveNoName(t *testing.T) {
	for _, boxes := range []string{drawnBox(0, 0, "") + drawnBox(2, 0, ""), drawnBox(0, 0, "") + drawnBox(1, 0, "") + "<mo>+</mo>"} {
		root := ParsePaper(`<math xmlns="http://www.w3.org/1998/Math/MathML"><mrow>` + boxes + `</mrow></math>`)
		cleanSpeech(root)
		if strings.Contains(root.String(), "intent") {
			t.Errorf("named: %s", root)
		}
	}
}

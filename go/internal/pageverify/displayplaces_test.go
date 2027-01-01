package pageverify

import (
	"fmt"
	"testing"
)

// displaysOf are the two sides of a document with displayed formulas of the widths, each set by its side's rule in a column of 400.
func displaysOf(widths []float64, inPrint, onPage func(width float64) float64) (map[int]*PrintedFormula, []DrawnFormula, map[string]int) {
	printed, numbers := map[int]*PrintedFormula{}, map[string]int{}
	var drawn []DrawnFormula
	for index, width := range widths {
		id := fmt.Sprintf("n-%d", index)
		numbers[id] = index + 1
		left, start := inPrint(width), onPage(width)
		printed[index+1] = &PrintedFormula{Glyphs: []PrintedGlyph{
			{Text: "a", Size: 10, Left: left, Right: left + 5, Top: 100, Bottom: 105, Line: 105, Page: 1},
			{Text: "b", Size: 10, Left: left + width - 5, Right: left + width, Top: 98, Bottom: 105, Line: 105, Page: 1},
			{Text: "7", Size: 10, Left: 395, Right: 400, Top: 98, Bottom: 105, Line: 105, Page: 1},
		}}
		drawn = append(drawn, DrawnFormula{ID: id, Display: true, Text: "ab", Signs: []DrawnSign{
			{Text: "a", Left: start, Right: start + 5, Size: 10},
			{Text: "b", Left: start + width - 5, Right: start + width, Size: 10},
			{Text: "7", Left: 395, Right: 400, Size: 10, Label: true},
		}})
	}
	return printed, drawn, numbers
}

func TestDisplaysInTheMiddleOnOneSideOnlyAreOneFinding(t *testing.T) {
	t.Parallel()
	atLeft := func(float64) float64 { return 20 }
	inMiddle := func(width float64) float64 { return (400 - width) / 2 }
	widths := []float64{60, 90, 130, 170, 210, 250, 300, 340}
	for name, one := range map[string]struct {
		widths          []float64
		inPrint, onPage func(float64) float64
		text            string
	}{
		"both at the left":       {widths, atLeft, atLeft, ""},
		"both in the middle":     {widths, inMiddle, inMiddle, ""},
		"the page in the middle": {widths, atLeft, inMiddle, "displayed formulas are printed at the left, on the page in the middle"},
		"the page at the left":   {widths, inMiddle, atLeft, "displayed formulas are printed in the middle, on the page at the left"},
		"too few":                {widths[:5], atLeft, inMiddle, ""},
		"all of one width":       {[]float64{90, 90, 90, 90, 90, 90, 90, 90}, atLeft, inMiddle, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			printed, drawn, numbers := displaysOf(one.widths, one.inPrint, one.onPage)
			found := displayFindings(partsOfPrint(printed, numbers), drawn, numbers)
			if one.text == "" && len(found) != 0 || one.text != "" && (len(found) != 1 || found[0].Text != one.text) {
				t.Errorf("findings %v, want %q", found, one.text)
			}
		})
	}
}

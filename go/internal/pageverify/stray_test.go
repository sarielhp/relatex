package pageverify

import (
	"slices"
	"testing"
)

// The prototype's tests of the lines of no formula, of signs the records name wrongly and of bars.

// glyphAt is a glyph 5 bp wide and 7 bp high on the line, of the formula; 0 is a glyph of the words.
func glyphAt(left, line float64, formula int) glyph {
	return glyph{PrintedGlyph: PrintedGlyph{Text: "x", Left: left, Right: left + 5, Top: line - 7, Bottom: line, Line: line, Page: 3}, formula: formula}
}

// linesGiven are the lines that each formula of the glyphs gets.
func linesGiven(glyphs []glyph, rules ...PageRule) map[int]int {
	found := map[int]*PrintedFormula{}
	readPage(found, glyphs, rules)
	lines := map[int]int{}
	for number, own := range found {
		lines[number] = len(own.Lines)
	}
	return lines
}

func line(left, top, right, bottom float64) PageRule { return PageRule{3, left, top, right, bottom} }

// \underline{x} over a line that begins with an x too, and \overline{x} under one: the line is three of its
// thicknesses from its letter.
func TestALineBetweenTwoFormulasBelongsToTheNearerLetter(t *testing.T) {
	rows := []glyph{glyphAt(100, 50, 7), glyphAt(100, 64, 8), glyphAt(90, 64, 8)}
	if got := linesGiven(rows, line(100, 51.2, 105, 51.6), line(100, 55.4, 105, 55.8)); got[7] != 1 || got[8] != 1 {
		t.Errorf("lines %v", got)
	}
	if got := linesGiven([]glyph{glyphAt(100, 50, 7), glyphAt(100, 59.3, 8)}, line(100, 50.7, 105, 51.1)); got[7] != 0 || got[8] != 1 {
		t.Errorf("a low line: %v", got)
	}
}

// The label of an arrow in a drawing, and the words of the line above.
func TestTheLinesOfADrawingAndOfWordsAreOfNoFormula(t *testing.T) {
	rows := []glyph{glyphAt(100, 50, 7), glyphAt(110, 50, 7)}
	shaft := line(100, 41.4, 115, 41.8)
	ticks := []PageRule{line(99.8, 38.5, 100.2, 41.5), line(114.8, 38.5, 115.2, 41.5)}
	words := func(at float64) []glyph { return append([]glyph{glyphAt(100, at, 0), glyphAt(103, at, 0)}, rows...) }
	for name, one := range map[string]struct{ got, want int }{
		"with ticks":    {linesGiven(rows, shaft, ticks[0], ticks[1])[7], 0},
		"alone":         {linesGiven(rows, shaft)[7], 1},
		"beyond":        {linesGiven(rows, line(96, 51.5, 119, 52.4))[7], 0},
		"spaces":        {linesGiven(rows, line(96.7, 41.4, 118.3, 41.8))[7], 1},
		"one space":     {linesGiven(rows, line(96.7, 41.4, 117.5, 41.8))[7], 0},
		"spaces below":  {linesGiven(rows, line(96.7, 51.5, 118.3, 52.4))[7], 0},
		"under words":   {linesGiven(words(40.2), line(100, 41.4, 108, 41.8))[7], 0},
		"higher words":  {linesGiven(words(38), line(100, 41.4, 108, 41.8))[7], 1},
		"ends at signs": {linesGiven(words(40.2), shaft)[7], 1},
	} {
		if one.got != one.want {
			t.Errorf("%s: %d lines, want %d", name, one.got, one.want)
		}
	}
}

// A diagram whose only sign outside the picture is the comma after it.
func TestTheSignsOfADiagramAreInItsPicture(t *testing.T) {
	if got := pictured([]int{2, 2, 0}, []int{0, 0, 7}); !slices.Equal(got, []int{7}) {
		t.Fatalf("pictured %v", got)
	}
	comma := at{text: ",", left: 3, line: 1}
	page := drawn(at{text: "x", left: 0, line: 1}, at{text: "y", left: 1, line: 1.2}, at{text: "b", left: 2, line: 1}, comma)
	inPrint := printed(comma)
	inPrint.Picture = true
	silent(t, compared(inPrint, page))
	inPrint.Picture = false
	expect(t, compared(inPrint, page), "added", "")
}

// MnSymbol: its backslash is a slash in the records, and the bar of its ↦ has no name.
func TestSignsTheRecordsNameWronglyOrNotAtAll(t *testing.T) {
	signs := []at{{text: "x", left: 0, line: 1}, {text: "/", left: 0.6, line: 1.2}, {text: "y", left: 1.2, line: 1.2}}
	shown := slices.Clone(signs)
	shown[1].text = "\\"
	inPrint := printed(signs...)
	inPrint.Glyphs[1].Font = "MnSymbolE12"
	silent(t, compared(inPrint, drawn(shown...)))
	expect(t, compared(printed(signs...), drawn(shown...)), "lost", "«/»")
	if got := joinedPair[[2]string{nameless, "→"}]; got != nameless {
		t.Errorf("a tail without a name and an arrow: %q", got)
	}
}

// \doteq is printed as a dot over an equals sign; a dot that stands on the line is another sign.
func TestTheDotOverAnEqualsSign(t *testing.T) {
	found := spelled(nil, "≐", Sign{Top: 1, Bottom: 2, Line: 2, Size: 1})
	index := slices.IndexFunc(found, func(sign *Sign) bool { return sign.Char == "." })
	if index < 0 || found[index].Line != 1.1 || found[index].Bottom != 1.1 {
		t.Errorf("the dot of ≐: %+v", found)
	}
}

// The scripts of \bar{x} under the end of its bar are not under the line.
func TestTheScriptsBesideABar(t *testing.T) {
	bar := &Sign{Set: 0, Left: 0, Right: 1.2, Top: 0.2}
	signs := []*Sign{{Set: 1, Left: 0, Right: 0.6, Line: 1, Size: 1}, {Set: 2, Left: 0.6, Right: 0.9, Line: 1.2, Size: 0.7}}
	if got := under(bar, signs); !slices.Equal(got, besides{1}) {
		t.Errorf("under the bar: %v", got)
	}
}

// The upright line of a matrix goes on on the other side of the line across it; two with a gap are two.
func TestAnUprightLineCrossedByAnother(t *testing.T) {
	halves := []Line{{Left: 1, Top: 0, Right: 1.04, Bottom: 1}, {Left: 1, Top: 1.04, Right: 1.04, Bottom: 2}}
	cross := Line{Left: 0, Top: 1, Right: 2, Bottom: 1.04}
	if got := joinedLines(bridged(halves, []Line{cross}), true, lineTouch); len(got) != 1 {
		t.Errorf("crossed: %+v", got)
	}
	if got := joinedLines(bridged(halves, nil), true, lineTouch); len(got) != 2 {
		t.Errorf("apart: %+v", got)
	}
}

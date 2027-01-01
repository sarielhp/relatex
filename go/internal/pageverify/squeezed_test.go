package pageverify

import "testing"

// linesOfText are the glyphs of lines of words of a font of 10 bp: words of three letters, each 5 bp wide, with a space between them.
func linesOfText(page, count int, top, space float64) []glyph {
	var found []glyph
	for line := range count {
		left := 100.0
		for word := range 6 {
			for range 3 {
				found = append(found, glyph{PrintedGlyph: PrintedGlyph{Text: "a", Font: "cmr10", Size: 10, Left: left, Right: left + 5, Line: top + 12*float64(line), Page: page}})
				left += 5
			}
			if word < 5 {
				left += space
			}
		}
	}
	return found
}

// formulaOf are the glyphs of a formula of a line, each 5 bp wide, at their places.
func formulaOf(line float64, texts []string, lefts ...float64) []glyph {
	var found []glyph
	for index, left := range lefts {
		found = append(found, glyph{PrintedGlyph: PrintedGlyph{Text: texts[index], Font: "cmmi10", Size: 10, Left: left, Right: left + 5, Top: line - 7, Bottom: line, Line: line, Page: 1}, formula: 1})
	}
	return found
}

func TestALineThatTeXSqueezed(t *testing.T) {
	text := linesOfText(1, 40, 100, 3.3)
	sum := []string{"a", "−", "b"}
	state := func(glyphs []glyph) squeeze {
		found := map[int]*PrintedFormula{1: {}}
		for _, own := range glyphs {
			if own.formula == 1 {
				found[1].Glyphs = append(found[1].Glyphs, own.PrintedGlyph)
			}
		}
		markSqueezed(found, linesOfPrint(glyphs))
		return found[1].Glyphs[0].Squeezed
	}
	for name, one := range map[string]struct {
		line []glyph
		want squeeze
	}{
		"words that stand near": {linesOfText(1, 1, 700, 2.3), nearWords},
		"words as they are":     {linesOfText(1, 1, 700, 3.3), 0},
		"no word":               {nil, 0},
	} {
		if got := state(append(append(text, one.line...), formulaOf(700, sum, 230, 235, 240)...)); got != one.want {
			t.Errorf("%s: %d, want %d", name, got, one.want)
		}
	}
	// The text goes from 100 to 206.5.
	if got := state(append(text, formulaOf(700, sum, 100, 150, 201.5)...)); got != wholeWidth {
		t.Errorf("a display as wide as the text: %d", got)
	}
	// papers2/0487: a display in a list, with its number beyond the text.
	if got := state(append(text, formulaOf(700, sum, 130, 150, 216)...)); got != wholeWidth {
		t.Errorf("a display too wide for the text: %d", got)
	}
	if got := state(append(text, formulaOf(700, sum, 130, 150, 180)...)); got != 0 {
		t.Errorf("a display with room at its sides: %d", got)
	}
}

// squeezedRow is a sign between two others, printed with no room before it and with after behind it, and with room on the page beside it.
func squeezedRow(char string, after, room float64, state squeeze) []pair {
	row := []pair{{boxAt("]", 0, 0), boxAt("]", 0, 0)}, {boxAt(char, 1, 0.5), boxAt(char, 1, 0.5+room)}, {boxAt("b", 2, 1+after), boxAt("b", 2, 1+2*room)},
		{boxAt("−", 3, 1.72+after), boxAt("−", 3, 1.72+2*room)}, {boxAt("c", 4, 2.44+after), boxAt("c", 4, 2.44+2*room)}}
	for _, own := range row {
		own[0].Squeezed = state
	}
	return row
}

// A binary sign with no room in a squeezed line has room on the page, though a sign in a box of its own keeps its room in print ("−" here;
// papers/0130, papers/0175). In any other line it is a fault, and so is more room than a binary sign has.
func TestABinarySignOfASqueezedLine(t *testing.T) {
	for name, one := range map[string]struct {
		pairs   []pair
		display bool
		faults  int
	}{
		"near words":                  {squeezedRow("+", 0, 0.22, nearWords), false, 0},
		"not squeezed":                {squeezedRow("+", 0, 0.22, 0), false, 1},
		"too much room":               {squeezedRow("+", 0, 0.5, nearWords), false, 1},
		"a full display":              {squeezedRow("+", 0, 0.22, wholeWidth), true, 0},
		"a full line of a paragraph":  {squeezedRow("+", 0, 0.22, wholeWidth), false, 1},
		"a relation":                  {squeezedRow("=", 0, 0.27, nearWords), false, 1},
		"what is left of a set minus": {squeezedRow(`\`, 0.02, 0.22, nearWords), false, 0},
		"a backslash has no room":     {squeezedRow(`\`, 0, 0.22, nearWords), false, 1},
		"a set minus of another line": {squeezedRow(`\`, 0.02, 0.22, 0), false, 1},
	} {
		if got := gapFindings(one.pairs, setting{display: one.display}); len(got) != one.faults {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

// \text{satisfies}: the ligature is one glyph, whose letters touch (papers4/1105).
func TestTheLettersOfALigatureTouch(t *testing.T) {
	inPrint := printed(at{text: "s", left: 0, line: 1}, at{text: "ﬁ", left: 0.5, line: 1, wide: 0.56}, at{text: "e", left: 1.06, line: 1})
	page := func(room float64) DrawnFormula {
		found := drawn(at{text: "s", left: 0, line: 1}, at{text: "f", left: 0.5, line: 1, wide: 0.3}, at{text: "i", left: 0.8 + room, line: 1, wide: 0.26}, at{text: "e", left: 1.06 + room, line: 1})
		for index := range found.Signs {
			found.Signs[index].Start, found.Signs[index].End = found.Signs[index].Left, found.Signs[index].Right
		}
		return found
	}
	silent(t, compared(inPrint, page(0)))
	expect(t, compared(inPrint, page(0.3)), "gap", "«f» and «i»")
}

// "P,": the printed font sets the comma under the arm of the letter; on the page it stands behind it, but not a space away.
func TestACommaUnderTheArmOfALetter(t *testing.T) {
	row := func(shown float64, font string) []pair {
		pairs := []pair{{boxAt("P", 0, 0), boxAt("P", 0, 0)}, {boxAt(",", 1, 0.36), boxAt(",", 1, 0.5+shown)}}
		pairs[1][0].Font = font
		return pairs
	}
	for name, one := range map[string]struct {
		pairs  []pair
		faults int
	}{"behind the letter": {row(0.14, ""), 0}, "a space away": {row(0.3, ""), 1}, "a comma of another font": {row(0.14, "cmr10"), 1}} {
		if got := gapFindings(one.pairs, setting{}); len(got) != one.faults {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

// V₁⊕⋯⊕V: the room that is lost is that of ⊕, and the dots beside it are no binary signs (papers3/0596).
func TestASignBeforeDotsInASqueezedLine(t *testing.T) {
	row := func(state squeeze) []pair {
		pairs := []pair{{boxAt("V", 0, 0), boxAt("V", 0, 0)}, {boxAt("⊕", 1, 0.5), boxAt("⊕", 1, 0.72)}, {boxAt("⋅", 2, 1), boxAt("⋅", 2, 1.44)},
			{boxAt("⋅", 3, 1.5), boxAt("⋅", 3, 1.94)}, {boxAt("⋅", 4, 2), boxAt("⋅", 4, 2.44)}, {boxAt("⊕", 5, 2.5), boxAt("⊕", 5, 3.16)}, {boxAt("V", 6, 3), boxAt("V", 6, 3.88)}}
		for _, own := range pairs {
			own[0].Squeezed = state
		}
		return pairs
	}
	if got := gapFindings(row(nearWords), setting{}); len(got) != 0 {
		t.Errorf("a squeezed line: %+v", got)
	}
}

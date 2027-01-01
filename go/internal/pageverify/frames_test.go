package pageverify

import "testing"

// The planted faults of the prototype's tests (test/page_print_test.rb) for frames, rows over each other,
// bold by repetition and long arrows.

// formulasOf gives each formula its glyphs, 5 wide and 7 high on their lines, in bp.
func formulasOf(rows ...[3]float64) formulaGlyphs {
	found := formulaGlyphs{own: map[int][]glyph{}}
	for _, row := range rows {
		number := int(row[2])
		if _, ok := found.own[number]; !ok {
			found.order = append(found.order, number)
		}
		found.own[number] = append(found.own[number], glyph{formula: number,
			PrintedGlyph: PrintedGlyph{Text: "a", Left: row[0], Right: row[0] + 5, Top: row[1] - 7, Bottom: row[1], Line: row[1]}})
	}
	return found
}

func linesOf(found []ownedRule) map[int]int {
	count := map[int]int{}
	for _, own := range found {
		count[own.number]++
	}
	return count
}

// A frame belongs to the formula inside it, though the next box of a table touches the one between them.
func TestAFrameBelongsToTheFormulaInside(t *testing.T) {
	formulas := formulasOf([3]float64{420, 449, 7}, [3]float64{430, 449, 7}, [3]float64{417, 460, 8}, [3]float64{430, 460, 8},
		[3]float64{420, 471, 9}, [3]float64{430, 471, 9})
	var rules []PageRule
	for _, top := range []float64{440.6, 462} {
		rules = append(rules, PageRule{3, 417.1, top, 439.4, top + 0.4}, PageRule{3, 417.1, top + 0.2, 417.5, top + 12.3},
			PageRule{3, 439, top + 0.2, 439.4, top + 12.3}, PageRule{3, 417.1, top + 12.1, 439.4, top + 12.5})
	}
	if got := linesOf(owned(formulas, rules, nil)); got[7] != 4 || got[8] != 0 || got[9] != 4 {
		t.Errorf("lines of each formula: %v", got)
	}
}

// The rows of a matrix are no lines of a paragraph: a line as long as the longest row is the formula's.
func TestALongLineBetweenTheRowsOfAMatrix(t *testing.T) {
	rows := [][3]float64{{100, 50, 7}, {200, 50, 7}, {100, 64, 7}, {200, 64, 7}, {100, 78, 7}, {290, 78, 7}}
	matrix := formulasOf(rows...)
	tall := matrix.own[7][0]
	tall.Left, tall.Right, tall.Top, tall.Bottom, tall.Line = 90, 95, 45, 81, 57
	matrix.own[7] = append([]glyph{tall}, matrix.own[7]...)
	rules := []PageRule{{3, 99, 53, 296, 53.4}}
	if with, without := len(owned(matrix, rules, nil)), len(owned(formulasOf(rows...), rules, nil)); with != 1 || without != 0 {
		t.Errorf("with its delimiter %d lines, without %d", with, without)
	}
}

func TestRowsOverEachOtherAndTooFarApart(t *testing.T) {
	signs := []at{{text: "a", left: 0, line: 1}, {text: "b", left: 1.6, line: 1}, {text: "c", left: 0, line: 3}, {text: "d", left: 1.6, line: 3}}
	moved := func(by float64) DrawnFormula {
		page := append([]at(nil), signs...)
		page[2].line += by
		page[3].line += by
		return drawn(page...)
	}
	kinds := func(found []Finding) map[string]bool {
		seen := map[string]bool{}
		for _, one := range found {
			seen[one.Kind] = true
		}
		return seen
	}
	if found := compared(printed(signs...), moved(-1.7)); !kinds(found)["overlap"] {
		t.Errorf("rows over each other: %+v", found)
	}
	silent(t, compared(printed(signs...), moved(0)))
}

// \pmb prints its sign several times: it is one sign, and bold.
func TestASignPrintedSeveralTimesIsOneBoldSign(t *testing.T) {
	inPrint := printed(at{text: "A", left: 0, line: 1})
	for _, step := range []float64{0.2, 0.4} {
		copied := inPrint.Glyphs[0]
		copied.Left, copied.Place = copied.Left+step, len(inPrint.Glyphs)
		inPrint.Glyphs = append(inPrint.Glyphs, copied)
	}
	signs := printedSigns(inPrint.Glyphs)
	if len(signs) != 1 || signs[0].Alphabet&Bold == 0 {
		t.Errorf("signs %+v", signs)
	}
}

// The space TeX sets after a relation is no shaft of a long arrow.
func TestTheSpaceAfterAnArrowIsNoShaft(t *testing.T) {
	if !shaftGap(0, false) || !shaftGap(1.5, false) || shaftGap(thickSpace, true) || shaftGap(-0.1, true) {
		t.Error("the gaps a shaft fills")
	}
}

package tables

import (
	"math"
	"slices"
)

// lineInk is the ink of one printed line of a cell, in sp.
type lineInk struct{ base, left, right float64 }

// markFlushParagraphs sets the alignment of a cell of an l, c or r column to l when TeX broke its text into the lines of a paragraph wider
// than the cell, or in the middle of several columns: longtable's caption is a \parbox of its own width in a \multicolumn{n}{c}, whose lines begin at one
// edge. The column's letter then only places the paragraph. It reads the cells markPrintedAlignments leaves aside.
func (e *rich) markFlushParagraphs(table any, rows []*NativeRow, cells []*GridCell) {
	boxes, noalign, glyphs := cellBoxes(rows), noalignCellSet(rows), e.glyphsByCell(table)
	for _, cell := range cells {
		box := boxes[key(cell.SourceCell)]
		if !cell.Wrap || cell.Alignment != "c" || box == nil || noalign[key(cell.SourceCell)] {
			continue
		}
		left, right, flush := flushParagraph(inkLines(glyphs[key(cell.SourceCell)]))
		if !flush {
			continue
		}
		room := [2]float64{left - box[0], box[1] - right}
		standsOut := max(room[0], room[1]) < -alignTolerance
		if standsOut || cell.Colspan > 1 && (math.Abs(room[0]-room[1]) <= alignTolerance || max(room[0], room[1]) <= number(cell.PaddingSP)+alignTolerance) {
			cell.Alignment = "l"
		}
	}
}

// flushParagraph is the ends of the lines of a paragraph, and whether they begin at one edge while the last ends short of the others:
// centred lines of unequal width begin apart.
func flushParagraph(lines []lineInk) (left, right float64, flush bool) {
	if len(lines) < 2 {
		return 0, 0, false
	}
	left, right = lines[0].left, lines[0].right
	for _, line := range lines[1:] {
		if math.Abs(line.left-lines[0].left) > alignTolerance {
			return 0, 0, false
		}
		left, right = min(left, line.left), max(right, line.right)
	}
	return left, right, right-lines[len(lines)-1].right > alignSlack
}

// glyphsByCell are the signs of a table's cells, by source cell.
func (e *rich) glyphsByCell(table any) map[string][]NativeGlyph {
	found := map[string][]NativeGlyph{}
	for _, event := range e.events {
		if event.Type != "glyphs" || !equalValues(event.Table, table) {
			continue
		}
		for _, glyph := range event.Glyphs {
			if glyph.HasWidth {
				found[key(glyph.Cell)] = append(found[key(glyph.Cell)], glyph)
			}
		}
	}
	return found
}

// inkLines is the ink of the printed lines of a cell from the top, as wrapsInTeX tells lines: the signs of the largest size at
// least 0.9 of it apart; a smaller sign belongs to the nearest line.
func inkLines(glyphs []NativeGlyph) []lineInk {
	biggest := 0.0
	for _, glyph := range glyphs {
		biggest = max(biggest, number(glyph.SizeSP))
	}
	var lines []lineInk
	for _, glyph := range glyphs {
		base := number(glyph.BaselineSP[1])
		if number(glyph.SizeSP) == biggest && !slices.ContainsFunc(lines, func(line lineInk) bool { return math.Abs(line.base-base) < 0.9*biggest }) {
			lines = append(lines, lineInk{base, math.Inf(1), math.Inf(-1)})
		}
	}
	for _, glyph := range glyphs {
		base, at := number(glyph.BaselineSP[1]), number(glyph.BaselineSP[0])
		near := 0
		for index := range lines {
			if math.Abs(lines[index].base-base) < math.Abs(lines[near].base-base) {
				near = index
			}
		}
		lines[near].left, lines[near].right = min(lines[near].left, at), max(lines[near].right, at+number(glyph.WidthSP))
	}
	slices.SortFunc(lines, func(a, b lineInk) int {
		if a.base < b.base {
			return -1
		}
		return 1
	})
	return lines
}

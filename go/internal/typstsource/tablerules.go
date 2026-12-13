package typstsource

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// tableBody is a grid's rules as Typst table arguments. A double rule (two parallel
// lines the layout merged into one segment) is drawn as its two lines with an empty
// row or column of the gap's size between them: Typst has no double stroke, and the
// empty track keeps the true spacing. vFake and hFake hold those tracks by the
// boundary they stand at (their size in points); hFake's stack at a boundary holds
// every inserted row there in print order (a double's gap, a trimmed junction's
// separation, a fragment join's), and a rule's lvl/select says below which of them
// its line prints. before holds the rule lines to write before each final row.
type tableBody struct {
	before      map[int][]string
	vFake       map[int]float64
	hFake       map[int][]float64
	fakeRows    map[int]bool    // final row indexes that are inserted empty rows
	fakeHeights map[int]float64 // an inserted final row's height, by final index
	columnsArg  string
	rowsArg     string
	finalCols   int
	finalRows   int
	origRows    int
	// A breakable table (scheme) draws its horizontal rules as the bottom
	// strokes of the cells above them (see typstTableBody): cellStrokes keyes
	// a cell's bottom stroke by its id, rowStrokes a fake row's segments (in
	// final columns) by final row index, cov decomposes a span over the row
	// above it. scheme is false for nested and unbreakable tables, which keep
	// table.hline lines.
	scheme      bool
	cellStrokes map[string]string
	rowStrokes  map[int][]strokeSeg
	cov         *coverage
	// trimLevel is the stack position of a boundary's row of trimmed pieces;
	// rowLines holds the pieces drawn as lines inside a fake row (by final row).
	trimLevel map[int]int
	rowLines  map[int][]lineSeg
}

// strokeSeg is one fake row's stroked column range [start, end) in final
// columns, on its side (bottom, or top for the bottom dummy row).
type strokeSeg struct {
	start, end int
	stroke     string
	side       string
}

// lineSeg is a trimmed rule piece drawn inside a fake 0pt row as a line over
// final columns [start, end), set in from the columns' edges by trimStart and
// trimEnd points: a table.hline cannot stop short of a column edge.
type lineSeg struct {
	start, end         int
	trimStart, trimEnd float64
	stroke             string
}

// covCell is one cell present in an original row, for span decomposition.
type covCell struct {
	start, end int
	rowspan    int
	id         string
}

// coverage indexes a grid's cells by original row: the cells present in a
// row and the column intervals rowspans from above cover there.
type coverage struct {
	present map[int][]covCell
	covered map[int][][2]int
}

func buildCoverage(cells []*paperdoc.Cell) *coverage {
	cov := &coverage{present: map[int][]covCell{}, covered: map[int][][2]int{}}
	for _, cell := range cells {
		row := reqInt(cell.Row, "row")
		start := reqInt(cell.Column, "column")
		end := start + reqInt(cell.Colspan, "colspan")
		id := ""
		if cell.ID != nil {
			id = *cell.ID
		}
		cov.present[row] = append(cov.present[row], covCell{start, end, reqInt(cell.Rowspan, "rowspan"), id})
		for offset := 1; offset < reqInt(cell.Rowspan, "rowspan"); offset++ {
			cov.covered[row+offset] = append(cov.covered[row+offset], [2]int{start, end})
		}
	}
	for row := range cov.present {
		cells := cov.present[row]
		sort.Slice(cells, func(a, b int) bool { return cells[a].start < cells[b].start })
	}
	for row := range cov.covered {
		intervals := cov.covered[row]
		sort.Slice(intervals, func(a, b int) bool { return intervals[a][0] < intervals[b][0] })
	}
	return cov
}

// collisionGapPT is the height of the fake row separating a fragment join's two
// rules (the last of one fragment, the first of the next, at one boundary):
// past the acceptance's double gap, so they read as two singles, not a double.
const collisionGapPT = 3.4

// typstTableBody merges the grid's rules into Typst lines. nested tables keep their
// rules but get no inserted tracks: a double rule of a nested tabular is two
// coincident lines there, which at least adds nothing the LaTeX does not draw.
//
// dummies marks a table that may split across pages. Such a table draws its
// horizontal rules as the bottom strokes of the cells above them (the bottom
// dummy row's top strokes for the last boundary's single rule), with empty
// 0pt dummy rows past its edges where a rule stands at the first or last
// boundary: Typst repeats an outer hline at every fragment's top and bottom,
// and draws a hline sitting exactly on a break boundary in both fragments,
// while a cell's bottom stroke belongs to that cell's row and prints once,
// in whichever fragment the row lands. A line no cell ending at the boundary
// can carry whole (a rowspan crossing it, a partial cell, a padding column)
// stands as the bottom stroke of an inserted 0pt row at that boundary, which
// likewise prints once. Nested tables and tables that fit a page
// (no dummies) keep hlines throughout.
func typstTableBody(rules []tableRule, columns, cellRows int, cells []*paperdoc.Cell, nested bool, dummies bool, joins map[int]bool) *tableBody {
	merged := dropDuplicateTopSingles(mergeRules(rules), joins)
	body := &tableBody{before: map[int][]string{}, vFake: map[int]float64{}, hFake: map[int][]float64{}, fakeRows: map[int]bool{}, fakeHeights: map[int]float64{}}
	body.origRows = cellRows
	for _, rule := range merged {
		if rule.axis == "horizontal" {
			body.origRows = max(body.origRows, rule.y)
		} else {
			body.origRows = max(body.origRows, rule.end)
		}
	}
	if dummies && !nested {
		body.scheme = true
		body.cellStrokes = map[string]string{}
		body.rowStrokes = map[int][]strokeSeg{}
		body.cov = buildCoverage(cells)
	}
	body.insertEdgeDummies(merged, dummies)
	body.insertDoubleGaps(merged, nested)
	body.insertCollisionGaps(merged, nested)
	body.insertTrimmedRows(merged, nested)
	body.appendBottomDummy(merged, dummies)
	body.insertFallbackRows(merged)
	fakeTotal := 0
	for at, stack := range body.hFake {
		// The inserted rows stand before original row at, at final indexes
		// at + (insertions at smaller boundaries), in stack order.
		start := at + body.rowShiftBelow(at)
		for offset, height := range stack {
			body.fakeRows[start+offset] = true
			body.fakeHeights[start+offset] = height
		}
		fakeTotal += len(stack)
	}
	body.placeTrimmedPieces(merged)
	body.finalCols = columns + len(body.vFake)
	body.finalRows = body.origRows + fakeTotal
	body.columnsArg = body.tracksArgument(columns, body.vFake)
	if len(body.hFake) > 0 {
		body.rowsArg = body.tracksArgument(body.finalRows, nil)
	}
	for _, rule := range merged {
		body.emitRule(rule, nested)
	}
	return body
}

// insertTrimmedRows gives each boundary carrying trimmed pieces (\cmidrule(lr),
// \cline pieces LaTeX keeps apart) one 0pt inserted row, in which placeTrimmedPieces
// draws every piece as a line at its recorded trims: level on the boundary and
// separate, as LaTeX prints them, with no change to any row height.
func (body *tableBody) insertTrimmedRows(merged []tableRule, nested bool) {
	if nested {
		return
	}
	body.trimLevel = map[int]int{}
	for index := range merged {
		rule := &merged[index]
		if rule.axis != "horizontal" || rule.style == "double" || (rule.trimStart <= 0 && rule.trimEnd <= 0) {
			continue
		}
		rule.inRow = true
		if _, ok := body.trimLevel[rule.y]; !ok {
			body.hFake[rule.y] = append(body.hFake[rule.y], 0)
			body.trimLevel[rule.y] = len(body.hFake[rule.y])
		}
	}
}

// placeTrimmedPieces records each trimmed piece as a line of its boundary's
// inserted row, by the row's final index.
func (body *tableBody) placeTrimmedPieces(merged []tableRule) {
	for _, rule := range merged {
		if !rule.inRow {
			continue
		}
		final := rule.y + body.rowShiftBelow(rule.y) + body.trimLevel[rule.y] - 1
		if body.rowLines == nil {
			body.rowLines = map[int][]lineSeg{}
		}
		body.rowLines[final] = append(body.rowLines[final], lineSeg{
			start: rule.start + body.colShiftBelow(rule.start), end: rule.end + body.colShiftBelow(rule.end),
			trimStart: rule.trimStart, trimEnd: rule.trimEnd, stroke: strokeArg(rule),
		})
	}
}

// pieceCell is a trimmed piece as one cell of its fake row spanning the piece's
// columns: a line placed at the cell's top edge, the boundary, short of the
// edges by the trims.
func pieceCell(seg lineSeg) string {
	left, right := trimPT(seg.trimStart), trimPT(seg.trimEnd)
	return fmt.Sprintf("table.cell(colspan: %d, inset: 0pt)[#place(dx: %s, line(length: 100%% - %s - %s, stroke: %s))]",
		seg.end-seg.start, left, left, right, seg.stroke)
}

func trimPT(points float64) string {
	if points <= 0 {
		return "0pt"
	}
	return formatPoints(points)
}

// insertEdgeDummies stacks the top dummy row at boundary 0 when a breakable
// table carries a rule there, and lifts that boundary's lines below it. The
// bottom dummy lands last in its boundary's stack (appendBottomDummy), so the
// last boundary's lines print above it.
func (body *tableBody) insertEdgeDummies(merged []tableRule, dummies bool) {
	if !dummies {
		return
	}
	for index := range merged {
		if merged[index].axis == "horizontal" && merged[index].y == 0 {
			body.hFake[0] = append(body.hFake[0], 0)
			for other := range merged {
				if merged[other].axis == "horizontal" && merged[other].y == 0 {
					merged[other].lvl++
				}
			}
			return
		}
	}
}

// appendBottomDummy stacks the bottom dummy row at the last boundary when a
// breakable table carries a rule there.
func (body *tableBody) appendBottomDummy(merged []tableRule, dummies bool) {
	if !dummies {
		return
	}
	for _, rule := range merged {
		if rule.axis == "horizontal" && rule.y == body.origRows {
			body.hFake[body.origRows] = append(body.hFake[body.origRows], 0)
			return
		}
	}
}

// insertFallbackRows gives a scheme line that no ending cell can carry whole
// (its span decomposition has a piece no cell owns: a rowspan crossing, a
// partial cell, a padding column) an inserted 0pt row at the foot of its
// boundary's stack: the line then stands as that row's bottom stroke and
// prints once, where a table.hline piece would print on both sides of a page
// break falling there. Only a line standing on the boundary itself (level 0)
// reaches the decomposition; a line already below an inserted row takes that
// row's stroke whole, and a last-boundary single takes the bottom dummy's.
func (body *tableBody) insertFallbackRows(merged []tableRule) {
	if !body.scheme {
		return
	}
	for index := range merged {
		rule := &merged[index]
		if rule.axis != "horizontal" || rule.lvl != 0 || rule.y == 0 ||
			(rule.style != "double" && rule.y == body.origRows) || !body.needsFallback(rule) {
			continue
		}
		body.hFake[rule.y] = append([]float64{0}, body.hFake[rule.y]...)
		rule.lvl++
		bumpLevel(&rule.lvl2)
		for other := range merged {
			if other == index {
				continue
			}
			peer := &merged[other]
			if peer.axis == "horizontal" && peer.y == rule.y {
				bumpLevel(&peer.lvl)
				bumpLevel(&peer.lvl2)
			}
		}
	}
}

// bumpLevel lifts a rule line one inserted row down, leaving a line already
// on the boundary (level 0) where it stands.
func bumpLevel(level *int) {
	if *level > 0 {
		*level++
	}
}

// needsFallback reports whether no ending cell can carry the rule's span
// whole: some piece of its decomposition has no cell of its own.
func (body *tableBody) needsFallback(rule *tableRule) bool {
	for _, piece := range body.decompose(rule.y-1, rule.start, rule.end) {
		if piece.cellID == "" {
			return true
		}
	}
	return false
}

// insertDoubleGaps records the empty row or column a double rule's two lines need
// between them, by the boundary the rule sits at, and the level its second line
// prints at (below its gap row).
func (body *tableBody) insertDoubleGaps(merged []tableRule, nested bool) {
	if nested {
		return
	}
	for index := range merged {
		rule := &merged[index]
		if rule.style != "double" {
			continue
		}
		if rule.axis == "horizontal" {
			body.hFake[rule.y] = append(body.hFake[rule.y], doubleGap(*rule))
			rule.lvl2 = len(body.hFake[rule.y])
		} else {
			body.vFake[rule.y] = doubleGap(*rule)
		}
	}
}

// insertCollisionGaps separates two rules that would print as one at a
// fragment join: the last rule of one fragment (segments on the cells above
// the boundary) and the first of the next (on the cells below), overlapping
// in span at one boundary. The later prints below a gap row, far enough below
// to read as its own single, not half of a double.
func (body *tableBody) insertCollisionGaps(merged []tableRule, nested bool) {
	if nested {
		return
	}
	byBoundary := map[int][]int{}
	for index := range merged {
		if merged[index].axis == "horizontal" {
			byBoundary[merged[index].y] = append(byBoundary[merged[index].y], index)
		}
	}
	for y, indexes := range byBoundary {
		if tops := collidingTops(merged, indexes); len(tops) > 0 {
			body.hFake[y] = append(body.hFake[y], collisionGapPT)
			for _, index := range tops {
				merged[index].lvl = len(body.hFake[y])
			}
		}
	}
}

// collidingTops is the indexes of one boundary's top-side singles that
// overlap a rule from below the boundary: the next fragment's first lines,
// which a gap row moves below the previous fragment's last line.
func collidingTops(merged []tableRule, indexes []int) []int {
	var tops []int
	for _, index := range indexes {
		rule := &merged[index]
		if rule.side != "top" || rule.style == "double" {
			continue
		}
		for _, other := range indexes {
			base := &merged[other]
			if base.side != "top" && rule.start < base.end && base.start < rule.end {
				tops = append(tops, index)
				break
			}
		}
	}
	return tops
}

// tracksArgument is the Typst columns or rows argument for the body's inserted
// tracks: a count, or a list naming each inserted track's size among autos. For
// rows the inserted tracks are the fake rows (by their final indexes).
func (body *tableBody) tracksArgument(count int, fake map[int]float64) string {
	if len(body.hFake) > 0 && fake == nil {
		return body.rowTracksArgument()
	}
	if len(fake) == 0 {
		return strconv.Itoa(count)
	}
	parts := []string{}
	for index := range count {
		if gap, ok := fake[index]; ok {
			parts = append(parts, formatPoints(gap))
		}
		parts = append(parts, "auto")
	}
	if gap, ok := fake[count]; ok {
		parts = append(parts, formatPoints(gap))
	}
	return "(" + strings.Join(parts, ", ") + ")"
}

// rowTracksArgument is the rows argument when inserted rows exist: each
// final row named by its inserted height (0pt for a fallback row), else auto.
func (body *tableBody) rowTracksArgument() string {
	parts := []string{}
	for row := range body.finalRows {
		if height, ok := body.fakeHeights[row]; ok {
			if height == 0 {
				parts = append(parts, "0pt")
			} else {
				parts = append(parts, formatPoints(height))
			}
		} else {
			parts = append(parts, "auto")
		}
	}
	return "(" + strings.Join(parts, ", ") + ")"
}

// emitRule writes one merged rule (or, for a double rule with its inserted track,
// its two lines) into the lines before the row it starts at. A breakable
// table's horizontal lines go through emitLine's stroke scheme instead; a
// trimmed piece is drawn in its boundary's row of pieces.
func (body *tableBody) emitRule(rule tableRule, nested bool) {
	if rule.inRow {
		return
	}
	stroke := strokeArg(rule)
	if rule.style == "double" {
		stroke = strokeArgLine(rule)
	}
	if rule.axis == "horizontal" {
		y := rule.y + body.rowShiftBelow(rule.y)
		start, end := rule.start+body.colShiftBelow(rule.start), rule.end+body.colShiftBelow(rule.end)
		body.emitLine(rule, y+rule.lvl, start, end, stroke, false)
		if rule.style == "double" && !nested {
			body.emitLine(rule, y+rule.lvl2, start, end, strokeArgLine2(rule), true)
		}
		return
	}
	x := rule.y + body.colShiftBelow(rule.y)
	start := rule.start + body.rowShiftBelow(rule.start)
	end := rule.end + body.rowShiftBelow(rule.end)
	body.before[start] = append(body.before[start], vlineArg(x, start, end, stroke))
	if rule.style == "double" && !nested {
		body.before[start] = append(body.before[start], vlineArg(x+1, start, end, stroke))
	}
}

// emitLine writes one horizontal line at final boundary fb over final
// columns [start, end). Outside the stroke scheme it is a table.hline. In the
// scheme a single rule at the last boundary stands as the bottom dummy row's
// top stroke; a line whose row above is an inserted (fake) row stands as that
// row's bottom stroke over its columns; otherwise the span decomposes over
// the real row above it: cells ending at this boundary carry their piece as
// a bottom stroke, the rest keeps hlines.
func (body *tableBody) emitLine(rule tableRule, fb, start, end int, stroke string, line2 bool) {
	if !body.scheme {
		body.before[fb] = append(body.before[fb], hlineArg(fb, start, end, stroke))
		return
	}
	if !line2 && rule.style != "double" && rule.lvl == 0 && rule.y == body.origRows {
		dummy := body.bottomDummyFinal()
		body.rowStrokes[dummy] = append(body.rowStrokes[dummy], strokeSeg{start, end, stroke, "top"})
		return
	}
	above := fb - 1
	if above >= 0 && body.fakeRows[above] {
		body.rowStrokes[above] = append(body.rowStrokes[above], strokeSeg{start, end, stroke, "bottom"})
		return
	}
	if above < 0 {
		body.before[fb] = append(body.before[fb], hlineArg(fb, start, end, stroke))
		return
	}
	row := body.origOfFinal(above)
	for _, piece := range body.decompose(row, rule.start, rule.end) {
		if piece.cellID != "" {
			body.cellStrokes[piece.cellID] = stroke
			continue
		}
		pStart := piece.start + body.colShiftBelow(piece.start)
		pEnd := piece.end + body.colShiftBelow(piece.end)
		body.before[fb] = append(body.before[fb], hlineArg(fb, pStart, pEnd, stroke))
	}
}

// spanPiece is one piece of a decomposed span: columns [start, end) of an
// original row, carried as a bottom stroke by the cell cellID (empty: a
// table.hline piece keeps the columns).
type spanPiece struct {
	start, end int
	cellID     string
}

// decompose splits the original span [start, end) at boundary row above+1
// over origRow's cells: a cell present in the row, ending at the boundary
// (rowspan 1) and lying wholly in the span carries its columns; every other
// column (a rowspan crossing, a partial cell, a padding column) is a hline
// piece. Adjacent hline pieces merge.
// spanSplit sweeps one decomposition, extending the open hline piece to
// each `to` (adjacent hline pieces merge into one).
type spanSplit struct {
	pieces []spanPiece
	cur    int
}

func (split *spanSplit) hline(to int) {
	if to <= split.cur {
		return
	}
	if last := len(split.pieces) - 1; last >= 0 && split.pieces[last].cellID == "" && split.pieces[last].end == split.cur {
		split.pieces[last].end = to
	} else {
		split.pieces = append(split.pieces, spanPiece{split.cur, to, ""})
	}
	split.cur = to
}

func (body *tableBody) decompose(origRow, start, end int) []spanPiece {
	split := &spanSplit{pieces: []spanPiece{}, cur: start}
	for _, cell := range body.cov.present[origRow] {
		if cell.end <= start || cell.start >= end {
			continue
		}
		lo, hi := max(cell.start, start), min(cell.end, end)
		if lo > split.cur {
			split.hline(lo)
		}
		if cell.rowspan == 1 && cell.id != "" && lo == cell.start && hi == cell.end {
			split.pieces = append(split.pieces, spanPiece{lo, hi, cell.id})
		} else {
			split.hline(hi)
		}
		split.cur = max(split.cur, hi)
	}
	for _, span := range body.cov.covered[origRow] {
		if span[1] <= start || span[0] >= end {
			continue
		}
		lo, hi := max(span[0], start), min(span[1], end)
		// Present cells above already claimed their columns; a covered piece
		// only fills what cur has not passed in order. Covered intervals
		// never overlap present cells of the same row.
		if hi <= split.cur {
			continue
		}
		if lo > split.cur {
			split.hline(lo)
		}
		split.hline(hi)
	}
	split.hline(end)
	return split.pieces
}

// bottomDummyFinal is the final row index of the bottom dummy row: the last
// inserted row at the last boundary.
func (body *tableBody) bottomDummyFinal() int {
	stack := body.hFake[body.origRows]
	index := body.origRows + body.rowShiftBelow(body.origRows) + len(stack) - 1
	return index
}

// pairDoubles joins the two lines of a double rule that arrive as two singles
// on one boundary: a vertical pair ("||" columns) always, and a horizontal
// pair (a bottom \hline\hline) where the layout did not merge it into one
// segment of style double. The lines stand apart by their offsets from the
// cell edge; the gap between them is apart minus one line's thickness. Two
// singles on opposite cell edges (the last rule of one fragment and the first
// of the next, both at the join) are no pair: close together they stay apart
// (typstTableBody separates them), never doubled. Each line keeps its own
// thickness (a source double's lines need not match).
func pairDoubles(rules []tableRule) []tableRule {
	used := make([]bool, len(rules))
	result := []tableRule{}
	for index, rule := range rules {
		if used[index] {
			continue
		}
		used[index] = true
		if rule.style == "double" || rule.trimStart > 0 || rule.trimEnd > 0 {
			result = append(result, rule)
			continue
		}
		result = append(result, pairWithPartner(rules, used, index))
	}
	return result
}

// pairWithPartner is rules[index] after meeting the first later rule it pairs
// with (marked used): the doubled rule, the heavier of two stacked singles,
// or the rule itself where none pairs.
func pairWithPartner(rules []tableRule, used []bool, index int) tableRule {
	rule := rules[index]
	for other := index + 1; other < len(rules); other++ {
		candidate := rules[other]
		if used[other] || !pairCandidate(rule, candidate) {
			continue
		}
		apart := math.Abs(candidate.offset - rule.offset)
		gap := round2(apart - max(rule.thickness, candidate.thickness))
		if apart <= 0.05 || (gap <= 0.03 && rule.side == candidate.side) {
			// The lines stand on one edge at one place (two \cmidrule of
			// different weights stacked on one boundary): the model
			// reads them as one line of the heavier weight, so the
			// thinner is covered and prints nothing more. Opposite
			// edges at a fragment join are no pair (see above): both
			// lines stand, separated by the collision row.
			if rule.side == "" || candidate.side == rule.side {
				used[other] = true
				rule.thickness = max(rule.thickness, candidate.thickness)
				return rule
			}
			continue
		}
		if !pairsAsDouble(rule, candidate, apart, gap) {
			continue
		}
		used[other] = true
		rule.style = "double"
		rule.line = rule.thickness
		rule.line2 = candidate.thickness
		rule.gap = gap
		rule.thickness = round2(apart + (rule.thickness+candidate.thickness)/2)
		rule.offset = 0
		return rule
	}
	return rule
}

// pairCandidate reports whether candidate covers the same place as rule, with
// a like weight and color, and is itself an untrimmed single.
func pairCandidate(rule, candidate tableRule) bool {
	return candidate.axis == rule.axis && candidate.style != "double" &&
		candidate.y == rule.y && candidate.start == rule.start && candidate.end == rule.end &&
		candidate.color == rule.color && math.Abs(candidate.thickness-rule.thickness) <= 0.5 &&
		candidate.trimStart == 0 && candidate.trimEnd == 0
}

// pairsAsDouble reports whether two singles apart by apart, with gap between
// their lines, are the two lines of one double rule.
func pairsAsDouble(rule, candidate tableRule, apart, gap float64) bool {
	if apart > 4.5 || gap <= 0.03 {
		return false
	}
	return rule.side == "" || candidate.side == "" || rule.side == candidate.side || apart > 1.2
}

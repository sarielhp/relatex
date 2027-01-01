package typsttables

import (
	"fmt"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/text"
	"sort"
	"strconv"
	"strings"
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
	geometry    *tableGeometry
	finalCols   int
	finalRows   int
	origCols    int
	origRows    int
	// A breakable table (scheme) draws its horizontal rules as the bottom
	// strokes of the cells above them (see typstTableBody): cellStrokes keyes
	// a cell's bottom stroke by its id, vFakeStrokes an inserted gap column's
	// bottom stroke by [origRow, boundary], rowStrokes a fake row's segments
	// (in final columns) by final row index, cov decomposes a span over the row
	// above it. scheme is false for nested and unbreakable tables, which keep
	// table.hline lines.
	scheme       bool
	cellStrokes  map[string]string
	vFakeStrokes map[[2]int]string
	rowStrokes   map[int][]strokeSeg
	cov          *coverage
	// trimLevel is the stack position of a boundary's row of trimmed pieces;
	// rowLines holds the pieces drawn as lines inside a fake row (by final row).
	trimLevel map[int]int
	rowLines  map[int][]lineSeg
	// strokeScale multiplies every emitted thickness by relatex-rule-scale: a
	// scaled whole table sets that variable to 1/f so strokes keep their size.
	strokeScale bool
	defaults    tableRuleDefaults
	// headEndsDouble: the repeated head ends with a double line, both halves its own (doubleUnderHead).
	headEndsDouble bool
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
		row := ReqInt(cell.Row, "row")
		start := ReqInt(cell.Column, "column")
		end := start + ReqInt(cell.Colspan, "colspan")
		id := ""
		if cell.ID != nil {
			id = *cell.ID
		}
		cov.present[row] = append(cov.present[row], covCell{start, end, ReqInt(cell.Rowspan, "rowspan"), id})
		for offset := 1; offset < ReqInt(cell.Rowspan, "rowspan"); offset++ {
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
	return typstTableBodyScaled(rules, columns, cellRows, cells, nested, dummies, joins, false)
}

func typstTableBodyScaled(rules []tableRule, columns, cellRows int, cells []*paperdoc.Cell, nested bool, dummies bool, joins map[int]bool, strokeScale bool, defaults ...tableRuleDefaults) *tableBody {
	var def tableRuleDefaults
	if len(defaults) > 0 {
		def = defaults[0]
	}
	merged := dropDuplicateTopSingles(mergeRules(rules), joins)
	body := &tableBody{before: map[int][]string{}, vFake: map[int]float64{}, hFake: map[int][]float64{}, fakeRows: map[int]bool{}, fakeHeights: map[int]float64{}, origCols: columns, strokeScale: strokeScale, defaults: def}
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
		body.vFakeStrokes = map[[2]int]string{}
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
// separate, as LaTeX prints them, with no change to any row height. Pieces below
// a wider line of their boundary (\toprule\cmidrule{3-8}, \hline\cline{1-2}) stand
// as far below it as LaTeX has them.
func (body *tableBody) insertTrimmedRows(merged []tableRule, nested bool) {
	if nested {
		return
	}
	body.trimLevel = map[int]int{}
	for index := range merged {
		rule := &merged[index]
		if rule.axis != "horizontal" || rule.style == "double" {
			continue
		}
		drop := dropBelowLine(merged, *rule)
		if rule.trimStart <= 0 && rule.trimEnd <= 0 && drop <= 0 {
			continue
		}
		rule.inRow = true
		if _, ok := body.trimLevel[rule.y]; !ok {
			if drop > 0 {
				body.hFake[rule.y] = append(body.hFake[rule.y], drop)
			}
			body.hFake[rule.y] = append(body.hFake[rule.y], 0)
			body.trimLevel[rule.y] = len(body.hFake[rule.y])
		}
	}
}

// stackedPT is how far below a line another one still belongs to its stack.
const stackedPT = 4.5

// dropBelowLine is how far a rule stands below the wider line of its boundary, in points: 0 for one that is below none.
func dropBelowLine(rules []tableRule, rule tableRule) float64 {
	drop := 0.0
	for _, line := range rules {
		if line.axis != rule.axis || line.y != rule.y || line.side != rule.side || line.style == "double" ||
			line.start > rule.start || line.end < rule.end || line.end-line.start == rule.end-rule.start {
			continue
		}
		if apart := round2(rule.offset - line.offset); apart > 0.05 && apart <= stackedPT && (drop == 0 || apart < drop) {
			drop = apart
		}
	}
	return drop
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
			start: body.finalRuleStart(rule.start), end: body.finalRuleEnd(rule.end),
			trimStart: rule.trimStart, trimEnd: rule.trimEnd, stroke: body.strokeArg(rule),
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
	return text.FormatPoints(points)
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
			body.hFake[rule.y] = append(body.hFake[rule.y], doubleGap(*rule, body.defaults.doubleRuleSepPT))
			rule.lvl2 = len(body.hFake[rule.y])
		} else {
			body.vFake[rule.y] = max(body.vFake[rule.y], doubleGap(*rule, body.defaults.doubleRuleSepPT))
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
			parts = append(parts, text.FormatPoints(gap))
		}
		parts = append(parts, "auto")
	}
	if gap, ok := fake[count]; ok {
		parts = append(parts, text.FormatPoints(gap))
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
				parts = append(parts, text.FormatPoints(height))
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
	stroke := body.strokeArg(rule)
	if rule.style == "double" {
		stroke = body.strokeArgLine(rule)
	}
	if rule.axis == "horizontal" {
		y := rule.y + body.rowShiftBelow(rule.y)
		start, end := body.finalRuleStart(rule.start), body.finalRuleEnd(rule.end)
		body.emitLine(rule, y+rule.lvl, start, end, stroke, false)
		if rule.style == "double" && !nested {
			body.emitLine(rule, y+rule.lvl2, start, end, body.strokeArgLine2(rule), true)
		}
		return
	}
	x := rule.y + body.colShiftBelow(rule.y)
	start := rule.start + body.rowShiftBelow(rule.start)
	end := rule.end + body.rowShiftBelow(rule.end)
	if rule.style != "double" && rule.atRight && !nested {
		if _, ok := body.vFake[rule.y]; ok {
			x++
		}
	}
	body.before[start] = append(body.before[start], vlineArg(x, start, end, stroke))
	if rule.style == "double" && !nested {
		body.before[start] = append(body.before[start], vlineArg(x+1, start, end, body.strokeArgLine2(rule)))
	}
}

// emitLine writes one horizontal line at final boundary fb over final
// columns [start, end). Outside the stroke scheme it is a table.hline. In the
// scheme a single rule at the last boundary stands as the bottom dummy row's
// top stroke; a line whose row above is an inserted (fake) row stands as that
// row's bottom stroke over its columns; otherwise the span decomposes over
// the real row above it: cells ending at this boundary carry their piece as
// a bottom stroke, the rest keeps hlines. A line over the repeated head is one of the head's own.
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
	if above < 0 || rule.overHead {
		body.before[fb] = append(body.before[fb], hlineArg(fb, start, end, stroke))
		return
	}
	row := body.origOfFinal(above)
	for _, piece := range body.decompose(row, rule.start, rule.end) {
		if piece.cellID != "" {
			body.cellStrokes[piece.cellID] = stroke
			continue
		}
		pStart := body.finalRuleStart(piece.start)
		pEnd := body.finalRuleEnd(piece.end)
		body.before[fb] = append(body.before[fb], hlineArg(fb, pStart, pEnd, stroke))
	}
	for at := range body.vFake {
		if (rule.start < at && at < rule.end) || (at == 0 && rule.start == 0) || (at == body.origCols && rule.end == body.origCols) {
			body.vFakeStrokes[[2]int{row, at}] = stroke
		}
	}
}

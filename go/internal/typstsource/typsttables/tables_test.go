package typsttables

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

// A segment is the part of its cell's edge the rule covers: a \cline{2-3} segment of
// the cell in column 1 is the rule over column 1 only, at the cell's bottom boundary.
func TestSegmentRuleCoversItsColumns(t *testing.T) {
	cell := paperdoc.CellFromMap(map[string]any{
		"id": "c", "row": int64(1), "column": int64(1), "rowspan": int64(1), "colspan": int64(2),
	})
	segment := tablemodel.RuleSegment{
		Axis: "horizontal", Side: "bottom", Start: 0.0, End: 0.5,
		ThicknessSP: int64(26_214), OffsetSP: int64(0),
	}
	rule, ok := segmentRule(cell, segment, nil)
	if !ok {
		t.Fatal("segment not a rule")
	}
	if rule.y != 2 || rule.start != 1 || rule.end != 2 || rule.thickness != 0.4 {
		t.Errorf("rule = %+v, want the bottom of row 1 over column 1 at 0.4pt", rule)
	}
	tall := paperdoc.CellFromMap(map[string]any{
		"id": "c", "row": int64(1), "column": int64(1), "rowspan": int64(2), "colspan": int64(1),
	})
	vertical := tablemodel.RuleSegment{
		Axis: "vertical", Side: "left", Start: 0.5, End: 1.0,
		ThicknessSP: int64(26_214), OffsetSP: int64(0),
	}
	rule, ok = segmentRule(tall, vertical, nil)
	if !ok || rule.y != 1 || rule.start != 2 || rule.end != 3 {
		t.Errorf("vertical rule = %+v ok=%v, want before column 1 over rows 2..3", rule, ok)
	}
}

// The two lines of a vertical double rule arrive as two segments offset from the cell
// edge; they pair into one double rule with a column of the gap's width between them.
func TestVerticalDoubleRulePairsItsLines(t *testing.T) {
	lines := []tableRule{
		{axis: "vertical", start: 0, end: 2, y: 0, thickness: 0.4, offset: 0},
		{axis: "vertical", start: 0, end: 2, y: 0, thickness: 0.4, offset: 2},
		{axis: "vertical", start: 0, end: 2, y: 1, thickness: 0.4},
	}
	body := typstTableBody(mergeRules(lines), 1, 2, nil, false, false, nil)
	if body.columnsArg != "(1.6pt, auto)" {
		t.Errorf("columns = %s, want (1.6pt, auto)", body.columnsArg)
	}
	joined := strings.Join(body.before[0], ", ")
	for _, want := range []string{
		"table.vline(x: 0, start: 0, end: 2, stroke: 0.4pt)",
		"table.vline(x: 1, start: 0, end: 2, stroke: 0.4pt)",
		"table.vline(x: 2, start: 0, end: 2, stroke: 0.4pt)",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("boundary lines missing %q in %q", want, joined)
		}
	}
}

// A breakable table's bottom double rule whose span a rowspan from above
// crosses in one column: no ending cell can carry the first line whole, so
// it stands as the bottom stroke of an inserted 0pt row (a table.hline piece
// for the covered column would print on both sides of a page break there),
// and the second line strokes the gap row. Regression: the first line
// vanished (papers4/1090's bottom doubles printed one line).
func TestBreakableBottomDoubleStrokesLastRow(t *testing.T) {
	mk := func(id string, row, col, rowspan int) *paperdoc.Cell {
		return paperdoc.CellFromMap(map[string]any{
			"id": id, "row": int64(row), "column": int64(col),
			"rowspan": int64(rowspan), "colspan": int64(1),
		})
	}
	cells := []*paperdoc.Cell{
		mk("m", 0, 0, 3), mk("a", 0, 1, 1), mk("b", 1, 1, 1), mk("c", 2, 1, 1),
	}
	rule := tableRule{axis: "horizontal", start: 0, end: 2, y: 3, thickness: 2, line: 0.4, line2: 0.8, gap: 1.2, style: "double"}
	body := typstTableBody([]tableRule{rule}, 2, 3, cells, false, true, nil)
	if got := body.cellStrokes["c"]; got != "" {
		t.Errorf("last row cell bottom stroke = %q, want none (the line takes the fallback row)", got)
	}
	if segs := body.rowStrokes[3]; len(segs) != 1 || segs[0].start != 0 || segs[0].end != 2 || segs[0].stroke != "0.4pt" || segs[0].side != "bottom" {
		t.Errorf("first line row strokes = %+v, want one bottom 0.4pt segment over 0..2 on the 0pt row", segs)
	}
	if segs := body.rowStrokes[4]; len(segs) != 1 || segs[0].stroke != "0.8pt" || segs[0].side != "bottom" {
		t.Errorf("second line row strokes = %+v, want one bottom 0.8pt segment on the gap row", segs)
	}
	for at, lines := range body.before {
		for _, line := range lines {
			if strings.Contains(line, "table.hline") {
				t.Errorf("scheme line kept a table.hline at %d: %q", at, line)
			}
		}
	}
}

// A nested tabular keeps its recorded rules but gains none: a double rule there is
// one coincident line pair, with no inserted row of its own.
func TestNestedTableGainsNoInsertedRow(t *testing.T) {
	rule := tableRule{axis: "horizontal", start: 0, end: 2, y: 1, thickness: 2.4, line: 0.4, gap: 1.6, style: "double"}
	body := typstTableBody(mergeRules([]tableRule{rule}), 2, 2, nil, true, false, nil)
	if body.rowsArg != "" || len(body.fakeRows) != 0 {
		t.Errorf("nested double rule inserted tracks: rows=%q fakes=%v", body.rowsArg, body.fakeRows)
	}
	if got := strings.Join(body.before[1], ", "); !strings.Contains(got, "table.hline(y: 1, start: 0, end: 2, stroke: 0.4pt)") {
		t.Errorf("nested lines = %q", got)
	}
}

// Two trimmed pieces meeting at one boundary (\cmidrule(lr) fragments) are
// drawn as lines of one 0pt row at the boundary, level, each set in from its
// columns' edges by its trims, as LaTeX prints them: no table.hline joins
// them and no column moves.
func TestTrimmedJunctionPiecesPrintLevel(t *testing.T) {
	left := tableRule{axis: "horizontal", start: 0, end: 1, y: 1, thickness: 0.4, side: "bottom", trimStart: 0, trimEnd: 2.4}
	right := tableRule{axis: "horizontal", start: 1, end: 2, y: 1, thickness: 0.4, side: "bottom", trimStart: 2.4}
	body := typstTableBody(mergeRules([]tableRule{left, right}), 2, 2, nil, false, false, nil)
	if body.finalCols != 2 || len(body.hFake[1]) != 1 || body.hFake[1][0] != 0 {
		t.Fatalf("finalCols = %d, hFake[1] = %v, want 2 columns and one 0pt row", body.finalCols, body.hFake[1])
	}
	if got := strings.Join(body.before[1], ", "); strings.Contains(got, "table.hline") {
		t.Errorf("boundary lines = %q, want no hline for trimmed pieces", got)
	}
	pieces := body.rowLines[1]
	if len(pieces) != 2 || pieces[0].start != 0 || pieces[0].trimEnd != 2.4 || pieces[1].start != 1 || pieces[1].trimStart != 2.4 {
		t.Fatalf("pieces = %+v, want two level pieces with their trims", pieces)
	}
	if got := pieceCell(pieces[1]); !strings.Contains(got, "dx: 2.4pt") || !strings.Contains(got, "100% - 2.4pt - 0pt") {
		t.Errorf("piece cell = %q", got)
	}
}

// An \underline's ink stops short of its cell by the cell's padding: the
// threshold follows the padding the model records (2pt \tabcolsep as well as
// the default 6pt), never a fixed 6pt.
func TestUnderlineThresholdFollowsPadding(t *testing.T) {
	layout := &tablemodel.Layout{ColumnWidths: []any{int64(3_000_000)}} // ~45.8pt wide
	for _, paddingSP := range []int64{131_072, 393_216} {               // 2pt, 6pt
		pad := float64(paddingSP) / 65536
		cell := paperdoc.CellFromMap(map[string]any{
			"id": "c", "row": int64(0), "column": int64(0), "rowspan": int64(1), "colspan": int64(1),
			"padding_sp": paddingSP,
		})
		width := 3_000_000 / 65536.0
		ink := tablemodel.RuleSegment{
			Axis: "horizontal", Side: "bottom", Start: pad / width, End: 1 - pad/width,
			ThicknessSP: int64(26_214), OffsetSP: int64(-196_608),
		}
		if _, ok := segmentRule(cell, ink, layout); ok {
			t.Errorf("padding %.0fpt: an \\underline became a rule", pad)
		}
		// A piece trimmed by less than the padding is not cell content.
		short := ink
		short.Start, short.End, short.OffsetSP = 0.5/width, 1-0.5/width, int64(0)
		if _, ok := segmentRule(cell, short, layout); !ok {
			t.Errorf("padding %.0fpt: a barely trimmed piece was dropped", pad)
		}
	}
}

// Two singles on one side whose lines stand 0.2pt apart (their offsets
// differ by 0.2pt, less than either thickness: two stacked \cmidrule of
// different weights on one boundary) are one rule to the tables model,
// which collapses rules within 0.5pt painted twice: they print as the
// single heavier line, never as a double with a negative gap.
func TestCloseSinglesCollapseToHeavierLine(t *testing.T) {
	thin := tableRule{axis: "horizontal", start: 0, end: 2, y: 1, thickness: 0.4, side: "bottom", offset: 0}
	heavy := tableRule{axis: "horizontal", start: 0, end: 2, y: 1, thickness: 0.8, side: "bottom", offset: 0.2}
	merged := mergeRules([]tableRule{thin, heavy})
	if len(merged) != 1 || merged[0].style == "double" || merged[0].thickness != 0.8 {
		t.Fatalf("merged = %+v, want one 0.8pt single", merged)
	}
	body := typstTableBody(merged, 2, 2, nil, false, false, nil)
	if body.rowsArg != "" {
		t.Errorf("rows = %q, want no inserted gap row", body.rowsArg)
	}
	joined := strings.Join(body.before[1], ", ")
	if !strings.Contains(joined, "stroke: 0.8pt") || strings.Contains(joined, "0.4pt") {
		t.Errorf("lines = %q, want only the 0.8pt line", joined)
	}
}

// A double rule whose lines differ in thickness (papers4/1090's bottom
// double: 0.4pt over 0.8pt) prints each line at its own weight: the second
// line's thickness rides on the paired rule and through the gap row's stroke.
func TestUnequalDoubleRuleKeepsBothWeights(t *testing.T) {
	thin := tableRule{axis: "horizontal", start: 0, end: 2, y: 1, thickness: 0.4, side: "bottom", offset: 0}
	heavy := tableRule{axis: "horizontal", start: 0, end: 2, y: 1, thickness: 0.8, side: "bottom", offset: 2.4}
	body := typstTableBody(mergeRules([]tableRule{thin, heavy}), 2, 2, nil, false, false, nil)
	first := strings.Join(body.before[1], ", ")
	second := strings.Join(body.before[2], ", ")
	if !strings.Contains(first, "stroke: 0.4pt") {
		t.Errorf("first line = %q, want the 0.4pt line", first)
	}
	if !strings.Contains(second, "stroke: 0.8pt") {
		t.Errorf("second line = %q, want the 0.8pt line", second)
	}
}

// One native line attached to both cells over a boundary arrives as a bottom
// double on the cell above and a top single on the cell below with the double
// line's thickness: the top single is that line again and is dropped. At a
// fragment join the top single is the next fragment's own first line and
// stands (papers2/0447's joined tables).
func TestDuplicateTopSingleDroppedOffJoin(t *testing.T) {
	double := tableRule{axis: "horizontal", start: 0, end: 1, y: 1, thickness: 2, line: 0.4, gap: 1.6, style: "double", side: "bottom"}
	dupe := tableRule{axis: "horizontal", start: 0, end: 1, y: 1, thickness: 0.4, side: "top"}
	dropped := dropDuplicateTopSingles([]tableRule{double, dupe}, map[int]bool{})
	if len(dropped) != 1 || dropped[0].style != "double" {
		t.Errorf("off-join rules = %+v, want only the double", dropped)
	}
	kept := dropDuplicateTopSingles([]tableRule{double, dupe}, map[int]bool{1: true})
	if len(kept) != 2 {
		t.Errorf("at-join rules = %+v, want the double and the fragment's own single", kept)
	}
	// A top single a different thickness from the double's line is its own line.
	other := tableRule{axis: "horizontal", start: 0, end: 1, y: 1, thickness: 0.8, side: "top"}
	if got := dropDuplicateTopSingles([]tableRule{double, other}, map[int]bool{}); len(got) != 2 {
		t.Errorf("other-thickness rules = %+v, want both kept", got)
	}
	// fragmentJoinBoundaries reads each fragment's first row, never 0.
	grid := &paperdoc.Grid{Extra: map[string]any{
		"native_fragments": []any{
			map[string]any{"rows": []any{map[string]any{"row": float64(0)}}},
			map[string]any{"rows": []any{map[string]any{"row": float64(33)}}},
		},
	}}
	joins := fragmentJoinBoundaries(grid)
	if !joins[33] || joins[0] {
		t.Errorf("joins = %v, want {33: true, 0: false}", joins)
	}
}

// A rule segment stopping well short of both edges of its cell is cell
// content (an \underline), not a table rule: it drops, while a \cline piece
// reaching the cell's edges stands.
func TestUnderlineSegmentIsNotARule(t *testing.T) {
	cell := paperdoc.CellFromMap(map[string]any{
		"id": "c", "row": int64(0), "column": int64(0), "rowspan": int64(1), "colspan": int64(1),
	})
	layout := &tablemodel.Layout{ColumnWidths: []any{int64(3_000_000)}} // ~45.8pt wide
	underline := tablemodel.RuleSegment{
		Axis: "horizontal", Side: "bottom", Start: 0.3, End: 0.6,
		ThicknessSP: int64(26_214), OffsetSP: int64(0),
	}
	if _, ok := segmentRule(cell, underline, layout); ok {
		t.Error("an \\underline segment became a table rule")
	}
	// A short word in a wide cell: the ink starts and ends past the middle
	// fractions (padding only), but it sits inside the cell, 3pt above its
	// bottom edge: still cell content, not a rule.
	wide := tablemodel.RuleSegment{
		Axis: "horizontal", Side: "bottom", Start: 0.167, End: 0.833,
		ThicknessSP: int64(26_214), OffsetSP: int64(-196_608),
	}
	if _, ok := segmentRule(cell, wide, layout); ok {
		t.Error("a wide cell's \\underline segment became a table rule")
	}
	// A trimmed \cmidrule piece stops short by as much but stands on the
	// edge: it is a rule, carrying its trims.
	trimmed := tablemodel.RuleSegment{
		Axis: "horizontal", Side: "bottom", Start: 0.13, End: 0.87,
		ThicknessSP: int64(26_214), OffsetSP: int64(13_107),
	}
	if rule, ok := segmentRule(cell, trimmed, layout); !ok || rule.trimStart < 5.5 || rule.trimEnd < 5.5 {
		t.Errorf("trimmed \\cmidrule segment = %+v ok=%v, want a rule with its trims", rule, ok)
	}
	cline := tablemodel.RuleSegment{
		Axis: "horizontal", Side: "bottom", Start: 0.0, End: 1.0,
		ThicknessSP: int64(26_214), OffsetSP: int64(0),
	}
	rule, ok := segmentRule(cell, cline, layout)
	if !ok || rule.y != 1 || rule.start != 0 || rule.end != 1 {
		t.Errorf("\\cline segment rule = %+v ok=%v, want the cell's bottom over its column", rule, ok)
	}
}

// A rule segment starting inside a spanning cell rounds to an inner column
// boundary (papers3/0719's header rule, Start 0.225 of a colspan-3 cell): its
// trim is that boundary's distance from the ink start, not the ink start's
// distance from the cell edge, or pieceCell shifts the drawn line a column.
func TestSpanningSegmentTrimFromRoundedBoundary(t *testing.T) {
	cell := paperdoc.CellFromMap(map[string]any{
		"id": "c", "row": int64(0), "column": int64(0), "rowspan": int64(1), "colspan": int64(3),
	})
	col := int64(2_000_000) // ~30.5pt a column, ~91.6pt the cell
	layout := &tablemodel.Layout{ColumnWidths: []any{col, col, col}}
	inside := tablemodel.RuleSegment{
		Axis: "horizontal", Side: "bottom", Start: 0.225, End: 1.0,
		ThicknessSP: int64(26_214), OffsetSP: int64(0),
	}
	rule, ok := segmentRule(cell, inside, layout)
	if !ok {
		t.Fatal("spanning segment dropped")
	}
	if rule.start != 1 || rule.end != 3 {
		t.Errorf("spanning segment covers columns %d..%d, want 1..3", rule.start, rule.end)
	}
	// The ink starts 0.225*91.6pt into the cell, before the column-1
	// boundary (~30.5pt): the trim clamps to the boundary, not ~20.6pt.
	if rule.trimStart != 0 {
		t.Errorf("trimStart = %v, want 0 (measured from the rounded boundary)", rule.trimStart)
	}
	if rule.trimEnd != 0 {
		t.Errorf("trimEnd = %v, want 0", rule.trimEnd)
	}
	// Ink starting past the boundary keeps the overshoot as its trim.
	past := inside
	past.Start = 0.4 // 0.4*91.6 = 36.6pt in; boundary at 30.5pt
	rule, ok = segmentRule(cell, past, layout)
	if !ok || rule.trimStart < 5.5 || rule.trimStart > 6.5 {
		t.Errorf("past-boundary segment trimStart = %v ok=%v, want ~6.1pt", rule.trimStart, ok)
	}
}

// tableBreakable: unrecorded heights keep the old freedom; a page-fitting
// table (model height small, however many rows) may not split, as a LaTeX
// tabular never does; past 350pt of row height it may.
func TestTableBreakableThresholds(t *testing.T) {
	mk := func(id string, row, rowspan, heightSP int64) *paperdoc.Cell {
		return paperdoc.CellFromMap(map[string]any{
			"id": id, "row": row, "column": int64(0), "rowspan": rowspan, "colspan": int64(1),
			"height_sp": heightSP, "depth_sp": int64(0),
		})
	}
	flat := &paperdoc.Grid{Cells: []*paperdoc.Cell{mk("a", 0, 1, 0)}}
	if !TableBreakable(flat) {
		t.Error("unrecorded heights: want breakable (the old freedom)")
	}
	it := int64(300_000) // ~4.6pt a row
	short := &paperdoc.Grid{Cells: []*paperdoc.Cell{mk("a", 0, 1, it), mk("b", 1, 1, it)}}
	if TableBreakable(short) {
		t.Error("two short rows: want unbreakable")
	}
	// 29 rows of ~4.6pt (~133pt): many rows but page-fitting, so whole.
	many := &paperdoc.Grid{}
	for row := 0; row < 29; row++ {
		many.Cells = append(many.Cells, mk("x", int64(row), 1, it))
	}
	if TableBreakable(many) {
		t.Error("29 short rows: want unbreakable (height, not row count, decides)")
	}
	// One very tall row cell: past 350pt (~22.9M sp).
	tall := &paperdoc.Grid{Cells: []*paperdoc.Cell{mk("a", 0, 1, 23_000_000)}}
	if !TableBreakable(tall) {
		t.Error("one 350pt+ row: want breakable")
	}
}

// A cell without padding has no ink margin: a rule filling it (zero trims, on the cell's edge or inside
// it) is a table rule, while an \underline that stops short of the cell by its text width still drops.
// An underline that fills a zero-padding cell exactly cannot be told from a rule (papers5/1461 table 3).
func TestZeroPaddingCellKeepsAFullWidthRule(t *testing.T) {
	layout := &tablemodel.Layout{ColumnWidths: []any{int64(3_000_000)}}
	cell := paperdoc.CellFromMap(map[string]any{
		"id": "c", "row": int64(0), "column": int64(0), "rowspan": int64(1), "colspan": int64(1), "padding_sp": int64(0),
	})
	width := 3_000_000 / 65536.0
	full := tablemodel.RuleSegment{
		Axis: "horizontal", Side: "bottom", Start: 0.0, End: 1.0, ThicknessSP: int64(32_768), OffsetSP: int64(-160_000),
	}
	if _, ok := segmentRule(cell, full, layout); !ok {
		t.Error("a full-width rule in a zero-padding cell was dropped")
	}
	ink := full
	ink.Start, ink.End = 4/width, 1-4/width
	if _, ok := segmentRule(cell, ink, layout); ok {
		t.Error("an underline under text in a zero-padding cell became a rule")
	}
}

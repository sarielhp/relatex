package typstsource

import (
	"strconv"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/tablemodel"
	"github.com/sarielhp/relatex/internal/tablemodel/tablefixture"
)

// renderGrid writes a document holding one paragraph with the grid, as a table.
func renderGrid(t *testing.T, grid map[string]any) string {
	t.Helper()
	paragraph := map[string]any{
		"id": "p1", "type": "paragraph",
		"content": []any{tablefixture.Span("g1", grid)},
	}
	document := testDocument([]map[string]any{paragraph}, nil, nil)
	output, _ := renderTest(t, document)
	return output
}

func fixtureCell(text string) tablefixture.Cell { return tablefixture.Cell{Text: text} }

// emptyGrid is a grid recording no width or height: it marks a float as holding
// a tabular (holdsTable) without adding any recorded float height.
func emptyGrid() *paperdoc.Grid {
	return &paperdoc.Grid{Extra: map[string]any{"width_sp": int64(0)}}
}

// The rules a grid records are the rules the Typst table carries: booktabs' heavy top
// and bottom rules (0.8pt) and light midrule (0.5pt), a per-row \hline (0.4pt), a full
// vertical rule and one spanning only the lower rows, each with its range.
func TestTableWritesRecordedRules(t *testing.T) {
	rows := [][]tablefixture.Cell{
		{fixtureCell("a"), fixtureCell("b"), fixtureCell("c")},
		{fixtureCell("d"), fixtureCell("e"), fixtureCell("f")},
		{fixtureCell("g"), fixtureCell("h"), fixtureCell("i")},
	}
	rules := []tablefixture.Rule{
		{At: 0, Thickness: tablefixture.Heavy},
		{At: 1, Thickness: tablefixture.Light},
		{At: 2, Thickness: tablefixture.Array},
		{At: 3, Thickness: tablefixture.Heavy},
		{Vertical: true, At: 1, Thickness: tablefixture.Array},
		{Vertical: true, At: 2, Thickness: tablefixture.Array, From: 1},
	}
	output := renderGrid(t, tablefixture.Grid(rows, rules))
	for _, want := range []string{
		"table.hline(start: 0, end: 3, stroke: 0.8pt)",
		"table.hline(y: 1, start: 0, end: 3, stroke: 0.5pt)",
		"table.hline(y: 2, start: 0, end: 3, stroke: 0.4pt)",
		"table.hline(y: 3, start: 0, end: 3, stroke: 0.8pt)",
		"table.vline(x: 1, start: 0, end: 3, stroke: 0.4pt)",
		"table.vline(x: 2, start: 1, end: 3, stroke: 0.4pt)",
	} {
		if !strings.Contains(output, want) {
			t.Errorf("missing %q in:\n%s", want, output)
		}
	}
	if strings.Contains(output, "stroke: none,\n  table.hline(),") {
		t.Errorf("the fixed top rule is still written:\n%s", output)
	}
}

// A double rule (\hline\hline) is two lines with the gap between them as an empty
// row of the gap's height. The grid is the layout's own shape for it: the row below
// lies the row gap lower, and the two lines sit at the boundary and at its far side.
func TestTableDoubleRuleGetsItsGapRow(t *testing.T) {
	rows := [][]tablefixture.Cell{
		{fixtureCell("a"), fixtureCell("b")},
		{fixtureCell("c"), fixtureCell("d")},
	}
	grid := tablefixture.Grid(rows, nil)
	fragment := grid["native_fragments"].([]any)[0].(map[string]any)
	natives := fragment["rows"].([]any)
	second := natives[1].(map[string]any)
	origin := second["origin_sp"].([]any)
	rowGap := float64(183_500)
	second["origin_sp"] = []any{origin[0], origin[1].(float64) + rowGap}
	first := natives[0].(map[string]any)
	left, top := first["origin_sp"].([]any)[0].(float64), first["origin_sp"].([]any)[1].(float64)
	line := int64(26_214)
	rule := func(y float64) map[string]any {
		return map[string]any{
			"rect_sp": []any{left, top + y, 4_000_000, line},
			"math":    false, "in_row": false,
		}
	}
	fragment["rules"] = []any{rule(700_000), rule(700_000 + rowGap - float64(line))}
	output := renderGrid(t, grid)
	// The gap between the lines is 183500 - 2*26214 sp = 2pt here.
	for _, want := range []string{
		"rows: (auto, 2pt, auto)",
		"table.hline(y: 1, start: 0, end: 2, stroke: 0.4pt)",
		"table.hline(y: 2, start: 0, end: 2, stroke: 0.4pt)",
	} {
		if !strings.Contains(output, want) {
			t.Errorf("missing %q in:\n%s", want, output)
		}
	}
}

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

// A stacked cell (\multirowcell, a nested tabular) writes its lines without the
// fixed top and bottom rules a lone table gets.
func TestNestedTabularHasNoFixedRules(t *testing.T) {
	rows := [][]tablefixture.Cell{
		{{Stacked: []string{"one", "two"}}, fixtureCell("b")},
		{fixtureCell("c"), fixtureCell("d")},
	}
	output := renderGrid(t, tablefixture.Grid(rows, nil))
	if !strings.Contains(output, "[#table( columns: 1, align: (left,), stroke: none, [one], [two], )]") {
		t.Errorf("the nested tabular gained rules of its own:\n%s", output)
	}
}

// A layout tabular whose author drew no rules prints none: a rich grid records
// every rule, so an empty rule list is the author's drawing, not missing data
// (papers3/0587's rule-less layout tables printed booktabs rules).
func TestRulelessRichGridPrintsNoRules(t *testing.T) {
	rows := [][]tablefixture.Cell{
		{fixtureCell("a"), fixtureCell("b")},
		{fixtureCell("c"), fixtureCell("d")},
	}
	output := renderGrid(t, tablefixture.Grid(rows, nil))
	if strings.Contains(output, "table.hline") || strings.Contains(output, "table.vline") {
		t.Errorf("ruleless table printed rules:\n%s", output)
	}
	if !strings.Contains(output, "[a]") || !strings.Contains(output, "[d]") {
		t.Errorf("cells missing:\n%s", output)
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
	if !tableBreakable(flat) {
		t.Error("unrecorded heights: want breakable (the old freedom)")
	}
	it := int64(300_000) // ~4.6pt a row
	short := &paperdoc.Grid{Cells: []*paperdoc.Cell{mk("a", 0, 1, it), mk("b", 1, 1, it)}}
	if tableBreakable(short) {
		t.Error("two short rows: want unbreakable")
	}
	// 29 rows of ~4.6pt (~133pt): many rows but page-fitting, so whole.
	many := &paperdoc.Grid{}
	for row := 0; row < 29; row++ {
		many.Cells = append(many.Cells, mk("x", int64(row), 1, it))
	}
	if tableBreakable(many) {
		t.Error("29 short rows: want unbreakable (height, not row count, decides)")
	}
	// One very tall row cell: past 350pt (~22.9M sp).
	tall := &paperdoc.Grid{Cells: []*paperdoc.Cell{mk("a", 0, 1, 23_000_000)}}
	if !tableBreakable(tall) {
		t.Error("one 350pt+ row: want breakable")
	}
}

// A breakable table inside a float beside a float spanning the columns is set
// whole on one page, scaled to the page height when it runs taller: a page
// break inside such a table trips Typst 0.15.1's PDF tag builder ("parent
// group", papers5/1210). Without the wide float, or outside any float, the
// table keeps its breakable form, and a page-fitting table is never scaled
// (it just draws the measure).
func TestBreakableTableScalesToPageWithAParentFloat(t *testing.T) {
	rows := [][]tablefixture.Cell{{fixtureCell("a"), fixtureCell("b")}, {fixtureCell("c"), fixtureCell("d")}}
	gmap := tablefixture.Grid(rows, nil)
	for _, c := range gmap["cells"].([]any) {
		cell := c.(map[string]any)
		cell["height_sp"] = int64(20_000_000) // ~305pt a row: past the 350pt threshold together
		cell["depth_sp"] = int64(0)
	}
	doc := testDocument([]map[string]any{{"id": "p1", "type": "paragraph",
		"content": []any{tablefixture.Span("g1", gmap)}}}, nil, nil)
	grid := paperdoc.FromMap(doc).Nodes["p1"].Content[0].Grid
	if !tableBreakable(grid) {
		t.Fatal("the fixture grid must be breakable")
	}
	page := pageSetup{width: 612, height: 792, left: 49, right: 49, top: 72, bottom: 72, columns: 2, gutter: 12}
	plain := headTestExporter(map[string]*paperdoc.Node{
		"root":    {ID: "root", Type: "document", Children: []string{"section"}},
		"section": {ID: "section", Type: "section"},
	})
	plain.page = page
	if plain.parentFloated() {
		t.Fatal("no float: parentFloated must be false")
	}
	// The exporter the table renders through: the grid's own document is the probe's;
	// table() reads only the grid and page state here.
	if rendered := plain.table(grid); strings.Contains(rendered, "#layout(") || strings.Contains(rendered, "breakable: false") {
		t.Errorf("without a parent float the table stays breakable and plain: %s", rendered)
	}
	w, h := int64(40_000_000), int64(10_000_000)
	wide := headTestExporter(map[string]*paperdoc.Node{
		"root":    {ID: "root", Type: "document", Children: []string{"section"}},
		"section": {ID: "section", Type: "section", Children: []string{"fig1"}},
		// The wide figure wraps a tabular, as papers5/1210's does, so it holds a table.
		"fig1": {ID: "fig1", Type: "figure_float", Children: []string{"fc"}},
		"fc": {ID: "fc", Type: "paragraph", Content: []*paperdoc.Span{
			{Type: "image", WidthSP: &w, HeightSP: &h}, {Grid: emptyGrid()}}},
	})
	wide.page = page
	// At the top level with no anchor block holding the grid in this hand-built page,
	// the document's wide float is no neighbour: it still breaks (for the anchored
	// far/near cases see TestTopLevelBreakableTableBreaksBesideADocumentWideFloat and
	// TestTopLevelTableBesideANearWideFloatIsSetWhole).
	if wide.parentFloated() {
		t.Fatal("an anchorless top-level table has no parent neighbour, however wide a float stands in the document")
	}
	if rendered := wide.table(grid); strings.Contains(rendered, "#layout(") || strings.Contains(rendered, "scale(") {
		t.Errorf("an anchorless top-level breakable table must not be scaled whole: %s", rendered)
	}
	// The same wide float beside the float holding the table does set it whole.
	beside := headTestExporter(map[string]*paperdoc.Node{
		"root": {ID: "root", Type: "document", Children: []string{"fig1", "tf"}},
		"fig1": wide.nodes["fig1"],
		"fc":   wide.nodes["fc"],
		"tf":   {ID: "tf", Type: "table_float", Children: []string{"tb"}},
		"tb":   {ID: "tb", Type: "paragraph", Content: []*paperdoc.Span{{Grid: grid}}},
	})
	beside.page = page
	beside.tableFloat = beside.nodes["tf"]
	if !beside.parentFloated() {
		t.Fatal("a figure wider than a column beside the table's float must float across the columns")
	}
	rendered := beside.table(grid)
	for _, want := range []string{
		"#block(breakable: false)[#layout(size => { let m = measure([",
		"]); let lim = size.height - 0.4pt; if m.height > lim { let f = lim / m.height; scale(x: f * 100%, y: f * 100%, reflow: true, [",
	} {
		if !strings.Contains(rendered, want) {
			t.Errorf("parent-float table misses %q in:\n%s", want, rendered)
		}
	}
	if strings.Contains(rendered, "scale(y:") {
		t.Errorf("a shrink must scale both axes (y-only distorts glyphs):\n%s", rendered)
	}
	if got := beside.tableScaleLimit(); got != 792-72-72 {
		t.Errorf("scale limit without a float caption = %v, want the layout height (648)", got)
	}
	// A table recorded as LaTeX broke: its rows on two pages, so it is left to break as LaTeX did.
	broke := paperdoc.FromMap(doc).Nodes["p1"].Content[0].Grid
	for index, c := range broke.Cells {
		c.Extra = map[string]any{"page": int64(3 + index/2)}
	}
	if !LatexBrokeTest(broke) {
		t.Errorf("rows on two recorded pages: latexBroke must be true")
	}
	// The float's own caption is reserved under the whole table: one line at its recorded
	// size (here the page's 10pt normalsize on LaTeX's 12pt baseline, no measured pitch),
	// and no parent float stands beside this hand-built float to add its lines.
	tall := &paperdoc.Node{ID: "t1", Type: "table_float", Children: []string{"cap", "body"}}
	stored := &exporter{tableFloat: tall, page: pageSetup{textSize: 10}, nodes: map[string]*paperdoc.Node{
		"cap":  {ID: "cap", Type: "float_caption"},
		"body": {ID: "body", Type: "paragraph"},
	}}
	if got := stored.wholeTableReserve(); got != 12 {
		t.Errorf("reserve = %v, want its own caption line (12)", got)
	}
}

// LatexBrokeTest reports whether LaTeX set a grid over more than one page: each of its cells
// records the page it printed on (page).
func LatexBrokeTest(grid *paperdoc.Grid) bool {
	first, last := int64(0), int64(0)
	for _, cell := range grid.Cells {
		page, ok := cell.Extra["page"].(int64)
		if !ok || page == 0 {
			continue
		}
		if first == 0 || page < first {
			first = page
		}
		last = max(last, page)
	}
	return first != 0 && last > first
}

// A table a whole-table layout shrinks is reported: the layout scales it only when its recorded
// height runs past the page space under its float's caption reserve, and the loss names the table
// and the ratio. A table that fits, or one set without a parent float, is not reported.
func TestScaledWholeTableIsReported(t *testing.T) {
	rows := [][]tablefixture.Cell{{fixtureCell("Regression"), fixtureCell("value")}, {fixtureCell("x"), fixtureCell("1")}}
	gmap := tablefixture.Grid(rows, nil)
	for index, c := range gmap["cells"].([]any) {
		cell := c.(map[string]any)
		cell["height_sp"] = int64(22_000_000) // ~336pt a row: ~671pt together, past the 648pt layout
		cell["depth_sp"] = int64(0)
		cell["id"] = "c" + string(rune('a'+index))
	}
	doc := testDocument([]map[string]any{{"id": "tf", "type": "float_body", "children": []any{"body"}}},
		[]map[string]any{{"id": "body", "type": "paragraph", "content": []any{tablefixture.Span("g1", gmap)}}}, nil)
	doc["nodes"].(map[string]any)["sfl"] = map[string]any{"id": "sfl", "type": "figure_float", "children": []any{"sflb"}}
	doc["nodes"].(map[string]any)["sflb"] = map[string]any{"id": "sflb", "type": "paragraph", "content": []any{
		map[string]any{"type": "image", "width_sp": int64(40_000_000), "height_sp": int64(10_000_000)}}}
	// The wide float must count as one a table can stand beside (floatOrder's table): its caption
	// head is printed across the gutter, as the caption of the float carrying the table is.
	doc["nodes"].(map[string]any)["sflc"] = map[string]any{"id": "sflc", "type": "float_caption",
		"semantics": map[string]any{"kind": "caption", "printed_head": "Figure 1"}}
	doc["nodes"].(map[string]any)["sfl"] = map[string]any{"id": "sfl", "type": "figure_float", "children": []any{"sflb", "sflc"}}
	grid := paperdoc.FromMap(doc).Nodes["body"].Content[0].Grid
	if !tableBreakable(grid) || tableModelHeight(grid) <= 600 {
		t.Fatalf("the fixture grid must be breakable and tall: %v (%d cells, heights %v)", tableModelHeight(grid), len(grid.Cells), grid.Cells[0].Extra)
	}
	page := pageSetup{width: 612, height: 792, left: 49, right: 49, top: 72, bottom: 72, columns: 2, gutter: 12, derived: true, textSize: 10}
	e := headTestExporter(map[string]*paperdoc.Node{
		"root": {ID: "root", Type: "document", Children: []string{"sfl", "tf"}},
		"sfl":  {ID: "sfl", Type: "figure_float", Children: []string{"sflb", "sflc"}},
		// The wide figure wraps a tabular (an empty grid records no height), as papers5/1210's does.
		"sflb": {ID: "sflb", Type: "paragraph", Content: []*paperdoc.Span{{Type: "image",
			WidthSP: new(int64(40_000_000)), HeightSP: new(int64(10_000_000))}, {Grid: emptyGrid()}}},
		"sflc":  {ID: "sflc", Type: "float_caption", Semantics: &paperdoc.Semantics{PrintedHead: new("Figure 1")}},
		"tf":    {ID: "tf", Type: "figure_float"},
		"caps":  {ID: "caps", Type: "float_caption"},
		"cbody": {ID: "cbody", Type: "paragraph"},
		"body":  {ID: "body", Type: "paragraph", Content: []*paperdoc.Span{{Grid: grid}}},
	})
	e.page = page
	e.page.wideHeads = "|Figure 1|"
	e.parentFloat, e.parentFloatIn = nil, ""
	e.nodes["tf"] = &paperdoc.Node{ID: "tf", Type: "table_float"}
	e.nodes["sfl"] = &paperdoc.Node{ID: "sfl", Type: "figure_float", Children: []string{"sflb", "sflc"}}
	e.tableFloat = &paperdoc.Node{ID: "tf", Type: "table_float", Children: []string{"cbody", "caps"}}
	e.tableDepth = 1
	e.tableScaleReport("body")
	if len(e.losses) != 1 {
		t.Fatalf("losses = %v, want one scaled-table report (height %v, limit %v, parent %v)", e.losses,
			tableModelHeight(grid), e.tableScaleLimit(), e.parentFloated())
	}
	loss := e.losses[0]
	for _, want := range []string{"Regression", "scaled to", "% of its recorded height"} {
		if !strings.Contains(loss.Reason, want) {
			t.Errorf("loss %q misses %q", loss.Reason, want)
		}
	}
	if loss.Node != "Regression" {
		t.Errorf("loss node = %q, want the table's words", loss.Node)
	}
	// The reserve takes the table float's caption line and the neighbouring wide float's
	// caption line (12pt each at the page's 10pt normalsize) off the 648pt layout: the
	// reported ratio is the scale limit over the recorded height.
	if got := e.tableScaleLimit(); got != 648-24 {
		t.Errorf("scale limit = %v, want the layout height under both caption lines (624)", got)
	}
	if !strings.Contains(loss.Reason, strconv.FormatFloat(rubyRound(100*e.tableScaleLimit()/tableModelHeight(grid)), 'f', -1, 64)+"%") {
		t.Errorf("loss %q does not report the ratio under the caption reserve", loss.Reason)
	}
	// A table outside a float is never scaled: only a table inside a float gets the whole-table
	// layout, and the report is made for the float's table (wholeTable requires tableDepth 1),
	// so the report made outside a float is nothing.
	e.losses = nil
	e.tableFloat = nil
	e.tableDepth = 1
	e.page = pageSetup{}
	e.parentFloat, e.parentFloatIn = nil, ""
	e.tableScaleReport("body")
	if len(e.losses) != 0 {
		t.Errorf("a table outside a float was reported: %v", e.losses)
	}
}

// gridName keeps a table's whole first-cell words: a scaled-table loss report names the
// table by them in full, never cut at an arbitrary length.
func TestGridNameKeepsTheWholeFirstCell(t *testing.T) {
	name := "Spectral Lines Detected Toward Continuum Sources in the Main Core of the Region"
	grid := &paperdoc.Grid{Cells: []*paperdoc.Cell{{Content: []*paperdoc.Span{{Type: "text", Text: new(name)}}}}}
	if got := gridName(grid); got != name {
		t.Errorf("gridName = %q, want the whole first cell %q", got, name)
	}
}

// The reserve counts each float that can share the table's pages once, at its caption's
// recorded size: a wide float holding the tabular is its own neighbour, not two.
func TestWholeTableReserveCountsEachFloatOnceAtItsRecordedSize(t *testing.T) {
	nodes := map[string]*paperdoc.Node{
		"root": {ID: "root", Type: "document", Children: []string{"w"}},
		"w":    {ID: "w", Type: "figure_float", Children: []string{"wb", "wc"}, Caption: new(int64(0))},
		// The wide float wraps a tabular, so it is a table-bearing neighbour of itself.
		"wb": {ID: "wb", Type: "paragraph", Content: []*paperdoc.Span{{Type: "image",
			WidthSP: new(int64(40_000_000)), HeightSP: new(int64(10_000_000))}, {Grid: emptyGrid()}}},
		"wc": {ID: "wc", Type: "float_caption", Semantics: &paperdoc.Semantics{PrintedHead: new("Figure 1"), Kind: new("figure")},
			Content: []*paperdoc.Span{{Type: "text", Text: new("Figure 1. Spectra."),
				Style: &paperdoc.Style{SizeSP: new(int64(589_824))}}}}, // a 9pt caption face
	}
	e := headTestExporter(nodes)
	e.page = pageSetup{width: 612, height: 792, left: 49, right: 49, top: 72, bottom: 72, columns: 2, gutter: 12, derived: true,
		textSize: 10, wideHeads: "|Figure 1|"}
	e.tableFloat = nodes["w"]
	// 9pt on the documented 6/5 baseline, counted once for the float itself.
	if got := e.wholeTableReserve(); got < 10.7 || got > 10.9 {
		t.Errorf("reserve = %v, want one 9pt caption line (~10.8)", got)
	}
}

// A wide float a page's worth of recorded float height away from a breakable table no longer
// sets that table whole: the parent reach is the table's neighbouring floats within one page
// of recorded height, not the whole document and not a count of floats.
func TestParentFloatScopeIsTheTablesNeighbours(t *testing.T) {
	intervening := 5
	wide := map[string]any{"id": "w", "type": "figure_float", "children": []any{"wi", "wc"}}
	img := map[string]any{"id": "wi", "type": "paragraph", "content": []any{map[string]any{"type": "image",
		"width_sp": int64(40_000_000), "height_sp": int64(10_000_000)}}}
	par := func(id string) map[string]any {
		return map[string]any{"id": id, "type": "paragraph", "content": []any{map[string]any{"type": "text", "text": "x"}}}
	}
	// The table float is written after the wide float and several captioned figures: out of scope.
	figures := []map[string]any{wide}
	bodies := []map[string]any{img, {"id": "wc", "type": "float_caption", "semantics": map[string]any{
		"kind": "caption", "printed_head": "Figure 1"}}}
	for at := 1; at <= intervening; at++ {
		id := "f" + strconv.Itoa(at)
		figures = append(figures, map[string]any{"id": id, "type": "figure_float", "children": []any{id + "b"}})
		bodies = append(bodies, par(id+"b"))
	}
	figures = append(figures, map[string]any{"id": "t", "type": "table_float", "children": []any{"tb"}})
	bodies = append(bodies, map[string]any{"id": "tb", "type": "paragraph",
		"content": []any{tablefixture.Span("g1", smallGrid())}})
	doc := testDocument(figures, bodies, nil)
	// A two-column page derived from layout, as the writer sets one: the wide figure (400pt)
	// is over 1.25 columns.
	parsed := paperdoc.FromMap(doc)
	e := &exporter{document: parsed, nodes: parsed.Nodes}
	// The figures' captions print heads the layout set across the gutter (wideFloatOptions'
	// wideByCaption): each figure then spans the columns too, and the neighbour relation alone
	// decides the scope.
	for at := 1; at <= intervening; at++ {
		id := "f" + strconv.Itoa(at)
		// Every figure prints its own head, so each prints a numbered float between the wide
		// one and the table; none of these heads is set across the gutter.
		head := "Figure " + strconv.Itoa(at+1)
		caption := &paperdoc.Node{ID: id + "c", Type: "float_caption",
			Semantics: &paperdoc.Semantics{PrintedHead: &head, Kind: new("figure")}}
		e.nodes[id] = &paperdoc.Node{ID: id, Type: "figure_float", Children: []string{id + "b", id + "c"}, Caption: new(int64(at))}
		e.nodes[id+"c"] = caption
	}
	// The figures' bodies carry a 300pt image (~313pt with its caption line), so each counts
	// as a table-bearing float beside the table being written (floatOrder's table) and as
	// 300pt of recorded height between the wide float and a farther table; only the wide
	// float floats across. The page's text height is 648pt (792 - 72 - 72).
	for at := 1; at <= intervening; at++ {
		id := "f" + strconv.Itoa(at)
		// An empty grid marks the body table-bearing (holdsTable) and records no height.
		e.nodes[id+"b"] = &paperdoc.Node{ID: id + "b", Type: "paragraph", Content: []*paperdoc.Span{{Type: "image",
			WidthSP: new(int64(4_000_000)), HeightSP: new(int64(19_660_800))}, {Grid: emptyGrid()}}}
	}
	e.nodes["w"] = &paperdoc.Node{ID: "w", Type: "figure_float", Children: []string{"wi", "wc"}, Caption: new(int64(0))}
	e.nodes["wi"].Content = append(e.nodes["wi"].Content, &paperdoc.Span{Grid: emptyGrid()})
	e.nodes["wc"] = &paperdoc.Node{ID: "wc", Type: "float_caption",
		Semantics: &paperdoc.Semantics{PrintedHead: new("Figure 1"), Kind: new("figure")}}
	e.page = pageSetup{width: 612, height: 792, left: 49, right: 49, top: 72, bottom: 72, columns: 2, gutter: 12, derived: true,
		wideHeads: "|Figure 1|"}
	reset := func() {
		e.parentFloat, e.parentFloatIn = nil, ""
		e.parentNeighboursCache, e.parentNeighboursIn, e.parentNeighboursSet = nil, "", false
	}
	e.tableFloat = &paperdoc.Node{ID: "t", Type: "table_float"}
	if e.parentFloated() {
		t.Errorf("a wide float %d floats and a page of recorded heights away must not set the table whole", intervening)
	}
	reset()
	e.tableFloat = &paperdoc.Node{ID: "f1", Type: "figure_float"}

	if !e.parentFloated() {
		t.Errorf("a wide float beside the float being written must set its table whole")
	}
	// A wide float one 300pt figure away still reaches: 300pt and the wide float's own
	// recorded height fit the 648pt text height.
	reset()
	e.tableFloat = &paperdoc.Node{ID: "f2", Type: "figure_float"}

	if !e.parentFloated() {
		t.Errorf("a wide float one intervening figure away must still set the table whole")
	}
	// Two intervening figures put the wide float past one page of recorded height
	// (2 x 313pt plus the wide float's own height over 648pt): outside the reach.
	reset()
	e.tableFloat = &paperdoc.Node{ID: "f3", Type: "figure_float"}

	if e.parentFloated() {
		t.Errorf("a wide float two intervening figures away must not set the table whole")
	}
}

// smallGrid: a breakable grid (a table float's body), small enough to float in a column.
func smallGrid() map[string]any {
	rows := [][]tablefixture.Cell{{fixtureCell("a"), fixtureCell("b")}, {fixtureCell("c"), fixtureCell("d")}}
	gmap := tablefixture.Grid(rows, nil)
	for _, c := range gmap["cells"].([]any) {
		cell := c.(map[string]any)
		cell["height_sp"] = int64(20_000_000)
		cell["depth_sp"] = int64(0)
	}
	gmap["width_sp"] = int64(4_000_000) // ~61pt: a column-wide table
	return gmap
}

func TestSplitParagraphCaptionKeepsItsText(t *testing.T) {
	float := map[string]any{"id": "f1", "type": "table_float", "children": []any{"f1-body", "c1"}}
	caption := map[string]any{
		"id": "c1", "type": "float_caption", "children": []any{"c1-head", "c1-text"},
		"semantics": map[string]any{"kind": "caption", "printed_head": "TABLE I"},
	}
	head := map[string]any{"id": "c1-head", "type": "paragraph", "content": []any{text("TABLE I")}}
	body := map[string]any{"id": "c1-text", "type": "paragraph", "content": []any{text("Individual techniques")}}
	table := map[string]any{"id": "f1-body", "type": "paragraph", "content": []any{text("cells")}}
	document := testDocument([]map[string]any{float}, []map[string]any{caption, head, body, table}, nil)
	output, _ := renderTest(t, document)
	if !strings.Contains(output, "caption: [Individual techniques]") {
		t.Errorf("caption text lost:\n%s", output)
	}
	if strings.Contains(output, "caption: []") {
		t.Errorf("empty caption:\n%s", output)
	}
}

// A table wider than the text width (papers5/1289's \resizebox{\linewidth}
// table, papers4/1035's Table I) is fitted to the text width: its columns keep
// the recorded proportions as fr tracks and its text takes the recorded size
// scaled by the same factor, instead of running past both margins.
func TestWideTableFitsTheTextWidth(t *testing.T) {
	rows := [][]tablefixture.Cell{
		{fixtureCell("a"), fixtureCell("b"), fixtureCell("c")},
		{fixtureCell("d"), fixtureCell("e"), fixtureCell("f")},
	}
	grid := tablefixture.Grid(rows, nil)
	// 600pt of recorded width over the 453.54pt text width, in the model's shape.
	column := int64(200 * 65536)
	grid["column_widths_sp"] = []any{column, column, column}
	grid["width_sp"] = 3 * column
	output := renderGrid(t, grid)
	for _, want := range []string{
		"#block[#set text(size: ",
		"columns: (199.25fr, 199.25fr, 199.25fr)",
	} {
		if !strings.Contains(output, want) {
			t.Errorf("fitted table missing %q:\n%s", want, output)
		}
	}
	if strings.Contains(output, "columns: 3,") {
		t.Errorf("wide table still at its natural width:\n%s", output)
	}
	// A table of the text width keeps the shape it had.
	normal := tablefixture.Grid(rows, nil)
	if out := renderGrid(t, normal); strings.Contains(out, "#block[#set text(size: ") || strings.Contains(out, "fr,") {
		t.Errorf("narrow table fitted:\n%s", out)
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

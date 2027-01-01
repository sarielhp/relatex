package typsttables

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/tablemodel"
	"github.com/sarielhp/relatex/internal/typstsource/core"
)

// headerTestGrid is a tall grid whose cells carry unique labels, so a test can
// tell which rows a table.header group holds.
func headerTestGrid(headerRows []int64, rows int, heightSP int64, ruled bool) *paperdoc.Grid {
	cells := []*paperdoc.Cell{}
	for row := range rows {
		for column := range 2 {
			cell := insetCell(row, column, 1, heightSP, 0, 393216)
			id := fmt.Sprintf("c%d_%d", row, column)
			cell.ID = &id
			cell.Content = []*paperdoc.Span{sizedSpan(fmt.Sprintf("R%dC%d", row, column), 10*65536)}
			cells = append(cells, cell)
		}
	}
	grid := insetGrid(2, cells...)
	grid.HeaderRows = headerRows
	grid.Extra["native_preamble"] = "cc"
	if ruled {
		grid.Extra["horizontal_borders"] = []any{map[string]any{
			"after_row": int64(rows), "height": int64(26214),
		}}
	}
	return grid
}

// headerBlocks returns the text of each table.header(repeat: true, ...) group.
func headerBlocks(out string) []string {
	const marker = "table.header(repeat: true,"
	blocks := []string{}
	for rest := out; ; {
		start := strings.Index(rest, marker)
		if start < 0 {
			return blocks
		}
		rest = rest[start:]
		end := strings.Index(rest, "\n  ),")
		if end < 0 {
			return blocks
		}
		blocks = append(blocks, rest[:end])
		rest = rest[end+1:]
	}
}

// A breakable top-level table repeats its header rows across page breaks. The
// header is named by the grid's actual header row indexes, not by wrapping the
// first len(header_rows) rows: non-contiguous repeated heads become separate
// header groups.
func TestBreakableTableWrapsHeaderRows(t *testing.T) {
	ctx := sizeCtx(sizeDoc())
	grid := headerTestGrid([]int64{0, 1}, 3, 12_000_000, true)
	out := Table(ctx, core.Env{}, grid)
	blocks := headerBlocks(out)
	if len(blocks) != 1 {
		t.Fatalf("header groups = %d, want 1:\n%s", len(blocks), out)
	}
	if !strings.Contains(blocks[0], "R0C0") || !strings.Contains(blocks[0], "R1C0") || strings.Contains(blocks[0], "R2C0") {
		t.Errorf("header group holds the wrong rows: %q", blocks[0])
	}
	if strings.Index(out, "table.header(repeat: true,") > strings.Index(out, "R2C0") {
		t.Errorf("body row printed before its repeated header:\n%s", out)
	}

	// Non-contiguous header rows: rows 0 and 2 are headers, row 1 is body.
	splitGrid := headerTestGrid([]int64{0, 2}, 4, 12_000_000, true)
	splitOut := Table(ctx, core.Env{}, splitGrid)
	splitBlocks := headerBlocks(splitOut)
	if len(splitBlocks) != 2 {
		t.Fatalf("non-contiguous header groups = %d, want 2:\n%s", len(splitBlocks), splitOut)
	}
	if !strings.Contains(splitBlocks[0], "R0C0") || strings.Contains(splitBlocks[0], "R1C0") ||
		!strings.Contains(splitBlocks[1], "R2C0") || strings.Contains(splitBlocks[1], "R3C0") {
		t.Errorf("non-contiguous header groups hold the wrong rows: %q", splitBlocks)
	}
}

// Headers repeat on breakable rule-less tables too.
func TestBreakablePlainTableWrapsHeaderRows(t *testing.T) {
	ctx := sizeCtx(sizeDoc())
	grid := headerTestGrid([]int64{0, 1}, 3, 12_000_000, false)
	out := Table(ctx, core.Env{}, grid)
	if len(headerBlocks(out)) != 1 {
		t.Fatalf("plain breakable table did not repeat its header:\n%s", out)
	}
}

// Headers never repeat inside a table set whole (breakable: false) or nested
// in another table.
func TestNonBreakableAndNestedTablesDoNotRepeatHeaders(t *testing.T) {
	ctx := sizeCtx(sizeDoc())
	short := headerTestGrid([]int64{0, 1}, 3, 1*65536, true)
	if out := Table(ctx, core.Env{}, short); strings.Contains(out, "table.header") {
		t.Errorf("whole unbreakable table wrapped a repeating header:\n%s", out)
	}
	nested := headerTestGrid([]int64{0, 1}, 3, 12_000_000, true)
	if out := Table(ctx, core.Env{TableDepth: 1}, nested); strings.Contains(out, "table.header") {
		t.Errorf("nested table wrapped a repeating header:\n%s", out)
	}
	// In a multi-column body Typst would also repeat the header at column
	// breaks, doubling its height; the grid already carries the page-break
	// head, so the header is not wrapped there.
	twoColumn := sizeCtx(sizeDoc())
	twoColumn.Page.Columns = 2
	if out := Table(twoColumn, core.Env{}, nested); strings.Contains(out, "table.header") {
		t.Errorf("two-column table wrapped a repeating header:\n%s", out)
	}
}

// A breakable table set whole and scaled inside a parent float is
// breakable: false: no header repeats, and every recorded stroke is multiplied
// by relatex-rule-scale (1 in the measure/else branches, 1/f in the scaled
// branch) so the uniform scale does not thin it.
func TestScaledWholeTableCompensatesStrokes(t *testing.T) {
	ctx := sizeCtx(sizeDoc())
	ctx.Page.Height, ctx.Page.Top, ctx.Page.Bottom = 792, 72, 72
	ctx.Floats = insetFloats{}
	grid := headerTestGrid([]int64{0}, 4, 12_000_000, true)
	out := Table(ctx, core.Env{}, grid)
	if len(headerBlocks(out)) != 0 || strings.Contains(out, "table.header") {
		t.Errorf("scaled whole table repeated its header:\n%s", out)
	}
	for _, want := range []string{
		"#block(breakable: false)[#layout(size => { let m = measure(block(width: size.width, [",
		"let relatex-rule-scale = 1;",
		"let relatex-rule-scale = 1 / f;",
		"0.4pt * relatex-rule-scale",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("scaled whole table misses %q:\n%s", want, out)
		}
	}

	// The same table fits the taller page: set whole without scaling and with
	// literal strokes, no scale variable and no repeat wrapper.
	ctx.Page.Height = 2000
	plainOut := Table(ctx, core.Env{}, grid)
	if strings.Contains(plainOut, "relatex-rule-scale") {
		t.Errorf("unscaled whole table used the stroke scale:\n%s", plainOut)
	}
	if !strings.Contains(plainOut, "#block(breakable: false)[#table(") || !strings.Contains(plainOut, "0.4pt") {
		t.Errorf("unscaled whole table lost its literal stroke:\n%s", plainOut)
	}
}

// A rowspan crossing an inserted hFake row widens over it: the cell's Typst
// rowspan counts the inserted track, its coverage skips that track's covered
// column, and the inserted row emits only the uncovered cells.
func TestRowspanWidensOverInsertedFakeRow(t *testing.T) {
	mk := func(id string, row, column, rowspan int) *paperdoc.Cell {
		cell := paperdoc.CellFromMap(map[string]any{
			"id": id, "row": int64(row), "column": int64(column),
			"rowspan": int64(rowspan), "colspan": int64(1),
		})
		cell.Content = []*paperdoc.Span{sizedSpan(id, 10*65536)}
		return cell
	}
	cells := []*paperdoc.Cell{
		mk("span", 0, 0, 3), mk("a", 0, 1, 1), mk("b", 1, 1, 1), mk("c", 2, 1, 1),
	}
	double := tableRule{axis: "horizontal", start: 0, end: 2, y: 1, thickness: 2, line: 0.4, line2: 0.4, gap: 1.6, style: "double"}
	body := typstTableBody(mergeRules([]tableRule{double}), 2, 3, cells, false, false, nil)
	if len(body.hFake[1]) != 1 {
		t.Fatalf("hFake[1] = %v, want one inserted double-gap row", body.hFake[1])
	}
	groups, _, maxRow := rowGroups(cells)
	coveredBy := map[int][][2]int{}
	presentCells(groups[0], 0, body, coveredBy)
	for final := 1; final <= 3; final++ {
		if len(coveredBy[final]) != 1 || coveredBy[final][0] != [2]int{0, 1} {
			t.Errorf("coveredBy[%d] = %v, want column 0 covered through the span", final, coveredBy[final])
		}
	}
	if got := fakeRowLine(body, 1, coveredBy[1]); got != "[]" {
		t.Errorf("fake row line = %q, want only the uncovered column's empty cell", got)
	}
	rows := ruledRows(sizeCtx(sizeDoc()), core.Env{}, groups, 2, maxRow, body, nil)
	joined := strings.Join(rows, "\n")
	if !strings.Contains(joined, "rowspan: 4") {
		t.Errorf("spanning cell did not widen over hFake:\n%s", joined)
	}

	// Without the inserted row the rowspan keeps its recorded width.
	plainBody := typstTableBody(nil, 2, 3, cells, false, false, nil)
	plainRows := ruledRows(sizeCtx(sizeDoc()), core.Env{}, groups, 2, maxRow, plainBody, nil)
	plainJoined := strings.Join(plainRows, "\n")
	if !strings.Contains(plainJoined, "rowspan: 3") || strings.Contains(plainJoined, "rowspan: 4") {
		t.Errorf("control table rowspan = %q, want 3:\n%s", plainJoined, plainRows)
	}
}

// TableBreakable breaks a multi-fragment native table even when its rows are
// short, and derives its height threshold from the default page geometry.
func TestTableBreakableFragmentsAndPageHeight(t *testing.T) {
	mk := func(heightSP int64) *paperdoc.Grid {
		cell := paperdoc.CellFromMap(map[string]any{
			"id": "a", "row": int64(0), "column": int64(0),
			"rowspan": int64(1), "colspan": int64(1),
			"height_sp": heightSP, "depth_sp": int64(0),
		})
		return &paperdoc.Grid{Cells: []*paperdoc.Cell{cell}}
	}
	threshold := defaultBreakableHeightPT()
	if threshold <= 0 {
		t.Fatalf("default breakable height = %v", threshold)
	}
	below := int64((threshold - 1) * 65536)
	above := int64((threshold + 1) * 65536)
	if TableBreakable(mk(below)) {
		t.Errorf("table just below %vpt was breakable", threshold)
	}
	if !TableBreakable(mk(above)) {
		t.Errorf("table just above %vpt was not breakable", threshold)
	}
	one := mk(below)
	one.Extra = map[string]any{"native_fragments": []any{map[string]any{}}}
	if TableBreakable(one) {
		t.Error("one-fragment short table was breakable")
	}
	two := mk(below)
	two.Extra = map[string]any{"native_fragments": []any{map[string]any{}, map[string]any{}}}
	if !TableBreakable(two) {
		t.Error("multi-fragment short table was not breakable")
	}
}

// spacerDoubleRow drops a bracketed row only when its cells are empty and no
// span crosses it; content in that row must not be dropped.
func TestSpacerDoubleRowRequiresEmptyRow(t *testing.T) {
	layout := &tablemodel.Layout{RowHeights: []any{int64(3 * 65536), int64(3 * 65536)}}
	rules := []tableRule{
		{axis: "horizontal", start: 0, end: 2, y: 0, thickness: 0.4},
		{axis: "horizontal", start: 0, end: 2, y: 1, thickness: 0.4},
	}
	empty := func(row, column int) *paperdoc.Cell {
		return paperdoc.CellFromMap(map[string]any{
			"id": fmt.Sprintf("c%d_%d", row, column), "row": int64(row), "column": int64(column),
			"rowspan": int64(1), "colspan": int64(1),
		})
	}
	emptyCells := []*paperdoc.Cell{empty(0, 0), empty(0, 1), empty(1, 0), empty(1, 1)}
	dropped, gap := spacerDoubleRow(rules, layout, emptyCells, nil)
	if dropped != 0 || gap <= 0 {
		t.Errorf("empty spacer row: dropped=%d gap=%v, want row 0 with a gap", dropped, gap)
	}

	filled := []*paperdoc.Cell{empty(0, 0), empty(1, 1)}
	filled[0].Content = []*paperdoc.Span{sizedSpan("keep", 10*65536)}
	if dropped, _ := spacerDoubleRow(rules, layout, filled, nil); dropped != -1 {
		t.Errorf("content-filled spacer row was dropped at %d", dropped)
	}

	spanning := []*paperdoc.Cell{multipleRowCell(0, 0), empty(1, 1)}
	if dropped, _ := spacerDoubleRow(rules, layout, spanning, nil); dropped != -1 {
		t.Errorf("row crossed by a rowspan was dropped at %d", dropped)
	}
}

// The empty row was moved up over the line above it, so the lines stand closer than its height (papers5/1210).
func TestSpacerDoubleRowReadsThePrintedPlaces(t *testing.T) {
	layout := &tablemodel.Layout{RowHeights: []any{int64(24 * 65536), int64(16 * 65536), int64(18 * 65536)}}
	rules := []tableRule{
		{axis: "horizontal", start: 0, end: 2, y: 1, thickness: 0.4, side: "bottom", offset: 0.2},
		{axis: "horizontal", start: 0, end: 2, y: 2, thickness: 0.4, side: "top", offset: -1.8},
	}
	cells := []*paperdoc.Cell{}
	for column := range 2 {
		cells = append(cells, paperdoc.CellFromMap(map[string]any{
			"id": fmt.Sprintf("c%d", column), "row": int64(1), "column": int64(column), "rowspan": int64(1), "colspan": int64(1),
		}))
	}
	if dropped, _ := spacerDoubleRow(rules, layout, cells, nil); dropped != -1 {
		t.Errorf("without places the lines are a row's height apart: dropped = %d", dropped)
	}
	places := map[int]printed{0: {row: 0, top: 68, bottom: 92}, 1: {row: 1, top: 85, bottom: 101}, 2: {row: 2, top: 95.9, bottom: 114}}
	if dropped, gap := spacerDoubleRow(rules, layout, cells, places); dropped != 1 || gap != 1.5 {
		t.Errorf("dropped = %d, gap = %v, want row 1 with 1.5pt between the lines", dropped, gap)
	}
	places[2] = printed{row: 2, top: 112, bottom: 130}
	if dropped, _ := spacerDoubleRow(rules, layout, cells, places); dropped != -1 {
		t.Errorf("lines a row apart are no double rule: dropped = %d", dropped)
	}
}

func multipleRowCell(row, column int) *paperdoc.Cell {
	return paperdoc.CellFromMap(map[string]any{
		"id": fmt.Sprintf("span%d_%d", row, column), "row": int64(row), "column": int64(column),
		"rowspan": int64(2), "colspan": int64(1),
	})
}

// Table text sizing counts Unicode code points, not UTF-8 bytes: a cell with
// non-ASCII text at one size and a short ASCII span at another keeps its
// commonest size by runes and its share below the uniform threshold.
func TestCellTextSizingCountsRunesNotBytes(t *testing.T) {
	cell := &paperdoc.Cell{Content: []*paperdoc.Span{
		sizedSpan(strings.Repeat("é", 9), 8*65536),
		sizedSpan("ab", 12*65536),
	}}
	mode, share := cellTextSP([]*paperdoc.Cell{cell})
	if mode != 8*65536 {
		t.Errorf("mode = %d, want 8pt", mode)
	}
	wantShare := 9.0 / 11.0
	if share < wantShare-0.001 || share > wantShare+0.001 || share >= minUniformShare {
		t.Errorf("share = %v, want %v (9 runes of 11, below %v)", share, wantShare, minUniformShare)
	}
	if got := reducedTableSize(sizeCtx(sizeDoc()), &paperdoc.Grid{}, []*paperdoc.Cell{cell}); got != 0 {
		t.Errorf("mixed rune share reduced the table to %v, want 0", got)
	}

	doc := &paperdoc.Document{Nodes: map[string]*paperdoc.Node{
		"p1": {Content: []*paperdoc.Span{sizedSpan(strings.Repeat("é", 5), 8*65536)}},
		"p2": {Content: []*paperdoc.Span{sizedSpan(strings.Repeat("a", 6), 10*65536)}},
	}}
	if got := recordedBodySP(sizeCtx(doc)); got != 10*65536 {
		t.Errorf("recorded body size = %d, want 10pt (6 ASCII runes beat 5 two-byte runes)", got)
	}
}

// A breakable table with a double vertical rule (|c||l|) strokes the inserted
// gap column on every real row carrying a horizontal rule across the gap, so
// header and tail rules do not break with a 1.6pt hole (20261213-t66-supertab-overflow).
// Partial rules stopping at the gap (\cline{1-1}, \cline{2-2}) leave it unstroked.
func TestBreakableDoubleVRuleStrokesGapCellOnFullRules(t *testing.T) {
	mk := func(id string, row, col int, content string) *paperdoc.Cell {
		cell := paperdoc.CellFromMap(map[string]any{
			"id": id, "row": int64(row), "column": int64(col),
			"rowspan": int64(1), "colspan": int64(1),
		})
		cell.Content = []*paperdoc.Span{sizedSpan(content, 8*65536)}
		return cell
	}
	cells := []*paperdoc.Cell{
		mk("h0", 0, 0, "Scenario"), mk("h1", 0, 1, "Attack"),
		mk("r0", 1, 0, "S01"), mk("r1", 1, 1, "Vec"),
		mk("t0", 2, 0, "S02"), mk("t1", 2, 1, "End"),
	}
	rules := []tableRule{
		{axis: "vertical", start: 0, end: 3, y: 1, thickness: 0.4, offset: 0},
		{axis: "vertical", start: 0, end: 3, y: 1, thickness: 0.4, offset: 2.0},
		{axis: "horizontal", start: 0, end: 2, y: 0, thickness: 0.4},
		{axis: "horizontal", start: 0, end: 2, y: 1, thickness: 0.4},
		{axis: "horizontal", start: 0, end: 1, y: 2, thickness: 0.4},
	}
	body := typstTableBody(rules, 2, 3, cells, false, true, nil)
	if body.vFake[1] != 1.6 {
		t.Fatalf("vFake[1] = %v, want 1.6pt", body.vFake[1])
	}
	if got := body.vFakeStrokes[[2]int{0, 1}]; got != "0.4pt" {
		t.Errorf("row 0 gap stroke = %q, want 0.4pt", got)
	}
	if got := body.vFakeStrokes[[2]int{1, 1}]; got != "" {
		t.Errorf("row 1 gap stroke = %q, want none for \\cline{1-1}", got)
	}
	groups, _, maxRow := rowGroups(cells)
	rows := strings.Join(ruledRows(sizeCtx(sizeDoc()), core.Env{}, groups, 2, maxRow, body, nil), "\n")
	if !strings.Contains(rows, "table.cell(stroke: (bottom: 0.4pt))[#set text") &&
		!strings.Contains(rows, "table.cell(stroke: (bottom: 0.4pt))[]") {
		t.Errorf("rendered row missing gap-cell bottom stroke:\n%s", rows)
	}
	if strings.Count(rows, "table.cell(stroke: (bottom: 0.4pt))[]") != 1 {
		t.Errorf("want exactly one stroked gap cell (row 0), got:\n%s", rows)
	}
}

// Two vertical single rules at the same column boundary with overlapping but
// unequal row ranges (a single | in a header over || in body rows) split and
// pair into a double rule on their overlap while keeping the single remainder
// aligned to its original side (20261218-t3-double-vrule).
func TestOverlappingVerticalSinglesPairIntoDouble(t *testing.T) {
	lines := []tableRule{
		{axis: "vertical", start: 0, end: 3, y: 1, thickness: 0.4, offset: 0, side: "right"},
		{axis: "vertical", start: 1, end: 3, y: 1, thickness: 0.4, offset: -2.0, side: "right"},
	}
	body := typstTableBody(lines, 2, 3, nil, false, false, nil)
	if body.vFake[1] != 1.6 {
		t.Fatalf("vFake[1] = %v, want 1.6pt gap column", body.vFake[1])
	}
	row0 := strings.Join(body.before[0], ", ")
	row1 := strings.Join(body.before[1], ", ")
	if !strings.Contains(row0, "table.vline(x: 2, start: 0, end: 1, stroke: 0.4pt)") {
		t.Errorf("row 0 remainder = %q, want right-aligned single at x: 2 over 0..1", row0)
	}
	for _, want := range []string{
		"table.vline(x: 1, start: 1, end: 3, stroke: 0.4pt)",
		"table.vline(x: 2, start: 1, end: 3, stroke: 0.4pt)",
	} {
		if !strings.Contains(row1, want) {
			t.Errorf("row 1 double = %q, missing %q", row1, want)
		}
	}
}

// Vertical double rules with distinct weights preserve both thicknesses on
// their two emitted table.vline strokes.
func TestVerticalDoubleRuleKeepsBothWeights(t *testing.T) {
	lines := []tableRule{
		{axis: "vertical", start: 0, end: 2, y: 1, thickness: 0.4, offset: 0},
		{axis: "vertical", start: 0, end: 2, y: 1, thickness: 0.8, offset: 2.4},
	}
	body := typstTableBody(lines, 2, 2, nil, false, false, nil)
	joined := strings.Join(body.before[0], ", ")
	if !strings.Contains(joined, "table.vline(x: 1, start: 0, end: 2, stroke: 0.4pt)") ||
		!strings.Contains(joined, "table.vline(x: 2, start: 0, end: 2, stroke: 0.8pt)") {
		t.Errorf("vertical double strokes = %q, want 0.4pt at x:1 and 0.8pt at x:2", joined)
	}
}

// Horizontal partial rules (\cline, \cmidrule) align cleanly past vFake gap
// columns: \cline{2-2} in |c||l| starts at final col 2 (not the gap at col 1),
// and full-width rules in ||c|l|| extend over both outer gap columns.
func TestHorizontalRuleSpansRespectVFakeBoundaries(t *testing.T) {
	rules := []tableRule{
		{axis: "vertical", start: 0, end: 2, y: 1, thickness: 0.4, offset: 0},
		{axis: "vertical", start: 0, end: 2, y: 1, thickness: 0.4, offset: 2.0},
		{axis: "horizontal", start: 0, end: 1, y: 1, thickness: 0.4},
		{axis: "horizontal", start: 1, end: 2, y: 2, thickness: 0.4},
	}
	body := typstTableBody(rules, 2, 2, nil, false, false, nil)
	if got := strings.Join(body.before[1], ", "); !strings.Contains(got, "start: 0, end: 1") {
		t.Errorf("\\cline{1-1} = %q, want start: 0, end: 1", got)
	}
	if got := strings.Join(body.before[2], ", "); !strings.Contains(got, "start: 2, end: 3") {
		t.Errorf("\\cline{2-2} = %q, want start: 2, end: 3 (past vFake[1])", got)
	}

	outer := []tableRule{
		{axis: "vertical", start: 0, end: 2, y: 0, thickness: 0.4, offset: 0},
		{axis: "vertical", start: 0, end: 2, y: 0, thickness: 0.4, offset: 2.0},
		{axis: "vertical", start: 0, end: 2, y: 2, thickness: 0.4, offset: 0},
		{axis: "vertical", start: 0, end: 2, y: 2, thickness: 0.4, offset: 2.0},
		{axis: "horizontal", start: 0, end: 2, y: 0, thickness: 0.4},
	}
	outerBody := typstTableBody(outer, 2, 2, nil, false, false, nil)
	if got := strings.Join(outerBody.before[0], ", "); !strings.Contains(got, "start: 0, end: 4") {
		t.Errorf("outer ||c|l|| full hline = %q, want start: 0, end: 4", got)
	}
}

// fakeRowLine shifts covered rowspan intervals over vFake columns to match
// rowColumn: a rowspan covering original col 1 in |c||l| leaves vFake[1]
// (final col 1) uncovered and skips final col 2.
func TestFakeRowLineAlignsCoveredColumnsOverVFake(t *testing.T) {
	body := &tableBody{
		origCols:  2,
		finalCols: 3,
		vFake:     map[int]float64{1: 1.6},
		rowStrokes: map[int][]strokeSeg{
			1: {{start: 0, end: 3, stroke: "0.4pt", side: "bottom"}},
		},
	}
	line := fakeRowLine(body, 1, [][2]int{{1, 2}})
	want := "table.cell(stroke: (bottom: 0.4pt))[ ], table.cell(stroke: (bottom: 0.4pt))[ ]"
	if line != want {
		t.Errorf("fakeRowLine = %q, want %q (col 0 and vFake[1] emitted, col 1 skipped)", line, want)
	}
}

// A \cline or \cmidrule inside a spanning cell whose columns have unequal
// widths snaps to cumulative layout column boundaries, not uniform column
// fractions.
func TestSpanningHorizontalRuleUsesActualColumnWidths(t *testing.T) {
	cell := paperdoc.CellFromMap(map[string]any{
		"id": "g", "row": int64(0), "column": int64(0), "rowspan": int64(1), "colspan": int64(4),
	})
	// Columns: 10pt, 10pt, 10pt, 100pt (total 130pt).
	// A \cline{2-3} covers 10..30pt (fractions 10/130..30/130 = 0.077..0.231).
	// Uniform rounding gives 0..1; cumulative widths give 1..3.
	layout := &tablemodel.Layout{ColumnWidths: []any{
		int64(10 * 65536), int64(10 * 65536), int64(10 * 65536), int64(100 * 65536),
	}}
	seg := tablemodel.RuleSegment{
		Axis: "horizontal", Side: "bottom", Start: 10.0 / 130.0, End: 30.0 / 130.0,
		ThicknessSP: int64(26_214), OffsetSP: int64(0),
	}
	rule, ok := segmentRule(cell, seg, layout)
	if !ok {
		t.Fatal("spanning \\cline dropped")
	}
	if rule.start != 1 || rule.end != 3 {
		t.Errorf("rule span = %d..%d, want 1..3 (10..30pt of 10/10/10/100pt columns)", rule.start, rule.end)
	}
	if rule.trimStart != 0 || rule.trimEnd != 0 {
		t.Errorf("rule trims = (%v, %v), want (0, 0)", rule.trimStart, rule.trimEnd)
	}
}

package typsttables

import (
	"math"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
)

// insetFloats places a table inside a parent float with page space reserved.
type insetFloats struct{}

func (insetFloats) BeginPass()                                    {}
func (insetFloats) WideFloatOptions(*paperdoc.Node) string        { return "" }
func (insetFloats) ParentFloatedIn(string, string, core.Env) bool { return true }
func (insetFloats) WholeTableReserveFor(string, core.Env) float64 { return 0 }

// insetCell is a cell recording a row height and depth, its horizontal
// padding, and a 10pt text span.
func insetCell(row, column, colspan int, heightSP, depthSP, paddingSP int64) *paperdoc.Cell {
	cell := paperdoc.CellFromMap(map[string]any{
		"id": "c", "row": int64(row), "column": int64(column),
		"rowspan": int64(1), "colspan": int64(colspan), "wrap": false,
		"width_sp":  int64(50 * 65536),
		"height_sp": heightSP, "depth_sp": depthSP, "padding_sp": paddingSP,
	})
	cell.Content = []*paperdoc.Span{sizedSpan("x", 10*65536)}
	return cell
}

// insetGrid makes a grid with the given columns, cells, and a parseable
// preamble of simple c columns (or preamble when non-empty).
func insetGrid(columns int, cells ...*paperdoc.Cell) *paperdoc.Grid {
	return insetGridPreamble(strings.Repeat("c", columns), columns, cells...)
}

func insetGridPreamble(preamble string, columns int, cells ...*paperdoc.Cell) *paperdoc.Grid {
	count := int64(columns)
	return &paperdoc.Grid{
		ColumnCount: &count, Cells: cells,
		Extra: map[string]any{
			"width_sp":        int64(100 * 65536),
			"native_preamble": preamble,
		},
	}
}

// A tall whole table (42 rows, the case 20261217-tr2-table-inset-fit shape)
// sets each cell's text to the recorded TeX strut (height 8.4pt, depth 3.6pt)
// with zero vertical inset, so its emitted row height equals each row's
// recorded model height and the whole table equals TableModelHeight.
func TestTallTableTextEdgesMatchModelHeight(t *testing.T) {
	ctx := sizeCtx(sizeDoc())
	ctx.Page.Height, ctx.Page.Top, ctx.Page.Bottom = 792, 70, 86
	ctx.Floats = insetFloats{}
	grid := insetGrid(8)
	for row := range 42 {
		for column := range 8 {
			grid.Cells = append(grid.Cells, insetCell(row, column, 1, 550500, 235932, 393216))
		}
	}
	modelHeight := TableModelHeight(grid)
	if math.Abs(modelHeight-504) > 0.01 {
		t.Fatalf("model height = %v, want 504", modelHeight)
	}
	out := Table(ctx, core.Env{TableFloat: &paperdoc.Node{}}, grid)
	geometry := tableGeometryFor(grid, grid.Cells, 8, false, nil)
	if geometry == nil || !geometry.hasDefault || !geometry.hasStrut {
		t.Fatalf("tall table got no default inset/strut (geometry %+v)", geometry)
	}
	if geometry.defaultInset.left != 6 || geometry.defaultInset.right != 6 {
		t.Errorf("padding inset = %+v, want 6/6", geometry.defaultInset)
	}
	if geometry.strutHeight != 8.4 || geometry.strutDepth != 3.6 {
		t.Errorf("strut = %v/%v, want 8.4/3.6", geometry.strutHeight, geometry.strutDepth)
	}
	rowHeight := geometry.strutHeight + geometry.strutDepth
	if diff := math.Abs(rowHeight*42 - modelHeight); diff > 0.01 {
		t.Errorf("rendered height %v != model height %v", rowHeight*42, modelHeight)
	}
	wantInset := "inset: (left: 6pt, right: 6pt, top: 0pt, bottom: 0pt),"
	if !strings.Contains(out, wantInset) {
		t.Errorf("tall table emitted no zero-vertical recorded inset %q:\n%s", wantInset, out)
	}
	wantRules := "#set text(top-edge: 8.4pt, bottom-edge: -3.6pt); #set par(leading: 0pt);"
	if !strings.Contains(out, wantRules) {
		t.Errorf("tall table emitted no recorded strut text rules %q:\n%s", wantRules, out)
	}
}

// A cell whose computed horizontal inset is all zero overrides a nonzero
// table default: emitting nothing made it inherit the table's 6pt padding.
func TestZeroInsetOverridesNonzeroDefault(t *testing.T) {
	ctx := sizeCtx(sizeDoc())
	cells := []*paperdoc.Cell{
		insetCell(0, 0, 1, 550500, 235932, 3*65536),
		insetCell(0, 1, 1, 550500, 235932, 3*65536),
		insetCell(1, 0, 1, 550500, 235932, 0),
		insetCell(1, 1, 1, 550500, 235932, 3*65536),
	}
	grid := insetGrid(2, cells...)
	geometry := tableGeometryFor(grid, cells, 2, false, nil)
	if geometry == nil {
		t.Fatal("short table got no geometry")
	}
	if geometry.defaultInset != (cellInset{left: 3, right: 3}) {
		t.Errorf("default inset = %+v, want 3/3", geometry.defaultInset)
	}
	if got := geometry.cellInsetArg(cells[0]); got != "" {
		t.Errorf("modal cell got override %q", got)
	}
	wantOverride := "(left: 0pt, right: 0pt, top: 0pt, bottom: 0pt)"
	if got := geometry.cellInsetArg(cells[2]); got != wantOverride {
		t.Errorf("zero-padded cell inset = %q, want %q", got, wantOverride)
	}
	out := Table(ctx, core.Env{}, grid)
	if !strings.Contains(out, "table.cell(inset: "+wantOverride+")") {
		t.Errorf("zero-padded cell emitted no zero override:\n%s", out)
	}
}

// A short whole table keeps its recorded horizontal padding and per-cell
// padding overrides; vertical inset is zero because cell text carries strut edges.
func TestShortTableKeepsRecordedRecordedInsetAndOverrides(t *testing.T) {
	ctx := sizeCtx(sizeDoc())
	cells := []*paperdoc.Cell{
		insetCell(0, 0, 1, 5*65536, 2*65536, 3*65536),
		insetCell(0, 1, 1, 5*65536, 2*65536, 3*65536),
		insetCell(1, 0, 1, 5*65536, 2*65536, 1*65536),
		insetCell(1, 1, 1, 5*65536, 2*65536, 3*65536),
	}
	grid := insetGrid(2, cells...)
	geometry := tableGeometryFor(grid, cells, 2, false, nil)
	if geometry == nil {
		t.Fatal("short table got no geometry")
	}
	wantDefault := cellInset{left: 3, right: 3}
	if geometry.defaultInset != wantDefault {
		t.Errorf("default inset = %+v, want %+v", geometry.defaultInset, wantDefault)
	}
	wantOverride := "(left: 1pt, right: 1pt, top: 0pt, bottom: 0pt)"
	if got := geometry.cellInsetArg(cells[2]); got != wantOverride {
		t.Errorf("narrow-padded cell inset = %q, want %q", got, wantOverride)
	}
	out := Table(ctx, core.Env{}, grid)
	if !strings.Contains(out, "inset: (left: 3pt, right: 3pt, top: 0pt, bottom: 0pt),") {
		t.Errorf("short table emitted no recorded inset:\n%s", out)
	}
	if !strings.Contains(out, "table.cell(inset: "+wantOverride+")") {
		t.Errorf("short table emitted no per-cell override:\n%s", out)
	}
}

// A table whose rows all wrap (no single-line row records the strut) has no
// declared strut: it keeps Typst's default vertical inset and emits no text
// edge rules, rather than inventing a line box from its whole-row depth.
func TestWrappedOnlyTableHasNoStrut(t *testing.T) {
	ctx := sizeCtx(sizeDoc())
	cell := insetCell(0, 0, 1, 550500, 4769870, 3*65536)
	grid := insetGridPreamble("@{}l@{}", 1, cell)
	geometry := tableGeometryFor(grid, []*paperdoc.Cell{cell}, 1, false, nil)
	if geometry == nil {
		t.Fatal("wrapped-only table got no geometry")
	}
	if geometry.hasStrut {
		t.Errorf("wrapped-only table invented a strut %.3f/%.3f", geometry.strutHeight, geometry.strutDepth)
	}
	out := Table(ctx, core.Env{}, grid)
	if strings.Contains(out, "top-edge:") {
		t.Errorf("wrapped-only table emitted text edge rules:\n%s", out)
	}
	if strings.Contains(out, "top:") {
		t.Errorf("wrapped-only table emitted full inset instead of preserving default vertical:\n%s", out)
	}
}

// A breakable top-level table uses the same recorded row model as a whole
// table: its emitted strut edges and zero vertical inset make each row its
// recorded height, and its recorded horizontal padding is emitted.
func TestBreakableTableUsesRecordedStrut(t *testing.T) {
	ctx := sizeCtx(sizeDoc())
	grid := insetGrid(8)
	for row := range 42 {
		for column := range 8 {
			grid.Cells = append(grid.Cells, insetCell(row, column, 1, 550500, 235932, 393216))
		}
	}
	geometry := tableGeometryFor(grid, grid.Cells, 8, false, nil)
	if geometry == nil {
		t.Fatal("long table got no geometry")
	}
	if !geometry.hasStrut || geometry.strutHeight != 8.4 || geometry.strutDepth != 3.6 {
		t.Errorf("long table strut = %v/%v ok=%v, want 8.4/3.6", geometry.strutHeight, geometry.strutDepth, geometry.hasStrut)
	}
	if geometry.defaultInset.left != 6 || geometry.defaultInset.right != 6 {
		t.Errorf("long-table padding inset = %+v, want 6/6", geometry.defaultInset)
	}
	out := Table(ctx, core.Env{}, grid)
	wantInset := "inset: (left: 6pt, right: 6pt, top: 0pt, bottom: 0pt),"
	if !strings.Contains(out, wantInset) {
		t.Errorf("long table emitted no recorded inset %q:\n%s", wantInset, out)
	}
	wantRules := "#set text(top-edge: 8.4pt, bottom-edge: -3.6pt); #set par(leading: 0pt);"
	if !strings.Contains(out, wantRules) {
		t.Errorf("long table emitted no recorded strut rules %q:\n%s", wantRules, out)
	}
}

// A wrapped p/X-column table with a recorded single-line row takes the table
// strut from that row and sets the wrapped cell's text edges to strut height
// and depth: its emitted row height matches the model row height (papers6/0369
// shape: 9.52pt height, 4.08pt depth, 2-line row 27.2pt = 2 * 13.6pt).
func TestWrappedColumnRowHeightMatchesModel(t *testing.T) {
	ctx := sizeCtx(sizeDoc())
	singleLine := insetCell(0, 0, 1, 623900, 267389, 393216)
	singleLine.Content = []*paperdoc.Span{sizedSpan("Conflict", 717619)}
	header := insetCell(0, 1, 1, 623900, 267389, 393216)
	header.Extra["wrap"] = true
	header.Content = []*paperdoc.Span{sizedSpan("Top 10 unigrams", 717619)}
	wrapped := insetCell(1, 0, 1, 623900, 1158679, 393216)
	wrapped.Content = []*paperdoc.Span{sizedSpan("Mali War", 717619)}
	body := insetCell(1, 1, 1, 623900, 1158679, 393216)
	body.Extra["wrap"] = true
	body.Content = []*paperdoc.Span{sizedSpan("soldier, town, attack, group", 717619)}
	cells := []*paperdoc.Cell{singleLine, header, wrapped, body}
	grid := insetGridPreamble("@{}lX@{}", 2, cells...)
	geometry := tableGeometryFor(grid, cells, 2, false, nil)
	if geometry == nil || !geometry.hasStrut {
		t.Fatalf("wrapped column table got no strut: %+v", geometry)
	}
	if geometry.strutHeight != 9.52 || geometry.strutDepth != 4.08 {
		t.Errorf("strut = %v/%v, want 9.52/4.08", geometry.strutHeight, geometry.strutDepth)
	}
	top, bottom, ok := geometry.cellTextEdges(body)
	if !ok || top != 9.52 || bottom != 4.08 {
		t.Errorf("wrapped cell edges = %v/%v ok=%v, want 9.52/4.08", top, bottom, ok)
	}
	lineBox := top + bottom
	modelRow := spPoints(623900) + spPoints(1158679)
	if diff := math.Abs(lineBox*2 - modelRow); diff > 0.001 {
		t.Errorf("emitted 2-line row %v != model row %v", lineBox*2, modelRow)
	}
	out := Table(ctx, core.Env{}, grid)
	if !strings.Contains(out, "#set text(top-edge: 9.52pt, bottom-edge: -4.08pt); #set par(leading: 0pt);") {
		t.Errorf("wrapped table emitted no strut text rules:\n%s", out)
	}
}

// A fitted table (tableFit, a \resizebox wider than the text width) scales its
// recorded padding and strut along with its text size: the emitted inset and
// line box are the printed (scaled) LaTeX lengths.
func TestFittedTableScalesInsetAndStrut(t *testing.T) {
	ctx := sizeCtx(sizeDoc())
	cells := []*paperdoc.Cell{
		insetCell(0, 0, 1, 10*65536, 4*65536, 6*65536),
		insetCell(0, 1, 1, 10*65536, 4*65536, 6*65536),
	}
	grid := insetGrid(2, cells...)
	grid.Extra["width_sp"] = int64(600 * 65536)
	fit := tableFit(ctx, core.Env{}, grid, cells, 2)
	if fit == nil {
		t.Fatal("600pt grid at the text width got no fit")
	}
	expectedScale := ctx.TextWidthPt() / geometry.SPToBP(600*65536)
	if math.Abs(fit.scale-expectedScale) > 1e-6 {
		t.Fatalf("fit scale = %v, want %v", fit.scale, expectedScale)
	}
	geometry := tableGeometryFor(grid, cells, 2, false, fit)
	if geometry == nil || !geometry.hasStrut {
		t.Fatalf("fitted table got no strut geometry: %+v", geometry)
	}
	scale := fit.scale
	if want := round2(6 * scale); geometry.defaultInset.left != want || geometry.defaultInset.right != want {
		t.Errorf("fitted inset = %+v, want %v", geometry.defaultInset, want)
	}
	top, bottom, ok := geometry.cellTextEdges(cells[0])
	if !ok || math.Abs(top-10*scale) > 0.01 || math.Abs(bottom-4*scale) > 0.01 {
		t.Errorf("fitted text edges = %v/%v ok=%v, want %v/%v", top, bottom, ok, 10*scale, 4*scale)
	}
	out := Table(ctx, core.Env{}, grid)
	for _, want := range []string{
		insetLength(round2(6 * scale)),
		"top-edge: " + insetLength(round2(10*scale)),
		"bottom-edge: -" + insetLength(round2(4*scale)),
	} {
		if !strings.Contains(out, want) {
			t.Errorf("fitted table emitted no scaled %q:\n%s", want, out)
		}
	}
}

// An empty cell (a spacer row) still carries the recorded row strut as a box:
// with zero vertical inset and no text it would otherwise have zero height and
// collapse the rules bracketing the row.
func TestEmptyCellKeepsRecordedRowHeight(t *testing.T) {
	ctx := sizeCtx(sizeDoc())
	cells := []*paperdoc.Cell{
		insetCell(0, 0, 1, 8*65536, 3*65536, 6*65536),
		insetCell(0, 1, 1, 8*65536, 3*65536, 6*65536),
	}
	for _, cell := range cells {
		cell.Content = nil
	}
	grid := insetGrid(2, cells...)
	out := Table(ctx, core.Env{}, grid)
	if !strings.Contains(out, "#box(height: 11pt)") {
		t.Errorf("empty cells emitted no recorded strut box:\n%s", out)
	}
	if strings.Contains(out, "#set text(top-edge:") {
		t.Errorf("empty cells emitted text edge rules with no text:\n%s", out)
	}
}

// An unparseable preamble must give no geometry (the old output), rather than
// geometry with guessed padding.
func TestUnparseablePreambleGivesNoGeometry(t *testing.T) {
	ctx := sizeCtx(sizeDoc())
	cells := []*paperdoc.Cell{
		insetCell(0, 0, 1, 550500, 235932, 393216),
		insetCell(0, 1, 1, 550500, 235932, 393216),
	}
	for _, preamble := range []string{"", "S[table-format=1.2", "@{}c@{"} {
		grid := insetGridPreamble(preamble, 2, cells...)
		if geometry := tableGeometryFor(grid, cells, 2, false, nil); geometry != nil {
			t.Errorf("preamble %q gave geometry %+v, want nil", preamble, geometry)
		}
		out := Table(ctx, core.Env{}, grid)
		if strings.Contains(out, "inset:") || strings.Contains(out, "top-edge:") {
			t.Errorf("preamble %q emitted geometry:\n%s", preamble, out)
		}
	}
}

// A row's cells align on one baseline: a one-line cell's top and bottom edges
// are the row's recorded height and depth (the maxima over its cells), not
// its own smaller box, so a superscript or raised box does not sit lower than
// its plain neighbour.
func TestOneLineCellsShareRowBaselineEdges(t *testing.T) {
	ctx := sizeCtx(sizeDoc())
	cells := []*paperdoc.Cell{
		insetCell(0, 0, 1, 8*65536, 3*65536, 3*65536),
		insetCell(0, 1, 1, 10*65536, 3*65536, 3*65536),
		insetCell(1, 0, 1, 8*65536, 3*65536, 3*65536),
		insetCell(1, 1, 1, 11*65536, 3*65536, 3*65536),
	}
	grid := insetGrid(2, cells...)
	geometry := tableGeometryFor(grid, cells, 2, false, nil)
	if geometry == nil {
		t.Fatal("baseline table got no geometry")
	}
	for _, c := range cells {
		top, bottom, ok := geometry.cellTextEdges(c)
		if !ok {
			t.Fatalf("cell %d/%d got no edges", ReqInt(c.Row, "row"), ReqInt(c.Column, "column"))
		}
		wantTop := 10.0
		if ReqInt(c.Row, "row") == 1 {
			wantTop = 11.0
		}
		if top != wantTop || bottom != 3 {
			t.Errorf("cell %d/%d edges = %v/%v, want %v/3", ReqInt(c.Row, "row"), ReqInt(c.Column, "column"), top, bottom, wantTop)
		}
	}
	out := Table(ctx, core.Env{}, grid)
	if !strings.Contains(out, "#set text(top-edge: 10pt, bottom-edge: -3pt)") {
		t.Errorf("row 0 emitted no shared row edges:\n%s", out)
	}
	if !strings.Contains(out, "#set text(top-edge: 11pt, bottom-edge: -3pt)") {
		t.Errorf("row 1 emitted no shared row edges:\n%s", out)
	}
}

// When most rows carry script content, the strut is still the smallest
// single-line row height/depth that repeats (TeX's \strut floor), not the
// commonest content height.
func TestTableStrutPrefersSmallestRepeatedRow(t *testing.T) {
	cells := []*paperdoc.Cell{
		insetCell(0, 0, 1, 8*65536, 3*65536, 3*65536),
		insetCell(1, 0, 1, 8*65536, 3*65536, 3*65536),
	}
	for row := 2; row < 6; row++ {
		cells = append(cells, insetCell(row, 0, 1, 10*65536, 3*65536, 3*65536))
	}
	grid := insetGrid(1, cells...)
	geometry := tableGeometryFor(grid, cells, 1, false, nil)
	if geometry == nil || !geometry.hasStrut {
		t.Fatalf("script-heavy table got no strut: %+v", geometry)
	}
	if geometry.strutHeight != 8 || geometry.strutDepth != 3 {
		t.Errorf("strut = %v/%v, want 8/3", geometry.strutHeight, geometry.strutDepth)
	}
}

// Rows never collapse: a cell with no recorded height/depth uses its row's
// metrics, an empty or placeholder cell gets a box of the row's model height,
// and a spacer row keeps its recorded height.
func TestRowsKeepRecordedHeightWithoutOwnMetrics(t *testing.T) {
	ctx := sizeCtx(sizeDoc())
	// Row 0: one cell without metrics beside a recorded sibling, plus a
	// missing-column placeholder.
	noMetrics := paperdoc.CellFromMap(map[string]any{
		"id": "c", "row": int64(0), "column": int64(0), "rowspan": int64(1), "colspan": int64(1), "wrap": false,
		"width_sp": int64(50 * 65536), "height_sp": int64(0), "depth_sp": int64(0), "padding_sp": int64(3 * 65536),
	})
	noMetrics.Content = []*paperdoc.Span{sizedSpan("a", 10*65536)}
	sibling := insetCell(0, 1, 1, 8*65536, 3*65536, 3*65536)
	// Row 1: an empty cell at the recorded row height.
	empty := insetCell(1, 0, 1, 8*65536, 3*65536, 3*65536)
	empty.Content = nil
	missing := insetCell(1, 1, 1, 8*65536, 3*65536, 3*65536)
	missing.Content = nil
	// Row 2: a spacer (\\)[2pt]) row with an empty cell recording 13pt.
	spacer := insetCell(2, 0, 1, 10*65536, 3*65536, 3*65536)
	spacer.Content = nil
	spacer2 := insetCell(2, 1, 1, 10*65536, 3*65536, 3*65536)
	spacer2.Content = nil
	cells := []*paperdoc.Cell{noMetrics, sibling, empty, missing, spacer, spacer2}
	grid := insetGrid(2, cells...)
	geometry := tableGeometryFor(grid, cells, 2, false, nil)
	if geometry == nil {
		t.Fatal("sparse table got no geometry")
	}
	top, bottom, ok := geometry.cellTextEdges(noMetrics)
	if !ok || top != 8 || bottom != 3 {
		t.Errorf("no-metrics cell edges = %v/%v ok=%v, want 8/3", top, bottom, ok)
	}
	out := Table(ctx, core.Env{}, grid)
	if !strings.Contains(out, "#box(height: 11pt)") {
		t.Errorf("empty row emitted no recorded-height box:\n%s", out)
	}
	if !strings.Contains(out, "#box(height: 13pt)") {
		t.Errorf("spacer row emitted no recorded-height box:\n%s", out)
	}
	// A missing column in a recorded row carries the row's box too.
	placeholder := insetGridPreamble("cc", 2, insetCell(0, 0, 1, 8*65536, 3*65536, 3*65536))
	out = Table(ctx, core.Env{}, placeholder)
	if !strings.Contains(out, "[#box(height: 11pt)]") {
		t.Errorf("placeholder cell emitted no recorded-height box:\n%s", out)
	}
}

// modalInset breaks equal counts toward the smaller inset.
func TestModalInsetTieBreak(t *testing.T) {
	cells := []*paperdoc.Cell{
		insetCell(0, 0, 1, 8*65536, 3*65536, 6*65536),
		insetCell(0, 1, 1, 8*65536, 3*65536, 6*65536),
		insetCell(1, 0, 1, 8*65536, 3*65536, 3*65536),
		insetCell(1, 1, 1, 8*65536, 3*65536, 3*65536),
	}
	grid := insetGrid(2, cells...)
	geometry := tableGeometryFor(grid, cells, 2, false, nil)
	if geometry == nil || geometry.defaultInset != (cellInset{left: 3, right: 3}) {
		t.Errorf("tied modal inset = %+v, want 3/3", geometry)
	}
}

// In a top-level table directly holding a nested grid (a Fitch proof) the text beside the nested grid keeps the strut;
// the row of the nested grid, whose height is its content, takes no recorded height.
func TestTableHoldingNestedGridKeepsTheStrutOfItsText(t *testing.T) {
	ctx := sizeCtx(sizeDoc())
	innerCell := insetCell(0, 0, 1, 10*65536, 4*65536, 3*65536)
	inner := insetGrid(1, innerCell)
	nested := insetCell(0, 0, 1, 80*65536, 4*65536, 3*65536)
	nested.Content = []*paperdoc.Span{{Type: "grid", Grid: inner}}
	empty := insetCell(1, 0, 1, 14*65536, 3*65536, 3*65536)
	empty.Content = nil
	textCell := insetCell(1, 1, 1, 11*65536, 3*65536, 3*65536)
	outer := insetGrid(2, nested, empty, textCell)
	out := Table(ctx, core.Env{}, outer)
	if !strings.Contains(out, "#set text(top-edge: 14pt, bottom-edge: -3pt)") {
		t.Errorf("text beside a nested grid has no strut:\n%s", out)
	}
	geom := tableGeometryFor(outer, outer.Cells, 2, false, nil)
	if geom != nil && geom.rowBox(0) != "" {
		t.Errorf("rowBox(0) on nested row = %q, want empty", geom.rowBox(0))
	}
}

// A fixed-width cell of several lines keeps the strut on each of them though its recorded depth is no larger than
// its height: an m column is centred on the baseline (papers3/0578).
func TestCentredCellOfSeveralLinesTakesTheStrut(t *testing.T) {
	cells := []*paperdoc.Cell{
		insetCell(0, 0, 1, 8*65536, 3*65536, 3*65536),
		insetCell(1, 0, 1, 30*65536, 27*65536, 3*65536),
		insetCell(2, 0, 1, 30*65536, 27*65536, 3*65536),
	}
	words := strings.Repeat("several words ", 20)
	short, long := cells[0], cells[2]
	cells[1].Content = []*paperdoc.Span{{Type: "text", Text: &words}}
	long.Content = cells[1].Content
	for _, cell := range cells {
		cell.Extra["wrap"], cell.Extra["width_sp"] = true, int64(90*65536)
	}
	grid := insetGrid(1, cells...)
	geometry := tableGeometryFor(grid, cells, 1, false, nil)
	if top, bottom, ok := geometry.cellTextEdges(long); !ok || top != 8 || bottom != 3 {
		t.Errorf("edges of the long cell = %v/%v ok=%v, want the strut 8/3", top, bottom, ok)
	}
	if cellWraps(short) {
		t.Error("a short cell was read as wrapped")
	}
}

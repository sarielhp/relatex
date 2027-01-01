package typsttables

import (
	"slices"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
)

// tableTestHost is a host with no behaviour of its own (the test calls none of its methods).
type tableTestHost struct {
	core.Renderer
}

// A ruled table's inserted gap column (a vertical double rule) stands between
// the recorded widths at its own size, as it does under tableFit.
func TestRecordedWidthsKeepInsertedGapColumns(t *testing.T) {
	grid := &paperdoc.Grid{Extra: map[string]any{
		"column_widths_sp": []any{int64(100 * 65536), int64(200 * 65536)},
		"width_sp":         int64(300 * 65536),
		"native_preamble":  "p{3cm}c",
	}}
	cells := []*paperdoc.Cell{{Extra: map[string]any{"wrap": true}}}
	cases := map[int]string{
		1: "(99.63fr, 1.6pt, 199.25fr,)",
		2: "(99.63fr, 199.25fr, 1.6pt,)",
	}
	for at, want := range cases {
		body := &tableBody{vFake: map[int]float64{at: 1.6}}
		if got := recordedWidthsArg(grid, cells, 2, body); got != want {
			t.Errorf("gap at %d: arg = %s, want %s", at, got, want)
		}
	}
}

// Without column_widths_sp the columns come from the cells' width_sp (the
// median of each column's single-column cells); a column no cell measures,
// or widths that do not total the grid's recorded width, keep auto columns.
func TestRecordedWidthsFallBackToCellWidths(t *testing.T) {
	mk := func(column, widthSP int64) *paperdoc.Cell {
		return paperdoc.CellFromMap(map[string]any{
			"id": "c", "row": int64(0), "column": column, "rowspan": int64(1), "colspan": int64(1),
			"width_sp": widthSP, "wrap": true,
		})
	}
	cells := []*paperdoc.Cell{
		mk(0, 100*65536), mk(0, 100*65536), mk(1, 50*65536),
	}
	grid := &paperdoc.Grid{Extra: map[string]any{"width_sp": int64(150 * 65536)}}
	if got := recordedWidthsArg(grid, cells, 2, nil); got != "(99.63fr, 49.81fr,)" {
		t.Errorf("cell-derived widths = %s", got)
	}
	unmeasured := &paperdoc.Grid{Extra: map[string]any{"width_sp": int64(150 * 65536)}}
	if got := recordedWidthsArg(unmeasured, cells[:2], 2, nil); got != "" {
		t.Errorf("unmeasured column arg = %q, want auto kept", got)
	}
	mismatched := &paperdoc.Grid{Extra: map[string]any{
		"column_widths_sp": []any{int64(100 * 65536), int64(50 * 65536)},
		"width_sp":         int64(300 * 65536), // the widths total half the grid
		"native_preamble":  "Xc",
	}}
	if got := recordedWidthsArg(mismatched, cells, 2, nil); got != "" {
		t.Errorf("mismatched widths arg = %q, want auto kept", got)
	}
}

// preambleWraps reads the recorded preamble: declarations and commands set
// aside, repeat counts dropped, the column types that remain decide.
func TestPreambleWraps(t *testing.T) {
	cases := []struct {
		preamble string
		want     bool
	}{
		{"|X|X|X|", true},
		{"|c|X|X|", true},
		{`>{\hsize=1.05\hsize}X|>\centering c`, true},
		{`@{} >{\raggedright\arraybackslash}p{4.5cm}l`, true},
		{"p{8em}|p{3em}", true},
		{"m{2.0cm}|m{6.0cm}", true},
		{"*{3}{p{2cm}}", true},
		{"|l|c|c|", false},
		{"@{\\extracolsep{\\fill}}llcccc", false},
		{`>{\columncolor{gray}}c`, false},
		{"*{21}{c}", false},
		{"lr@{}c@{}", false},
		{"", false},
	}
	for _, tc := range cases {
		if got := preambleWraps(tc.preamble); got != tc.want {
			t.Errorf("preambleWraps(%q) = %v, want %v", tc.preamble, got, tc.want)
		}
	}
}

// TestScaledTableSizeFollowsBody: a table recorded at 10.95pt in a 12pt
// (11.96pt) body is set at the same share of the Typst 11pt body, never larger.
func TestScaledTableSizeFollowsBody(t *testing.T) {
	body := int64(783811)
	ctx := core.New(core.DocFacts{Document: &paperdoc.Document{Nodes: map[string]*paperdoc.Node{
		"n": {Content: []*paperdoc.Span{{Type: "text", Style: &paperdoc.Style{SizeSP: &body}}}},
	}}}, tableTestHost{})
	if got := scaledTableSize(ctx, 10.95); got < 10.05 || got > 10.15 {
		t.Fatalf("scaled size %v, want about 10.11", got)
	}
	if got := scaledTableSize(ctx, 11.96); got != 11 {
		t.Fatalf("body-sized table scaled to %v, want 11", got)
	}
	if got := scaledTableSize(ctx, 14); got != 11 {
		t.Fatalf("larger table scaled to %v, want capped at 11", got)
	}
	if got := scaledTableSize(core.New(core.DocFacts{}, nil), 9); got != 9 {
		t.Fatalf("no recorded body changed the size to %v", got)
	}
}

// TestNestedTableGeometry: a nested tabular takes its recorded tabcolsep
// padding on each side the preamble's @ does not suppress, and its recorded
// fixed column widths (not fr shares); the outer grid holding it does too,
// and other top-level grids keep the existing geometry.
func TestNestedTableGeometry(t *testing.T) {
	mk := func(column int, paddingSP int64) *paperdoc.Cell {
		return paperdoc.CellFromMap(map[string]any{
			"id": "c", "row": int64(0), "column": int64(column), "rowspan": int64(1), "colspan": int64(1),
			"padding_sp": paddingSP, "wrap": true,
			"height_sp": int64(550500), "depth_sp": int64(235932),
		})
	}
	cells := []*paperdoc.Cell{mk(0, 4*65536), mk(1, 4*65536)}
	grid := &paperdoc.Grid{Extra: map[string]any{
		"column_widths_sp": []any{int64(100 * 65536), int64(200 * 65536)},
		"width_sp":         int64(300 * 65536),
		"native_preamble":  `p{2em}@{}p{3em}`,
	}}
	geometry := tableGeometryFor(grid, cells, 2, true, nil)
	if geometry == nil {
		t.Fatal("nested wrapping grid got no geometry")
	}
	for column, want := range []string{
		"(left: 4pt, right: 0pt, top: 0pt, bottom: 0pt)",
		"(left: 0pt, right: 4pt, top: 0pt, bottom: 0pt)",
	} {
		if got := geometry.cellInsetArg(cells[column]); got != want {
			t.Errorf("column %d inset = %q, want %q", column, got, want)
		}
	}
	if got := geometry.columnsArg(nil); got != "(99.63pt, 199.25pt,)" {
		t.Errorf("nested columns = %q, want recorded pt widths", got)
	}
	if top := tableGeometryFor(grid, cells, 2, false, nil); top == nil || top.widths != nil {
		t.Errorf("top-level grid with no nested table got fixed widths: %+v", top)
	}
	nested := mk(1, 6*65536)
	nested.Content = []*paperdoc.Span{{Type: "table_grid", Grid: grid}}
	if outer := tableGeometryFor(grid, []*paperdoc.Cell{mk(0, 6*65536), nested}, 2, false, nil); outer == nil || outer.widths == nil {
		t.Error("outer grid directly holding a nested grid got no fixed geometry")
	}
}

// TestSuppressedSidesPreamble: column-spec forms that repeat specs or carry
// bracket/declaration arguments; an unsure parse reports no geometry.
func TestSuppressedSidesPreamble(t *testing.T) {
	cases := []struct {
		preamble string
		columns  int
		left     []bool
		right    []bool
		ok       bool
	}{
		{"*{3}{c}", 3, []bool{false, false, false}, []bool{false, false, false}, true},
		{"l *{2}c", 3, []bool{false, false, false}, []bool{false, false, false}, true},
		{"*2c", 2, nil, nil, false},
		{"*{2}", 2, nil, nil, false},
		{"@{}c@{}", 1, []bool{true}, []bool{true}, true},
		{"S[table-format=1.2]", 1, []bool{false}, []bool{false}, true},
		{"S[table-format=1.2]S[table-format=2]", 2, []bool{false, false}, []bool{false, false}, true},
		{`>{\bfseries}l`, 1, []bool{false}, []bool{false}, true},
		{`<{\raggedright}p{2em}`, 1, []bool{false}, []bool{false}, true},
		{`!{\vrule}c`, 1, []bool{false}, []bool{false}, true},
		{`@{}p{0pt}@{}p{5em}@{}l`, 3, []bool{true, true, true}, []bool{true, true, false}, true},
		{"cc@{}cc", 2, []bool{false, false}, []bool{false, true}, true},
		{"*{x}{c}", 1, nil, nil, false},
		{"*{2}{c", 2, nil, nil, false},
		{"@{}c@{", 1, nil, nil, false},
		{"S[table-format=1.2", 1, nil, nil, false},
		{">l", 1, nil, nil, false},
		{"|C{3.5cm}|L|@{}C{1.5cm}|", 3, []bool{false, false, true}, []bool{false, true, false}, true},
		{"|C{3.5cm}|L|", 3, nil, nil, false},
		{"C{3.5cm", 1, nil, nil, false},
	}
	for _, test := range cases {
		left, right, ok := suppressedSides(test.preamble, test.columns)
		if ok != test.ok {
			t.Errorf("%q: ok = %v, want %v", test.preamble, ok, test.ok)
			continue
		}
		if !ok {
			continue
		}
		if !slices.Equal(left, test.left) || !slices.Equal(right, test.right) {
			t.Errorf("%q: left/right = %v/%v, want %v/%v", test.preamble, left, right, test.left, test.right)
		}
	}
}

// A column that prints nothing keeps its recorded width between columns as wide as their content; a table whose columns
// all print something keeps the caller's columns.
func TestBlankColumnsKeepTheirWidth(t *testing.T) {
	cell := func(column, span int64, content string) *paperdoc.Cell {
		made := paperdoc.CellFromMap(map[string]any{"id": "c", "row": int64(0), "column": column, "rowspan": int64(1), "colspan": span})
		if content != "" {
			made.Content = []*paperdoc.Span{{Type: "text", Text: &content}}
		}
		return made
	}
	grid := &paperdoc.Grid{Extra: map[string]any{"column_widths_sp": []any{int64(100 * 65536), int64(20 * 65536), int64(50 * 65536)}, "width_sp": int64(170 * 65536)}}
	head := cell(0, 3, "a head over all three")
	blank := []*paperdoc.Cell{head, cell(0, 1, "a"), cell(1, 1, ""), cell(2, 1, "b")}
	if got := blankColumnsArg(grid, blank, 3, nil); got != "(auto, 19.93pt, auto,)" {
		t.Errorf("blank column: %q", got)
	}
	if got := blankColumnsArg(grid, blank, 3, &tableBody{vFake: map[int]float64{2: 1.6}}); got != "(auto, 19.93pt, 1.6pt, auto,)" {
		t.Errorf("blank column before a double rule: %q", got)
	}
	if got := blankColumnsArg(grid, []*paperdoc.Cell{cell(0, 1, "a"), cell(1, 1, "x"), cell(2, 1, "b")}, 3, nil); got != "" {
		t.Errorf("no blank column: %q", got)
	}
	if got := blankColumnsArg(&paperdoc.Grid{Extra: map[string]any{"column_widths_sp": grid.Extra["column_widths_sp"], "width_sp": int64(90 * 65536)}}, blank, 3, nil); got != "" {
		t.Errorf("widths of another measure: %q", got)
	}
}

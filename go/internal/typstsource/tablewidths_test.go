package typstsource

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/tablemodel/tablefixture"
)

// setGridWidths puts a fixture grid at the recorded widths of a real table:
// the 6-column X table of papers3/0810 (372pt wide, in sp), a p{} table of
// papers5/1185, or plain round widths, and marks its first row wrapping.
func setGridWidths(grid map[string]any, widths []int64, preamble string) {
	listed := make([]any, len(widths))
	total := int64(0)
	for index, width := range widths {
		listed[index] = width
		total += width
	}
	grid["column_widths_sp"] = listed
	grid["width_sp"] = total
	grid["native_preamble"] = preamble
	for _, cell := range grid["cells"].([]any) {
		cell.(map[string]any)["wrap"] = true
	}
}

// A wrapping (X) table prints the recorded column widths as fr tracks,
// instead
// of auto columns: each column then wraps a cell where LaTeX's column did
// (papers3/0810's X table, widths and preamble as recorded).
func TestXTablePrintsRecordedWidths(t *testing.T) {
	rows := [][]tablefixture.Cell{
		{fixtureCell("a"), fixtureCell("b"), fixtureCell("c"), fixtureCell("d"), fixtureCell("e"), fixtureCell("f")},
		{fixtureCell("g"), fixtureCell("h"), fixtureCell("i"), fixtureCell("j"), fixtureCell("k"), fixtureCell("l")},
	}
	grid := tablefixture.Grid(rows, nil)
	setGridWidths(grid, []int64{3233056, 3206842, 3206842, 5905257, 3206842, 5620554}, "|X|X|X|X|X|X|")
	output := renderGrid(t, grid)
	want := "columns: (49.15fr, 48.75fr, 48.75fr, 89.77fr, 48.75fr, 85.44fr,)"
	if !strings.Contains(output, want) {
		t.Errorf("X table missing %q:\n%s", want, output)
	}
	// The fixture cells record a 10pt size: the table is set at it, as a
	// fitted table is, so its cells wrap at the recorded measure.
	if !strings.Contains(output, "#set text(size: 9.96pt)") {
		t.Errorf("X table not set at its recorded size:\n%s", output)
	}
}

// papers5/1185's p{8em}p{3em}... table: the preamble alone marks the wrapping
// columns when no cell records wrap.
func TestPTablePrintsRecordedWidths(t *testing.T) {
	rows := [][]tablefixture.Cell{
		{fixtureCell("a"), fixtureCell("b"), fixtureCell("c")},
		{fixtureCell("d"), fixtureCell("e"), fixtureCell("f")},
	}
	grid := tablefixture.Grid(rows, nil)
	setGridWidths(grid, []int64{4980736, 2359296, 2359296}, " | p{8em}| p{3em} |p{3em} | ")
	for _, cell := range grid["cells"].([]any) {
		cell.(map[string]any)["wrap"] = false // the preamble carries it
	}
	output := renderGrid(t, grid)
	want := "columns: (75.72fr, 35.87fr, 35.87fr,)"
	if !strings.Contains(output, want) {
		t.Errorf("p table missing %q:\n%s", want, output)
	}
}

// A natural-width table (no wrapping column) keeps its auto columns, at
// whatever widths it records: auto already sizes those columns to their
// content, and fixed widths at the LaTeX measure would wrap their long
// single-line cells at Typst's larger text size.
func TestNaturalTableKeepsAutoColumns(t *testing.T) {
	rows := [][]tablefixture.Cell{
		{fixtureCell("a"), fixtureCell("b"), fixtureCell("c")},
		{fixtureCell("d"), fixtureCell("e"), fixtureCell("f")},
	}
	grid := tablefixture.Grid(rows, nil)
	setGridWidths(grid, []int64{200 * 65536, 100 * 65536, 50 * 65536}, "|l|c|c|")
	for _, cell := range grid["cells"].([]any) {
		cell.(map[string]any)["wrap"] = false
	}
	output := renderGrid(t, grid)
	if !strings.Contains(output, "columns: 3,") || strings.Contains(output, "199.25fr") {
		t.Errorf("natural table lost its auto columns:\n%s", output)
	}
}

// A wrapping table wider than the text width keeps tableFit's fit (scaled
// text, proportional fr), not an unscaled fit to the text width.
func TestWideWrappingTableKeepsItsFit(t *testing.T) {
	rows := [][]tablefixture.Cell{
		{fixtureCell("a"), fixtureCell("b"), fixtureCell("c")},
		{fixtureCell("d"), fixtureCell("e"), fixtureCell("f")},
	}
	grid := tablefixture.Grid(rows, nil)
	setGridWidths(grid, []int64{200 * 65536, 200 * 65536, 200 * 65536}, "|X|X|X|")
	output := renderGrid(t, grid)
	for _, want := range []string{"#block[#set text(size: ", "columns: (199.25fr, 199.25fr, 199.25fr)"} {
		if !strings.Contains(output, want) {
			t.Errorf("wide wrapping table missing fit %q:\n%s", want, output)
		}
	}
	if strings.Contains(output, "columns: 3,") {
		t.Errorf("wide wrapping table kept its natural width:\n%s", output)
	}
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
	e := &exporter{document: &paperdoc.Document{Nodes: map[string]*paperdoc.Node{
		"n": {Content: []*paperdoc.Span{{Type: "text", Style: &paperdoc.Style{SizeSP: &body}}}},
	}}}
	if got := e.scaledTableSize(10.95); got < 10.05 || got > 10.15 {
		t.Fatalf("scaled size %v, want about 10.11", got)
	}
	if got := e.scaledTableSize(11.96); got != 11 {
		t.Fatalf("body-sized table scaled to %v, want 11", got)
	}
	if got := e.scaledTableSize(14); got != 11 {
		t.Fatalf("larger table scaled to %v, want capped at 11", got)
	}
	if got := (&exporter{}).scaledTableSize(9); got != 9 {
		t.Fatalf("no recorded body changed the size to %v", got)
	}
}

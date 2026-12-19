package typstsource

import (
	"strings"
	"testing"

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

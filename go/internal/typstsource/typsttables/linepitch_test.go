package typsttables

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// The baselines tell the lines of a cell of a fixed-width column, whose recorded box says nothing where LaTeX centred
// it on its lines (an m column) or where it spans rows.
func TestPrintedOnLines(t *testing.T) {
	line := func(cell float64, heights ...float64) []any {
		glyphs := make([]any, len(heights))
		for index, height := range heights {
			glyphs[index] = map[string]any{"cell": cell, "baseline_sp": []any{0.0, height * pointSP}}
		}
		return glyphs
	}
	glyphs := append(line(1, 0, 1, 10), line(2, 20, 21)...)
	glyphs = append(glyphs, line(3, 30, 36.8, 43.7)...)
	geometry := &tableGeometry{strutHeight: 7, strutDepth: 3, baselines: cellBaselines(nativeGrid(map[string]any{"glyphs": glyphs}))}
	for _, trial := range []struct {
		name          string
		source        float64
		height, depth float64
		rowspan       int64
		wrap, want    bool
	}{
		{"two lines, half above and half below", 1, 12, 8, 1, true, true},
		{"two lines over several rows", 1, 7, 3, 4, true, true},
		{"two lines of a column of no fixed width", 1, 12, 8, 1, false, false},
		{"a box of one line", 1, 7, 3, 1, true, false},
		{"one line and its index", 2, 12, 8, 1, true, false},
		{"a fraction", 3, 12, 8, 1, true, false},
	} {
		row, column := int64(0), int64(0)
		cell := &paperdoc.Cell{Row: &row, Column: &column, Rowspan: &trial.rowspan, Extra: map[string]any{
			"wrap": trial.wrap, "source_cell": trial.source, "height_sp": trial.height * pointSP, "depth_sp": trial.depth * pointSP,
		}}
		if got := geometry.printedOnLines(cell); got != trial.want {
			t.Errorf("%s: printedOnLines = %v", trial.name, got)
		}
	}
}

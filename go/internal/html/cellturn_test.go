package html

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/tablemodel/tablefixture"
)

// A heading printed upright (\rotatebox{90}) stands so on the page, in a cell as high as it is long; a level one is written as before.
func TestATurnedHeadingStandsTurned(t *testing.T) {
	grid := tablefixture.Grid([][]tablefixture.Cell{{{Text: "upright"}, {Text: "level"}}}, nil)
	fragment := asMap(listOf(grid["native_fragments"])[0])
	row := asMap(listOf(fragment["rows"])[0])
	entry := asMap(listOf(row["cells"])[0])
	fragment["glyphs"] = []any{map[string]any{"cell": entry["cell"], "size_sp": int64(655_360), "width_sp": int64(6_553_600), "baseline_sp": []any{int64(1_000_000), int64(0)},
		"transform": []any{[]any{int64(0), int64(1), int64(-1), int64(0), int64(1_000_000), int64(0)}}}}
	page := testPaper(nil, nil).richTableSpan(testSpan(tableSpan("t", grid)))
	for _, part := range []string{"position:relative;height:10rem\"><div data-join=\"turned\"", "transform:rotate(-90.00deg);transform-origin:0rem 0.75rem;line-height:1rem;white-space:nowrap"} {
		if strings.Count(page, part) != 1 {
			t.Errorf("no single %q in %s", part, page)
		}
	}
	paper := testPaper(nil, nil)
	paper.PixelTables()
	if page := paper.richTableSpan(testSpan(tableSpan("t", grid))); strings.Contains(page, "turned") {
		t.Errorf("a table of Markdown has a turned cell: %s", page)
	}
}

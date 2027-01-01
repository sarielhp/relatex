package html

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/tablemodel/tablefixture"
)

func TestPlainWords(t *testing.T) {
	for text, want := range map[string]int{"C. Moutou, E.M. Hébrard": 2, "1,2": 0, "Institute of Astronomy": 3} {
		if got := len(plainWord.FindAllString(text, -1)); got != want {
			t.Errorf("%q: %d words, want %d", text, got, want)
		}
	}
}

// namesGrid is one row of the given widths, whose first cell holds names.
func namesGrid(names string, widths ...int64) map[string]any {
	row := make([]tablefixture.Cell, len(widths))
	for index := range row {
		row[index].Text = names
	}
	grid := tablefixture.Grid([][]tablefixture.Cell{row}, nil)
	sizes, total := make([]any, len(widths)), int64(0)
	printed := listOf(asMap(listOf(asMap(listOf(grid["native_fragments"])[0])["rows"])[0])["cells"])
	for index, width := range widths {
		cell := asMap(listOf(grid["cells"])[index])
		cell["wrap"], cell["width_sp"] = false, width
		asMap(printed[index])["left"] = total
		sizes[index], total = width, total+width
	}
	grid["column_widths_sp"], grid["width_sp"] = sizes, total
	return grid
}

// Names in one column wider than the page take its width and wrap; any other table keeps the printed width.
func TestOnlyAWideListOfNamesTakesThePagesWidth(t *testing.T) {
	const wide, narrow = int64(40_000_000), int64(4_000_000)
	names := strings.Repeat("Claire Moutou, ", 4)
	picture := namesGrid(names, wide)
	first := asMap(listOf(picture["cells"])[0])
	first["content"] = append(listOf(first["content"]), map[string]any{"type": "table_grid", "id": "inner", "grid": testGrid(1, 1, nil, nil)})
	filled := namesGrid(names, wide)
	asMap(listOf(filled["cells"])[0])["fill"] = "#ffee00"
	for name, test := range map[string]struct {
		grid map[string]any
		want bool
	}{
		"wide names":         {namesGrid(names, wide), true},
		"narrow names":       {namesGrid(names, narrow), false},
		"two columns":        {namesGrid(names, wide, wide), false},
		"formulas and signs": {namesGrid("x = 1, y", wide), false},
		"a table inside":     {picture, false},
		"a filled cell":      {filled, false},
	} {
		page := testPaper(nil, nil).richTableSpan(testSpan(tableSpan("names", test.grid)))
		if got := strings.Contains(opener(page), `style="width:100%;`); got != test.want {
			t.Errorf("%s: takes the page's width: %v, want %v: %s", name, got, test.want, opener(page))
		}
		if test.want && strings.Contains(page, "nowrap") {
			t.Errorf("%s: the lines do not break: %s", name, page)
		}
	}
}

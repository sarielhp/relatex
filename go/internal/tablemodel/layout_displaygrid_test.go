package tablemodel

import (
	"slices"
	"testing"

	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/tablemodel/tablefixture"
)

// pagedGrid is a longtable of a head row, four body rows whose first column is one \multirow (c1-0) and a foot row,
// printed as fragments of the given logical rows.
func pagedGrid(pages ...[]int) map[string]any {
	text := func(value string) tablefixture.Cell { return tablefixture.Cell{Text: value} }
	grid := tablefixture.Grid([][]tablefixture.Cell{
		{text("Class"), text("Name")},
		{{Text: "First order", Rowspan: 4}, text("b1")}, {text("b2")}, {text("b3")}, {text("b4")},
		{{Text: "Continued", Colspan: 2}},
	}, nil)
	natives := listOf(listOf(grid["native_fragments"])[0].(map[string]any)["rows"])
	fragments := []any{}
	for page, rows := range pages {
		printed := []any{}
		for _, row := range rows {
			printed = append(printed, natives[row])
		}
		fragments = append(fragments, map[string]any{"page": int64(page + 1), "rows": printed, "rules": []any{}})
	}
	grid["native_fragments"] = fragments
	return grid
}

// shownRows are the display rows' cells as id@row+rowspan, with a mark for an empty one.
func shownRows(t *testing.T, grid map[string]any) [][]string {
	t.Helper()
	rows, err := testLayout(t, grid).DisplayRows()
	if err != nil {
		t.Fatal(err)
	}
	result := [][]string{}
	for _, row := range rows {
		cells := []string{}
		for _, cell := range row.Cells {
			label := cell.ID + "@" + ojson.ToS(cell.Row) + "+" + ojson.ToS(cell.Rowspan)
			if len(cell.Content) == 0 {
				label += " empty"
			}
			cells = append(cells, label)
		}
		result = append(result, cells)
	}
	return result
}

// A \multirow over body rows printed on two pages (the foot and the repeated head between them) ends at the page's
// last row on the page's grid, and an empty cell holds its rows on the next page; the document's grid keeps TeX's span.
func TestDisplayGridEndsASpanAtAPageBreak(t *testing.T) {
	grid := pagedGrid([]int{0, 1, 2, 5}, []int{0, 3, 4})
	shown, err := displayedGridRecord(grid)
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{
		{"c0-0@0+1", "c0-1@0+1"}, {"c1-0@1+2", "c1-1@1+1"}, {"c2-1@2+1"}, {"c5-0@5+1"},
		{"c0-0@0+1", "c0-1@0+1"}, {"c1-0-continued-3@3+2 empty", "c3-1@3+1"}, {"c4-1@4+1"},
	}
	got := shownRows(t, shown)
	if !slices.EqualFunc(got, want, slices.Equal) {
		t.Fatalf("display rows %v, want %v", got, want)
	}
	for _, value := range listOf(grid["cells"]) {
		if cell := value.(map[string]any); cell["id"] == "c1-0" && cell["rowspan"].(int64) != 4 {
			t.Fatalf("the document's cell changed: %v", cell)
		}
	}
}

// A table whose spans each lie in one printed run of consecutive rows is shown as the document holds it.
func TestDisplayGridKeepsASpanInOneRun(t *testing.T) {
	grid := pagedGrid([]int{0, 1, 2, 3, 4}, []int{0, 5})
	shown, err := displayedGridRecord(grid)
	if err != nil {
		t.Fatal(err)
	}
	if !sameGrid(shown, grid) {
		t.Fatal("a grid without a span across a break was rebuilt")
	}
	if got := shownRows(t, grid)[1]; !slices.Equal(got, []string{"c1-0@1+4", "c1-1@1+1"}) {
		t.Fatalf("display row 1: %v", got)
	}
}

func sameGrid(a, b map[string]any) bool {
	a["_probe"] = true
	defer delete(a, "_probe")
	return b["_probe"] == true
}

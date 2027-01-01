package htmlkit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

// A cell below a head set again belongs to that head alone (decision 131, amendment of 2026-12-27): the numbers of the second
// group are heard under "Recall", not under "Accuracy" too.
func TestCellsBelongToTheHeadTheyStandUnder(t *testing.T) {
	file, err := os.Open(filepath.Join("..", "..", "..", "test", "fixtures", "table_headers", "head_repeated_under_other_groups.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	fixture, err := canonjson.Decode(file)
	if err != nil {
		t.Fatal(err)
	}
	record, _ := fixture.(map[string]any)
	raw, _ := record["grid"].(map[string]any)
	grid, err := tablemodel.DecodeGrid(raw)
	if err != nil {
		t.Fatal(err)
	}
	table, err := tablemodel.NewTable(grid, nil)
	if err != nil {
		t.Fatal(err)
	}
	layout, err := tablemodel.NewLayout(table)
	if err != nil {
		t.Fatal(err)
	}
	display, err := table.DisplayRows()
	if err != nil {
		t.Fatal(err)
	}
	texts := map[string]string{}
	for _, cell := range table.Data.Cells {
		if len(cell.Content) > 0 {
			texts["t-"+cell.ID] = cell.Content[0].Text
		}
	}
	names := BuildTableHeaderMap("t", display, layout, nil)
	for _, want := range []struct {
		row, column int64
		heads       string
	}{{2, 1, "Accuracy, train"}, {6, 1, "Recall, train"}, {7, 3, "Time"}, {5, 2, "Recall"}} {
		for _, cell := range table.Data.Cells {
			if cell.Row != want.row || cell.Column != want.column {
				continue
			}
			var heads []string
			for _, id := range strings.Fields(names.Headers[cell.ID]) {
				if head := texts[id]; head == "Accuracy" || head == "Recall" || head == "train" || head == "test" || head == "Time" {
					heads = append(heads, head)
				}
			}
			if got := strings.Join(heads, ", "); got != want.heads {
				t.Errorf("row %d, column %d stands under %q, want %q", want.row, want.column, got, want.heads)
			}
		}
	}
}

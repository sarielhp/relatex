package tablemodel

import (
	"path/filepath"
	"testing"

	"github.com/sarielhp/relatex/internal/tablemodel/tablefixture"
)

func TestCellRecordsAreLocalToTheirGrid(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	grid := tablefixture.Grid([][]tablefixture.Cell{
		{{Text: "outer"}, {Stacked: []string{"inner"}}},
	}, nil)
	table, records, err := ReadTable(root, grid, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Both grids name their first cell c0-0. The inner one is read later.
	const id = "c0-0"
	check := func(table *Table, records *TableRecords, want string) {
		t.Helper()
		if records.RecordCell(id) != table.Rows[0][0] {
			t.Errorf("%s grid returned another grid's model for %s", want, id)
		}
		content := records.CellRecord(id)["content"].([]any)
		if got := content[0].(map[string]any)["text"]; got != want {
			t.Errorf("cell %s text = %q, want %q", id, got, want)
		}
	}
	check(table, records, "outer")
	container := records.CellRecord("c0-1")["content"].([]any)
	inner := container[0].(map[string]any)["grid"].(map[string]any)
	table, records, err = ReadTable(root, inner, nil)
	if err != nil {
		t.Fatal(err)
	}
	check(table, records, "inner")
}

// suite: unit
package pdftag

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

// A grid the page writes role="presentation" (one row of two addresses) is a Div of paragraphs; a grid of data stays a Table.
func TestALayoutGridIsNoTableOfThePDF(t *testing.T) {
	cell := func(id string, row, column int) map[string]any {
		return map[string]any{"id": id, "row": row, "column": column, "colspan": 1, "rowspan": 1, "children": []any{},
			"content": []any{map[string]any{"type": "text", "text": id}}}
	}
	build := func(rows int, cells ...map[string]any) *selem {
		data, err := json.Marshal(map[string]any{"cells": cells, "row_count": rows, "column_count": 2})
		if err != nil {
			t.Fatal(err)
		}
		grid := &tableGrid{}
		if err := json.Unmarshal(data, grid); err != nil {
			t.Fatal(err)
		}
		b := newBuilder(&document{})
		b.root = filepath.Join("..", "..", "..")
		return b.table(grid)
	}
	layout := build(1, cell("a", 0, 0), cell("b", 0, 1))
	if layout.role != "Div" || len(layout.kids) != 2 || layout.kids[0].role != "P" || layout.kids[1].leaf != "b" {
		t.Errorf("a row of two addresses: %s of %d", layout.role, len(layout.kids))
	}
	data := build(2, cell("a", 0, 0), cell("b", 0, 1), cell("c", 1, 0), cell("d", 1, 1))
	if data.role != "Table" || len(data.kids) != 2 {
		t.Errorf("two rows of two cells: %s of %d", data.role, len(data.kids))
	}
}

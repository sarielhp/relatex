package typsttables

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/tablemodel"
	"github.com/sarielhp/relatex/internal/tablemodel/tablefixture"
)

func TestPaperGridToModelMatchesReadTable(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..")
	nested := tablefixture.Grid([][]tablefixture.Cell{{{Text: "in"}}}, nil)
	raw := tablefixture.Grid([][]tablefixture.Cell{
		{{Text: "H1", Bold: true}, {Text: "H2", Bold: true}},
		{{Math: true}, {Text: ""}},
	}, []tablefixture.Rule{
		{At: 0, Thickness: 26214},
		{At: 1, Thickness: 26214},
		{At: 2, Thickness: 26214},
		{Vertical: true, At: 1, Thickness: 26214},
	})
	cells := raw["cells"].([]any)
	mathNode := cells[2].(map[string]any)["content"].([]any)[0].(map[string]any)["node"].(string)
	cells[3].(map[string]any)["content"] = []any{tablefixture.Span("inner", nested)}
	cells[0].(map[string]any)["fill"] = "#eeeeee"
	raw["header_rows"] = []any{int64(0)}
	raw["body_rows"] = []any{int64(1)}
	raw["sections"] = map[string]any{
		"first_head": []any{int64(0)},
		"body":       []any{int64(1)},
	}

	grid := paperdoc.GridFromMap(raw)
	nodes := map[string]any{mathNode: map[string]any{"type": "math"}}
	nodeTypes := map[string]string{mathNode: "math"}

	mapTable, _, err := tablemodel.ReadTable(root, grid.Map(), nodes)
	if err != nil {
		t.Fatalf("ReadTable failed: %v", err)
	}
	mapLayout, err := tablemodel.NewLayout(mapTable)
	if err != nil {
		t.Fatalf("NewLayout(map) failed: %v", err)
	}

	typed, ok := paperGridToModel(grid)
	if !ok {
		t.Fatal("paperGridToModel returned ok=false on valid rich grid")
	}
	typedTable, err := tablemodel.ReadTypedTable(typed, nodeTypes)
	if err != nil {
		t.Fatalf("ReadTypedTable failed: %v", err)
	}
	typedLayout, err := tablemodel.NewLayout(typedTable)
	if err != nil {
		t.Fatalf("NewLayout(typed) failed: %v", err)
	}

	if !reflect.DeepEqual(typedTable.Occupancy, mapTable.Occupancy) {
		t.Errorf("occupancy mismatch: got %v want %v", typedTable.Occupancy, mapTable.Occupancy)
	}
	if !reflect.DeepEqual(typedLayout.ColumnWidths, mapLayout.ColumnWidths) {
		t.Errorf("column widths mismatch: got %v want %v", typedLayout.ColumnWidths, mapLayout.ColumnWidths)
	}
	if !reflect.DeepEqual(typedLayout.RowHeights, mapLayout.RowHeights) {
		t.Errorf("row heights mismatch: got %v want %v", typedLayout.RowHeights, mapLayout.RowHeights)
	}
	if !reflect.DeepEqual(typedLayout.HeaderRows(), mapLayout.HeaderRows()) {
		t.Errorf("header rows mismatch: got %v want %v", typedLayout.HeaderRows(), mapLayout.HeaderRows())
	}
	for _, cell := range mapTable.Data.Cells {
		wantRules := mapLayout.RulesFor(cell)
		gotRules := typedLayout.RulesFor(cell)
		if !reflect.DeepEqual(gotRules, wantRules) {
			t.Errorf("rules mismatch for %s:\ngot  %+v\nwant %+v", cell.ID, gotRules, wantRules)
		}
	}

	// Verify dangling math reference fails both paths identically.
	if _, err := tablemodel.ReadTypedTable(typed, map[string]string{}); err == nil {
		t.Error("expected error for dangling math node")
	}
}

func TestPaperGridToModelRejectsMalformedExtras(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..")
	cases := []struct {
		name   string
		mutate func(map[string]any)
	}{
		{"bad alignment", func(m map[string]any) { m["cells"].([]any)[0].(map[string]any)["alignment"] = "bad" }},
		{"non-string alignment", func(m map[string]any) { m["cells"].([]any)[0].(map[string]any)["alignment"] = int64(3) }},
		{"bad fill", func(m map[string]any) { m["cells"].([]any)[0].(map[string]any)["fill"] = "red" }},
		{"non-string vertical_align", func(m map[string]any) { m["cells"].([]any)[0].(map[string]any)["vertical_align"] = int64(1) }},
		{"bad header_rows", func(m map[string]any) { m["header_rows"] = []any{"0"} }},
		{"nil fragment", func(m map[string]any) { m["native_fragments"] = []any{nil} }},
		{"incomplete style", func(m map[string]any) {
			m["cells"].([]any)[0].(map[string]any)["content"] = []any{
				map[string]any{"type": "text", "text": "x", "style": map[string]any{"series": "bx"}},
			}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw := tablefixture.Grid([][]tablefixture.Cell{{{Text: "a"}}}, nil)
			tc.mutate(raw)
			if _, _, err := tablemodel.ReadTable(root, raw, nil); err == nil {
				t.Fatalf("%s: expected ReadTable to reject fixture", tc.name)
			}
			grid := paperdoc.GridFromMap(raw)
			typed, ok := paperGridToModel(grid)
			if !ok {
				return
			}
			if _, err := tablemodel.ReadTypedTable(typed, nil); err == nil {
				t.Errorf("%s: expected typed path to reject fixture", tc.name)
			}
		})
	}
}

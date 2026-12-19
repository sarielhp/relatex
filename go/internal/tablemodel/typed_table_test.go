package tablemodel

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/sarielhp/relatex/internal/stylemodel"
	"github.com/sarielhp/relatex/internal/tablemodel/tablefixture"
)

func TestReadTypedTableMatchesReadTable(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	raw := tablefixture.Grid([][]tablefixture.Cell{
		{{Text: "H1", Bold: true}, {Text: "H2", Bold: true}},
		{{Text: "A"}, {Text: "B"}},
	}, []tablefixture.Rule{
		{At: 0, Thickness: 26214},
		{At: 1, Thickness: 26214},
		{At: 2, Thickness: 26214},
		{Vertical: true, At: 1, Thickness: 26214},
	})
	raw["header_rows"] = []any{int64(0)}
	raw["footer_rows"] = []any{}
	raw["body_rows"] = []any{int64(1)}
	raw["sections"] = map[string]any{
		"first_head": []any{int64(0)},
		"body":       []any{int64(1)},
	}

	mapTable, _, err := ReadTable(root, raw, nil)
	if err != nil {
		t.Fatalf("ReadTable failed: %v", err)
	}
	mapLayout, err := NewLayout(mapTable)
	if err != nil {
		t.Fatalf("NewLayout(map) failed: %v", err)
	}

	decoded, err := DecodeGrid(raw)
	if err != nil {
		t.Fatalf("DecodeGrid failed: %v", err)
	}
	// Clear Raw* fields to verify ReadTypedTable validates typed slices directly.
	decoded.RawHeaderRows = nil
	decoded.RawFooterRows = nil
	decoded.RawBodyRows = nil
	decoded.RawSections = nil
	for _, cell := range decoded.Cells {
		for i := range cell.Content {
			if cell.Content[i].HasStyle {
				decodedStyle, ok := stylemodel.DecodeStyle(cell.Content[i].Style.(map[string]any))
				if !ok {
					t.Fatalf("DecodeStyle failed for cell %s span %d", cell.ID, i)
				}
				cell.Content[i].HasTypedStyle = true
				cell.Content[i].TypedStyle = decodedStyle
			}
		}
	}

	typedTable, err := ReadTypedTable(decoded, nil)
	if err != nil {
		t.Fatalf("ReadTypedTable failed: %v", err)
	}
	typedLayout, err := NewLayout(typedTable)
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
}

func TestReadTypedTableRejectsInvalidGrids(t *testing.T) {
	if _, err := ReadTypedTable(nil, nil); err == nil {
		t.Error("expected error for nil grid")
	}

	baseGrid := func() *Grid {
		return &Grid{
			SchemaVersion: Version,
			RowCount:      1, HasRowCount: true,
			ColumnCount: 1, HasColumnCount: true,
			Cells: []*Cell{{
				ID: "c0", Row: 0, RowValid: true, Column: 0, ColumnValid: true,
				Rowspan: 1, RowspanValid: true, Colspan: 1, ColspanValid: true,
				Content:      []InlineSpan{{Type: "text", TypeValid: true, Text: "x", TextValid: true}},
				ContentValid: true,
			}},
		}
	}

	cases := []struct {
		name   string
		mutate func(*Grid)
	}{
		{"bad alignment", func(g *Grid) { g.Cells[0].HasAlignment, g.Cells[0].Alignment = true, "bogus" }},
		{"bad vertical_align", func(g *Grid) { g.Cells[0].HasVerticalAlign, g.Cells[0].VerticalAlign = true, "sideways" }},
		{"bad fill", func(g *Grid) { g.Cells[0].HasFill, g.Cells[0].FillValid, g.Cells[0].Fill = true, true, "#FFF" }},
		{"non-string fill", func(g *Grid) { g.Cells[0].HasFill, g.Cells[0].FillValid = true, false }},
		{"bad width_sp", func(g *Grid) { g.HasWidthSP, g.WidthSP = true, int64(0) }},
		{"bad column_widths_sp", func(g *Grid) { g.HasColumnWidthsSP, g.ColumnWidthsSP = true, []any{int64(-1)} }},
		{"bad cell height_sp", func(g *Grid) { g.Cells[0].HasHeightSP, g.Cells[0].HeightSP = true, "12" }},
		{"nil fragment", func(g *Grid) { g.NativeFragments = []*NativeFragment{{NilPlaceholder: true}} }},
		{"negative header_rows", func(g *Grid) { g.HasHeaderRows, g.HeaderRows = true, []int64{-1} }},
		{"incomplete style", func(g *Grid) {
			g.Cells[0].Content[0].HasStyle = true
			g.Cells[0].Content[0].TypedStyleInvalid = true
		}},
		{"invalid style series", func(g *Grid) {
			g.Cells[0].Content[0].HasStyle = true
			g.Cells[0].Content[0].HasTypedStyle = true
			g.Cells[0].Content[0].TypedStyle = stylemodel.Style{
				Source: "nfss-font-id", FontID: 1, FontName: "cmr10", SizeSP: 655360,
				Encoding: "OT1", Family: "cmr", Series: "invalid", Shape: "n", Generic: "serif",
			}
		}},
		{"overlap header footer", func(g *Grid) {
			g.HasHeaderRows, g.HeaderRows = true, []int64{0}
			g.HasFooterRows, g.FooterRows = true, []int64{0}
		}},
		{"section body mismatch", func(g *Grid) {
			g.HasSections = true
			g.Sections = map[string][]int64{"body": {0}}
			g.HasBodyRows = true
			g.BodyRows = []int64{}
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := baseGrid()
			tc.mutate(g)
			if _, err := ReadTypedTable(g, nil); err == nil {
				t.Errorf("%s: expected error from ReadTypedTable, got nil", tc.name)
			}
		})
	}
}

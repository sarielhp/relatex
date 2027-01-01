package typstsource

import (
	"slices"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/typstinline"
	"github.com/sarielhp/relatex/internal/typstsource/typsttables"
)

// A coloured box that its table loses, here one without the measures of its cells, is declared once, though the table is written twice.
func TestABoxLostInATableIsDeclared(t *testing.T) {
	ctx := headTestExporter(map[string]*paperdoc.Node{"root": {ID: "root", Type: "document"}}).ctx
	number := func(value int64) *int64 { return &value }
	id := "cell"
	fragment := map[string]any{
		"rows": []any{map[string]any{"row": int64(0), "origin_sp": []any{0.0, 0.0}, "height": 655360.0, "depth": 0.0,
			"cells": []any{map[string]any{"cell": int64(1), "left": 0.0, "width": 6553600.0}}}},
		"rules": []any{map[string]any{"in_row": true, "height": 524288.0, "depth": 0.0, "color": "#ffff00",
			"rect_sp": []any{65536.0, 65536.0, 1310720.0, 524288.0}}},
	}
	grid := &paperdoc.Grid{ColumnCount: number(1), RowCount: number(1), Extra: map[string]any{"width_sp": int64(6553600), "native_fragments": []any{fragment}},
		Cells: []*paperdoc.Cell{{ID: &id, Row: number(0), Column: number(0), Rowspan: number(1), Colspan: number(1),
			Extra: map[string]any{"source_cell": int64(1), "width_sp": int64(6553600)}}}}
	for range 2 {
		typstinline.Table(ctx, core.Env{TableDepth: 1}, grid)
	}
	if want := []core.Loss{{Node: "cell", Reason: typsttables.LostBox}}; !slices.Equal(ctx.Losses.All(), want) {
		t.Errorf("losses %+v, want %+v", ctx.Losses.All(), want)
	}
}

package tablefixture

import (
	"reflect"
	"testing"
)

func TestBuildGridSimpleRowsAndSpans(t *testing.T) {
	grid := BuildGrid([][]Cell{
		{{Text: "a"}, {Text: "b", Colspan: 2}},
		{{Text: "c"}, {Text: "d"}},
	}, nil)
	if grid.SchemaVersion != "table-2" || grid.RowCount != 2 || grid.ColumnCount != 3 || grid.WidthSP != 3*columnWidth {
		t.Fatalf("grid header = %+v", grid)
	}
	if !reflect.DeepEqual(grid.ColumnWidthsSP, []int64{columnWidth, columnWidth, columnWidth}) {
		t.Errorf("column widths = %v", grid.ColumnWidthsSP)
	}
	if len(grid.Cells) != 4 {
		t.Fatalf("cells = %d, want 4 (the span occupies one)", len(grid.Cells))
	}
	span := grid.Cells[1]
	if span.ID != "c0-1" || span.Colspan != 2 || span.Rowspan != 1 || span.Column != 1 || span.WidthSP != 2*columnWidth {
		t.Errorf("span cell = %+v", span)
	}
	last := grid.Cells[3]
	if last.Row != 1 || last.Column != 1 || last.SourceCell != 4 {
		t.Errorf("cell after the span = %+v", last)
	}
	fragment := grid.NativeFragments[0]
	if fragment.Page != 1 || len(fragment.Rows) != 2 {
		t.Fatalf("fragment = %+v", fragment)
	}
	if fragment.Rows[0].OriginSP != [2]float64{float64(originX), float64(top(0))} || fragment.Rows[0].Cells[1].Left != columnWidth {
		t.Errorf("row 0 = %+v", fragment.Rows[0])
	}
}

func TestBuildGridRowspanOccupancy(t *testing.T) {
	grid := BuildGrid([][]Cell{
		{{Text: "left", Rowspan: 2}, {Text: "right"}},
		{{Text: "below"}},
	}, nil)
	if grid.ColumnCount != 2 || len(grid.Cells) != 3 {
		t.Fatalf("grid = %+v", grid)
	}
	if grid.Cells[2].Row != 1 || grid.Cells[2].Column != 1 || grid.Cells[2].SourceCell != 3 {
		t.Errorf("cell under the rowspan = %+v", grid.Cells[2])
	}
	if grid.Cells[0].HeightSP != rowHeight || grid.Cells[0].DepthSP != rowDepth {
		t.Errorf("cell geometry = %+v", grid.Cells[0])
	}
}

func TestBuildGridCellContentKinds(t *testing.T) {
	grid := BuildGrid([][]Cell{{
		{Text: "plain"},
		{Text: "bold", Bold: true},
		{Math: true},
		{Stacked: []string{"one", "two"}},
		{},
	}}, nil)
	plain, bold := grid.Cells[0], grid.Cells[1]
	if len(plain.Content) != 1 || plain.Content[0].Type != "text" || plain.Content[0].Text != "plain" {
		t.Fatalf("plain content = %+v", plain.Content)
	}
	if style := bold.Content[0].Style; style == nil || style.FontName != "cmbx10" || style.Series != "bx" {
		t.Errorf("bold style = %+v", bold.Content[0].Style)
	}
	if plain.Content[0].Style.FontName != "cmr10" || plain.Content[0].Style.Series != "m" {
		t.Errorf("plain style = %+v", plain.Content[0].Style)
	}
	if math := grid.Cells[2].Content; len(math) != 1 || math[0].Type != "math" || math[0].Node != "n-fixture-0-2" {
		t.Errorf("math content = %+v", math)
	}
	stack := grid.Cells[3].Content
	if len(stack) != 1 || stack[0].Type != "table_grid" || stack[0].Grid == nil {
		t.Fatalf("stacked content = %+v", stack)
	}
	if stack[0].Node != "n-stack-0-3" || stack[0].Grid.RowCount != 2 || stack[0].Grid.ColumnCount != 1 {
		t.Errorf("nested grid = %+v", stack[0])
	}
	if len(stack[0].Grid.Cells[1].Content) != 1 || stack[0].Grid.Cells[1].Content[0].Text != "two" {
		t.Errorf("nested cell = %+v", stack[0].Grid.Cells[1])
	}
	if len(grid.Cells[4].Content) != 0 || grid.Cells[4].Role != "body" {
		t.Errorf("empty cell = %+v", grid.Cells[4])
	}
}

func TestBuildGridRolesAndRules(t *testing.T) {
	grid := BuildGrid([][]Cell{{{Text: "caption", Role: "caption"}}, {{Text: "body"}}}, []Rule{
		{At: 0, Thickness: Heavy},
		{At: 1, Thickness: Light, Below: 10},
		{Vertical: true, At: 0, Thickness: Array, From: 0, To: 2},
		{Vertical: true, At: 1, Thickness: Array, From: 1},
	})
	if grid.Cells[0].Role != "caption" || grid.Cells[1].Role != "body" {
		t.Errorf("roles = %q, %q", grid.Cells[0].Role, grid.Cells[1].Role)
	}
	rules := grid.NativeFragments[0].Rules
	if len(rules) != 4 {
		t.Fatalf("rules = %+v", rules)
	}
	if rules[0].RectY != float64(top(0)-Heavy/2) || rules[0].Width != columnWidth || rules[0].Height != Heavy {
		t.Errorf("top rule = %+v", rules[0])
	}
	if rules[1].RectY != float64(top(1)-Light/2+10) {
		t.Errorf("below rule = %+v", rules[1])
	}
	if rules[2].RectX != float64(originX-Array/2) || rules[2].Height != top(2)-top(0) {
		t.Errorf("full vertical rule = %+v", rules[2])
	}
	if rules[3].RectX != float64(originX+columnWidth-Array/2) || rules[3].Height != top(2)-top(1) {
		t.Errorf("partial vertical rule = %+v", rules[3])
	}
}

func TestBuildGridRejectsMalformedLayouts(t *testing.T) {
	for name, rows := range map[string][][]Cell{
		"past end": {{{Text: "a", Rowspan: 2}}},
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("BuildGrid accepted a malformed layout")
				}
			}()
			BuildGrid(rows, nil)
		})
	}
}

func TestGridMapMatchesTypedGrid(t *testing.T) {
	rows := [][]Cell{{{Text: "x", Bold: true}, {Math: true}}, {{Stacked: []string{"line"}}}}
	raw := Grid(rows, []Rule{{At: 1, Thickness: Light}})
	typed := BuildGrid(rows, []Rule{{At: 1, Thickness: Light}})
	if raw["schema_version"] != typed.SchemaVersion || raw["row_count"] != typed.RowCount || raw["width_sp"] != typed.WidthSP {
		t.Errorf("header = %#v", raw)
	}
	cells, ok := raw["cells"].([]any)
	if !ok || len(cells) != 3 {
		t.Fatalf("cells = %#v", raw["cells"])
	}
	first := cells[0].(map[string]any)
	if first["id"] != "c0-0" || first["source_cell"] != int64(1) || first["role"] != "body" {
		t.Errorf("first cell = %#v", first)
	}
	content := first["content"].([]any)[0].(map[string]any)
	style := content["style"].(map[string]any)
	if content["text"] != "x" || style["font_name"] != "cmbx10" || style["series"] != "bx" {
		t.Errorf("styled span = %#v", content)
	}
	math := cells[1].(map[string]any)["content"].([]any)[0].(map[string]any)
	if math["type"] != "math" || math["node"] != "n-fixture-0-1" {
		t.Errorf("math span = %#v", math)
	}
	nested := cells[2].(map[string]any)["content"].([]any)[0].(map[string]any)
	if nested["type"] != "table_grid" || nested["id"] != "n-stack-1-0" || nested["grid"].(map[string]any)["row_count"] != int64(1) {
		t.Errorf("nested span = %#v", nested)
	}
	fragments := raw["native_fragments"].([]any)
	fragment := fragments[0].(map[string]any)
	if fragment["page"] != int64(1) {
		t.Errorf("fragment = %#v", fragment)
	}
	rule := fragment["rules"].([]any)[0].(map[string]any)
	if rule["rect_sp"].([]any)[3] != Light {
		t.Errorf("rule = %#v", rule)
	}
	if span := Span("n", raw); span["type"] != "table_grid" || !reflect.DeepEqual(span["grid"], raw) {
		t.Errorf("Span = %#v", span)
	}
}

package tables

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

const classicGridJSON = `{
  "type":"table_grid","id":"t1","ext":{"rows":[]},
  "grid":{"preamble":"|l|","width_sp":20,"extension":[null,0,[],{"n":9223372036854775808,"f":1.25}],
    "rows":[
      [{"text":"A","width_sp":20,"height_sp":10,"depth_sp":0,"font_size_sp":655360,
        "borders":[{"x":0,"width":2,"height":10,"depth":0,"border_ext":[{"a":1}]},{"x":18,"width":2,"height":10,"depth":0}],
        "runs":[{"text":"A","style":{"font_id":1,"extension":[3]},"run_ext":false}],"cell_ext":null}],
      [{"text":"","width_sp":20,"height_sp":0,"depth_sp":0,"font_size_sp":655360,"borders":[],"runs":[]}],
      [{"text":"","width_sp":20,"height_sp":0,"depth_sp":0,"font_size_sp":655360,"borders":[],"runs":null}],
      [{"text":"","width_sp":20,"height_sp":0,"depth_sp":0,"font_size_sp":655360,"borders":[]}]
    ],
    "horizontal_borders":[{"after_row":1,"width":20,"height":2,"depth":0,"rule_ext":[]}]
  }
}`

const richGridJSON = `{
  "type":"table_grid","id":"rich-t7","ext":{"rows":[]},
  "grid":{"schema_version":"table-2","row_count":2,"column_count":2,"native_table":7,"width_sp":null,
    "column_widths_sp":[],"source_version":"","sections":{"body":[0,1],"repeat_head":null,"last_foot":[]},
    "body_rows":[0,1],"header_rows":null,"declared_header_rows":[],"grid_ext":[null,{},[]],
    "cells":[
      {"id":"c1","row":0,"column":0,"rowspan":2,"colspan":1,"fill":"#55aa11","wrap":false,"source_cell":0,"cell_ext":{"note":[0]},
        "content":[{"type":"text","text":"A","line_break":null,"style":{"font_id":1,"ext":[0]}},{"type":"math","occurrence":0,"ext":[]}],
        "lists":[{"entity":1,"type":"ordered_list","item":null,"items":[{"entity":2,"start":0,"end":2,"item_ext":null}],"list_ext":0}],
        "blocks":[{"type":"cell_list","range":[0,2],"caption":null,"children":[{"type":"cell_paragraph","range":[0,2],"block_ext":[]}]}]},
      {"id":"c2","row":0,"column":1,"rowspan":1,"colspan":1,"fill":null,"lists":[],"blocks":null,"content":[]},
      {"id":"c3","row":1,"column":1,"rowspan":1,"colspan":1,"content":[]}
    ],
    "native_fragments":[{"page":1,"frag_ext":{"position":[0.0]},"rows":[{"row":null,"noalign":false,"origin_sp":[0,0.25],
      "cells":[{"cell":0,"borders":[{"x":0,"width":2,"height":10,"depth":0}],"runs":{},"cell_ext":null}],"row_ext":true}],
      "glyphs":[{"cell":0,"text":"A","baseline_sp":[0,0.25],"width_sp":0,"glyph_ext":[{}]}],
      "rules":[{"rect_sp":[0.0,10.5,20,2],"rule_style":"dashed","dash_sp":3,"gap_sp":2,"color":"#444444",
        "in_row":false,"math":null,"rule_ext":{"tag":[]}}]}]
  }
}`

func parseTableRecord(t *testing.T, input string) map[string]any {
	t.Helper()
	raw, err := canonjson.Decode(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	return raw.(map[string]any)
}

func readGridSpan(t *testing.T, record map[string]any) *Span {
	t.Helper()
	span, err := DecodeGridSpan(record)
	if err != nil {
		t.Fatal(err)
	}
	return span
}

func assertTableRecord(t *testing.T, got, want any) {
	t.Helper()
	gotJSON, wantJSON := mustJSON(got), mustJSON(want)
	if gotJSON != wantJSON {
		t.Fatalf("record = %s\n   want %s", gotJSON, wantJSON)
	}
}

func TestClassicGridRecordRoundTrip(t *testing.T) {
	raw := parseTableRecord(t, classicGridJSON)
	span := readGridSpan(t, raw)
	grid := span.ClassicGrid
	if len(grid.Rows) != 4 || grid.Rows[0][0].Borders[1].X != int64(18) || grid.HorizontalBorders[0].AfterRow != int64(1) {
		t.Fatalf("classic rows or rules lost: %+v", grid)
	}
	if grid.Rows[1][0].Runs == nil || grid.Rows[2][0].Runs != nil || grid.Rows[3][0].Runs != nil {
		t.Fatal("classic runs lost their empty or absent representation")
	}
	assertTableRecord(t, SpanRecord(span), raw)
}

func TestRichGridRecordRoundTrip(t *testing.T) {
	raw := parseTableRecord(t, richGridJSON)
	span := readGridSpan(t, raw)
	grid := span.Grid
	first := grid.Cells[0]
	if first.Rowspan != 2 || first.Fill != "#55aa11" || len(first.Content) != 2 ||
		len(first.Lists) != 1 || len(first.Blocks[0].Children) != 1 {
		t.Fatalf("rich cell lost its span, fill or content: %+v", first)
	}
	if rule := grid.NativeFragments[0].Rules[0]; rule.RuleStyle != "dashed" || rule.DashSP != int64(3) || rule.InRow != false {
		t.Fatalf("rich rule lost its paint properties: %+v", rule)
	}
	if !grid.HasWidthSP || grid.WidthSP != nil || !grid.HasColumnWidths || grid.ColumnWidthsSP == nil {
		t.Fatalf("rich grid lost null width or empty column widths: %+v", grid)
	}
	assertTableRecord(t, SpanRecord(span), raw)
}

func TestGridRecordRejectsMalformedFields(t *testing.T) {
	cases := []struct{ name, original, old, bad, message string }{
		{"classic scalar", classicGridJSON, `"width_sp":20`, `"width_sp":"20"`, "expected an integer"},
		{"classic row", classicGridJSON, "\"rows\":[\n", "\"rows\":[false,\n", "expected an array"},
		{"classic border", classicGridJSON, `"after_row":1`, `"after_row":null`, `table field "after_row"`},
		{"rich cells", richGridJSON, `"cells":[`, `"cells":[false,`, "expected an object"},
		{"rich rowspan", richGridJSON, `"rowspan":2`, `"rowspan":null`, `table field "rowspan"`},
		{"rich span", richGridJSON, `"content":[`, `"content":[false,`, "expected an object"},
		{"rich block", richGridJSON, `"range":[0,2]`, `"range":[0]`, "two indices"},
		{"native rule", richGridJSON, `"rules":[`, `"rules":[1,`, "expected an object"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw := parseTableRecord(t, strings.Replace(tc.original, tc.old, tc.bad, 1))
			span, err := DecodeGridSpan(raw)
			if span != nil || err == nil || !strings.Contains(err.Error(), tc.message) {
				t.Fatalf("DecodeGridSpan returned %v, %v, want error containing %q", span, err, tc.message)
			}
		})
	}
}

func TestGridRecordOwnership(t *testing.T) {
	t.Run("classic run", func(t *testing.T) {
		input := parseTableRecord(t, classicGridJSON)
		span := readGridSpan(t, input)
		grid := func(record map[string]any) map[string]any { return record["grid"].(map[string]any) }
		run := func(record map[string]any) map[string]any {
			cell := grid(record)["rows"].([]any)[0].([]any)[0].(map[string]any)
			return cell["runs"].([]any)[0].(map[string]any)
		}
		run(input)["style"].(map[string]any)["extension"].([]any)[0] = "input edit"
		run(SpanRecord(span))["style"].(map[string]any)["extension"].([]any)[0] = "output edit"
		assertTableRecord(t, SpanRecord(span), parseTableRecord(t, classicGridJSON))
		span.ClassicGrid.Rows[0][0].Runs[0].Text = "typed edit"
		if got := run(SpanRecord(span))["text"]; got != "typed edit" || run(input)["text"] != "A" {
			t.Fatalf("edited run text = %q, original = %q", got, run(input)["text"])
		}
	})
	t.Run("rich rules and spans", func(t *testing.T) {
		input := parseTableRecord(t, richGridJSON)
		span := readGridSpan(t, input)
		rule := func(record map[string]any) map[string]any {
			grid := record["grid"].(map[string]any)
			frag := grid["native_fragments"].([]any)[0].(map[string]any)
			return frag["rules"].([]any)[0].(map[string]any)
		}
		rule(input)["rect_sp"].([]any)[0] = int64(10)
		rule(SpanRecord(span))["rule_ext"].(map[string]any)["tag"] = "output edit"
		assertTableRecord(t, SpanRecord(span), parseTableRecord(t, richGridJSON))
		first := span.Grid.Cells[0].Content[0]
		cloned := first.Clone()
		cloned.Raw["style"].(map[string]any)["ext"].([]any)[0] = "clone edit"
		assertTableRecord(t, SpanRecord(span), parseTableRecord(t, richGridJSON))
		span.Grid.NativeFragments[0].Rules[0].RectSP[0] = int64(20)
		if got := rule(SpanRecord(span))["rect_sp"].([]any)[0]; got != int64(20) || rule(input)["rect_sp"].([]any)[0] != int64(10) {
			t.Fatalf("edited rule offset = %v, original = %v", got, rule(input)["rect_sp"])
		}
	})
}

func TestClassicProjectionEmitsCanonicalGrid(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..")
	input := parseTableRecord(t, `{
	  "records":[{"protocol":"0.6","adapter":"bridge","extensions":["tables-0.1"]},
	    {"kind":"flow_candidate","seq":1,"owner":1,"role":"paragraph","items":[{"type":"text","space":"","text":"A"}]},
	    {"kind":"table","type":"snapshot","seq":2,"page":1,"source":"native-classic-alignment","snapshot":{
	      "preamble":"|l|","id":1,"width":20,"horizontal_borders":[],"rows":[{"width":20,"height":10,"depth":0,
	        "cells":[{"width":20,"height":10,"depth":0,"font_size":655360,"runs":[{"owner":1,"first":1,"last":1}],
	          "borders":[{"x":0,"width":2,"height":10,"depth":0},{"x":18,"width":2,"height":10,"depth":0}]}]}]}},
	    {"kind":"table","type":"presence","seq":3,"page":1,"source":"native-classic-alignment","table":1,"glyphs":1,"rules":2}],
	  "block":{"id":"b1","owner":1,"pages":[1],"content":[{"type":"text","text":"A"}]},
	  "diagnostics":[
	    {"code":"unclassified_running_rule","table":1,"page":1,"box_kind":"hlist","height":-1073741824,"depth":-1073741824,"width":2,"box_height":10,"box_depth":0},
	    {"code":"unclassified_running_rule","table":1,"page":1,"box_kind":"hlist","height":-1073741824,"depth":-1073741824,"width":2,"box_height":10,"box_depth":0}]
	}`)
	classic, err := DecodeClassicStream(root, mapArray(input["records"].([]any), asMap))
	if err != nil {
		t.Fatal(err)
	}
	block := asMap(input["block"])
	rawContent := tablemodel.FetchList(block, "content")
	content := make([]*Span, len(rawContent))
	for i, val := range rawContent {
		content[i] = decodeSpan(asMap(val))
	}
	classic.Blocks = []*Block{{
		ID: "b1", HasID: true,
		Owner: block["owner"], HasOwner: true,
		Pages: block["pages"].([]any), HasPages: true,
		Content: content,
	}}
	for _, raw := range input["diagnostics"].([]any) {
		m := asMap(raw)
		classic.Diagnostics = append(classic.Diagnostics, &Diagnostic{
			Code: m["code"].(string), Table: m["table"], HasTable: true, Page: m["page"],
			BoxKind: m["box_kind"].(string), Height: m["height"], Depth: m["depth"],
			Width: m["width"], BoxHeight: m["box_height"], BoxDepth: m["box_depth"],
		})
	}
	out := ProjectTyped(classic)
	if len(out.Diagnostics) != 0 {
		t.Fatalf("projection diagnostics = %v", out.Diagnostics)
	}
	want := parseTableRecord(t, `{"type":"table_grid","id":"t1","grid":{
	  "preamble":"|l|","width_sp":20,"horizontal_borders":[],"rows":[[{"text":"A","width_sp":20,
	  "height_sp":10,"depth_sp":0,"font_size_sp":655360,"borders":[{"x":0,"width":2,"height":10,"depth":0},
	  {"x":18,"width":2,"height":10,"depth":0}]}]]}}`)
	assertTableRecord(t, SpanRecord(out.Blocks[0].Content[0]), want)
}

package semantic

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func listingDoc(second map[string]any) *paperdoc.Document {
	line := func(id string, spans ...any) map[string]any {
		return map[string]any{"id": id, "type": "paragraph", "children": []any{}, "content": spans}
	}
	return paperdoc.FromMap(map[string]any{"nodes": map[string]any{
		"c":  map[string]any{"id": "c", "type": "code", "children": []any{"l1", "l2"}},
		"l1": line("l1", map[string]any{"type": "text", "text": "1 a = `b`;"}),
		"l2": line("l2", second),
	}})
}

// A listing is one fenced block in Markdown and one raw block in Typst, its lines in order, with
// the printed text (line numbers too); a fence outgrows the backticks of the code (decision 120).
func TestCodeIsAFencedAndARawBlock(t *testing.T) {
	doc := listingDoc(map[string]any{"type": "text", "text": "2 end", "style": map[string]any{"series": "bx"}})
	md := &markdown{}
	md.export = &export{root: testRoot, w: md, doc: doc}
	if got, want := md.export.renderNode("c", 0), "<a id=\"c\"></a>\n\n```\n1 a = `b`;\n2 end\n```"; got != want {
		t.Errorf("markdown = %q, want %q", got, want)
	}
	ty := &typst{}
	ty.export = &export{root: testRoot, w: ty, doc: doc}
	if got, want := ty.export.renderNode("c", 0), "#raw(block: true, \"1 a = `b`;\\n2 end\") <c>"; got != want {
		t.Errorf("typst = %q, want %q", got, want)
	}
	if fence("x ```` y") != "`````" {
		t.Error("fence does not outgrow the code's backticks")
	}
}

// A line holding a formula is not raw text: the listing is written as its lines.
func TestCodeWithAFormulaIsWrittenAsLines(t *testing.T) {
	doc := listingDoc(map[string]any{"type": "math", "node": "m"})
	doc.Nodes["m"] = paperdoc.NodeFromMap(map[string]any{"id": "m", "type": "math", "children": []any{}})
	md := &markdown{}
	md.export = &export{root: testRoot, w: md, doc: doc}
	if _, ok := md.export.codeText(doc.Nodes["c"]); ok {
		t.Error("a formula line was taken as raw text")
	}
}

// The columns of a line that Markdown would drop are kept, and a line a reference names keeps its anchor before the
// block of raw text.
func TestCodeKeepsItsColumnsAndItsNamedLines(t *testing.T) {
	doc := listingDoc(map[string]any{"type": "text", "text": "2   end"})
	doc.Nodes["p"] = paperdoc.NodeFromMap(map[string]any{"id": "p", "type": "paragraph", "children": []any{},
		"content": []any{map[string]any{"type": "reference", "text": "2", "target": "l2"}}})
	md := &markdown{}
	md.export = &export{root: testRoot, w: md, doc: doc}
	want := "<a id=\"l2\"></a>\n\n<a id=\"c\"></a>\n\n```\n1 a = `b`;\n2   end\n```"
	if got := md.export.renderNode("c", 0); got != want {
		t.Errorf("markdown = %q, want %q", got, want)
	}
	if got := md.codeLines([]string{"2   end x"})[0]; got != "2\u00a0\u00a0\u00a0end x" {
		t.Errorf("line = %q", got)
	}
}

// A reference or linked formula in a table cell names its line, in Markdown only; Typst keeps its output.
func TestCodeNamedLinesInTableCells(t *testing.T) {
	cell := func(id string, content ...any) map[string]any {
		return map[string]any{"id": id, "row": 0, "column": 0, "content": content}
	}
	grid := func(cells ...any) map[string]any {
		return map[string]any{"type": "table_grid", "grid": map[string]any{"cells": cells}}
	}
	cases := []struct {
		name    string
		content []any
	}{
		{"reference in a table cell",
			[]any{grid(cell("cell", map[string]any{"type": "reference", "text": "2", "target": "l2"}))}},
		{"linked formula in a nested table cell",
			[]any{grid(cell("outer", grid(cell("inner", map[string]any{"type": "math", "node": "m", "link_target": "l2"}))))}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			doc := listingDoc(map[string]any{"type": "text", "text": "2 end"})
			doc.Nodes["p"] = paperdoc.NodeFromMap(map[string]any{"id": "p", "type": "paragraph", "children": []any{},
				"content": test.content})
			md := &markdown{}
			md.export = &export{root: testRoot, w: md, doc: doc}
			want := "<a id=\"l2\"></a>\n\n<a id=\"c\"></a>\n\n```\n1 a = `b`;\n2 end\n```"
			if got := md.export.renderNode("c", 0); got != want {
				t.Errorf("markdown = %q, want %q", got, want)
			}
			ty := &typst{}
			ty.export = &export{root: testRoot, w: ty, doc: doc}
			if got, want := ty.export.renderNode("c", 0), "#raw(block: true, \"1 a = `b`;\\n2 end\") <c>"; got != want {
				t.Errorf("typst = %q, want %q", got, want)
			}
		})
	}
}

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

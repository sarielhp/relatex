package semantic

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// TestFramedRendersInMarkdownAndTypst verifies framed container rendering via the role registry.
func TestFramedRendersInMarkdownAndTypst(t *testing.T) {
	doc := paperdoc.FromMap(map[string]any{"nodes": map[string]any{
		"f": map[string]any{"id": "f", "type": "framed", "children": []any{"p"}},
		"p": map[string]any{"id": "p", "type": "paragraph", "children": []any{}, "content": []any{map[string]any{"type": "text", "text": "Inside"}}},
	}})
	md := &markdown{}
	md.export = &export{root: testRoot, w: md, doc: doc}
	if got, want := md.export.renderNode("f", 0), "<div id=\"f\">\n\n<a id=\"p\"></a>\n\nInside\n\n</div>"; got != want {
		t.Errorf("markdown = %q, want %q", got, want)
	}
	ty := &typst{}
	ty.export = &export{root: testRoot, w: ty, doc: doc}
	if got, want := ty.export.renderNode("f", 0), "#block[\n#block[#text(\"Inside\")] <p>] <f>"; got != want {
		t.Errorf("typst = %q, want %q", got, want)
	}
}

// A line break of a paragraph is a hard break in Markdown, except where the backslash would print (nothing follows);
// a next line that would open a block stays on the source line. A \framebox's frame sets its lines from the left in
// Typst.
func TestFramedCodeLinesInMarkdownAndTypst(t *testing.T) {
	text := func(value string) map[string]any { return map[string]any{"type": "text", "text": value} }
	broken := map[string]any{"type": "text", "text": " ", "line_break": true}
	doc := paperdoc.FromMap(map[string]any{"nodes": map[string]any{
		"f": map[string]any{"id": "f", "type": "framed", "children": []any{"p"}, "provenance": map[string]any{"inspection_key": "1/frame", "source_hint": "unavailable"}},
		"p": map[string]any{"id": "p", "type": "paragraph", "children": []any{},
			"content": []any{text("one"), broken, text("two"), broken, text("- three"), broken}},
	}})
	md := &markdown{}
	md.export = &export{root: testRoot, w: md, doc: doc}
	if got, want := md.export.renderNode("p", 0), "<a id=\"p\"></a>\n\none\\\ntwo<br> - three "; got != want {
		t.Errorf("markdown = %q, want %q", got, want)
	}
	ty := &typst{}
	ty.export = &export{root: testRoot, w: ty, doc: doc}
	if got := ty.export.renderNode("f", 0); !strings.HasPrefix(got, "#block(stroke: 0.5pt, inset: 6pt)[#set align(left);") {
		t.Errorf("typst = %q", got)
	}
}

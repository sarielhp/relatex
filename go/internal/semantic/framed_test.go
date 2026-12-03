package semantic

import (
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

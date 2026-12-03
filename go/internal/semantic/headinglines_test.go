package semantic

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// A heading set in several lines (decision 126) breaks visibly in Typst and stays one line in
// Markdown, whose headings cannot break; both read the lines joined by the span's space.
func TestHeadingLinesBreakInTypstOnly(t *testing.T) {
	doc := paperdoc.FromMap(map[string]any{"nodes": map[string]any{"h": map[string]any{"id": "h", "type": "heading", "children": []any{}, "content": []any{
		map[string]any{"type": "text", "text": "Appendix A"},
		map[string]any{"type": "text", "text": " ", "line_break": true},
		map[string]any{"type": "text", "text": "Proof"},
	}}}})
	md := &markdown{}
	md.export = &export{root: testRoot, w: md, doc: doc}
	if got, want := md.export.renderNode("h", 0), "<a id=\"h\"></a>\n\n## Appendix A Proof"; got != want {
		t.Errorf("markdown = %q, want %q", got, want)
	}
	ty := &typst{}
	ty.export = &export{root: testRoot, w: ty, doc: doc}
	want := `#heading(level: 2)[#text("Appendix A")#text(" ")#linebreak()#text("Proof")] <h>`
	if got := ty.export.renderNode("h", 0); got != want {
		t.Errorf("typst = %q, want %q", got, want)
	}
}

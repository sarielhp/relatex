package semantic

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// TestLongDescriptionsFollowTheFigureBlock: a figure's long description (decision 110) is text of
// its own after the block that holds the figure, in Markdown and in Typst; an image without one
// adds nothing.
func TestLongDescriptionsFollowTheFigureBlock(t *testing.T) {
	doc := paperdoc.FromMap(map[string]any{"nodes": map[string]any{"n-1": map[string]any{"id": "n-1", "type": "paragraph", "content": []any{
		map[string]any{"type": "image", "alt": "A plot.", "long_description": "The error falls *fast* [then] levels off."},
		map[string]any{"type": "image", "alt": "Another."},
	}}}})
	node := doc.Nodes["n-1"]
	markdownWriter := &markdown{}
	markdownWriter.export = &export{root: testRoot, w: markdownWriter, doc: doc}
	want := "\n\n*Description of the figure:* The error falls \\*fast\\* \\[then\\] levels off."
	if got := markdownWriter.export.longDescriptions(node); got != want {
		t.Errorf("Markdown long descriptions = %q, want %q", got, want)
	}
	typstWriter := &typst{}
	typstWriter.export = &export{root: testRoot, w: typstWriter, doc: doc}
	got := typstWriter.export.longDescriptions(node)
	if !strings.HasPrefix(got, "\n\n#block[#emph[Description of the figure:] #text(\"The error falls *fast* [then] levels off.\")]") ||
		strings.Count(got, "#block") != 1 {
		t.Errorf("Typst long descriptions = %q", got)
	}
	if alt := typstAlt(node.Content[1]); alt != `, alt: "Another."` {
		t.Errorf("Typst alt = %q", alt)
	}
}

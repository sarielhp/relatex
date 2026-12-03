package semantic

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func TestSemanticPageTotalWritersPreserveTheFooterReference(t *testing.T) {
	const id = "n-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	doc := paperdoc.FromMap(map[string]any{"nodes": map[string]any{id: map[string]any{"id": id, "type": "document_page_total", "count": int64(9), "content": []any{
		map[string]any{"type": "reference", "text": "9", "label": "TotPages", "target": id},
	}}}})
	node := doc.Nodes[id]
	markdownWriter := &markdown{}
	markdownWriter.export = &export{root: testRoot, w: markdownWriter, doc: doc}
	markdown := markdownWriter.pageTotal(node)
	if !strings.Contains(markdown, `[9](#`+id+`)`) {
		t.Fatalf("Markdown page total = %s", markdown)
	}
	if rendered := markdownWriter.export.renderNode(id, 0); !strings.Contains(rendered, `[9](#`+id+`)`) {
		t.Fatalf("Markdown document node = %s", rendered)
	}
	typstWriter := &typst{}
	typstWriter.export = &export{root: testRoot, w: typstWriter, doc: doc}
	typst := typstWriter.pageTotal(node)
	if !strings.Contains(typst, `#link(<`+id+`>)[#text("9")]`) {
		t.Fatalf("Typst page total = %s", typst)
	}
}

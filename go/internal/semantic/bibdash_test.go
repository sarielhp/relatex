package semantic

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func TestBibDashRuleExportsEmDashesInMarkdownAndTypst(t *testing.T) {
	entryID := int64(2)
	lbl, sp, rest := "[Bei87b]", " ", ", On the derived category"
	w, h, d := int64(1572864), int64(26214), int64(0)
	prose := "Name: "
	bibNode := &paperdoc.Node{
		ID: "b2", Type: "paragraph",
		Content: []*paperdoc.Span{
			{Type: "text", Text: &lbl, BibliographyEntry: &entryID},
			{Type: "text", Text: &sp},
			{Type: "rule", WidthSP: &w, HeightSP: &h, DepthSP: &d},
			{Type: "text", Text: &rest, BibliographyEntry: &entryID},
		},
	}
	proseNode := &paperdoc.Node{
		ID: "p1", Type: "paragraph",
		Content: []*paperdoc.Span{
			{Type: "text", Text: &prose},
			{Type: "rule", WidthSP: &w, HeightSP: &h, DepthSP: &d},
		},
	}
	doc := &paperdoc.Document{
		Root:  "root",
		Nodes: map[string]*paperdoc.Node{"root": {ID: "root", Type: "document", Children: []string{"b2", "p1"}}, "b2": bibNode, "p1": proseNode},
	}
	mdExport := &export{doc: doc, format: "markdown"}
	mdExport.w = &markdown{export: mdExport}
	mdBib := mdExport.renderBlock(bibNode)
	if !strings.Contains(mdBib, `\[Bei87b\] ———, On the derived category`) {
		t.Fatalf("markdown missing bib dash em dashes: %q", mdBib)
	}
	mdProse := mdExport.renderBlock(proseNode)
	if !strings.Contains(mdProse, `Name: <span style=`) {
		t.Fatalf("markdown prose rule should stay a rule span: %q", mdProse)
	}
	typExport := &export{doc: doc, format: "typst"}
	typExport.w = &typst{export: typExport}
	typBib := typExport.renderBlock(bibNode)
	if !strings.Contains(typBib, `———`) || strings.Contains(typBib, `#box(`) {
		t.Fatalf("typst missing bib dash em dashes: %q", typBib)
	}
	typProse := typExport.renderBlock(proseNode)
	if !strings.Contains(typProse, `#box(`) {
		t.Fatalf("typst prose rule should stay a box: %q", typProse)
	}
}

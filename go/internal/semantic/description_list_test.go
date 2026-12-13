package semantic

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func TestDescriptionListRendersMarkdownAndTypst(t *testing.T) {
	doc := &paperdoc.Document{
		Root: "root",
		Nodes: map[string]*paperdoc.Node{
			"root":  {ID: "root", Type: "document", Children: []string{"dl1"}},
			"dl1":   {ID: "dl1", Type: "description_list", Children: []string{"item1"}},
			"item1": {ID: "item1", Type: "list_item", Children: []string{"p1"}},
			"p1": {ID: "p1", Type: "paragraph", Content: []*paperdoc.Span{
				{Type: "text", Text: new("Term definition.")},
			}},
		},
	}
	md := &markdown{export: &export{doc: doc}}
	itemMD := md.renderGroup(doc.Nodes["item1"], []string{"Term definition."})
	dlMD := md.renderGroup(doc.Nodes["dl1"], []string{itemMD})
	if !strings.Contains(dlMD, `<dl id="dl1">`) || !strings.Contains(dlMD, `<div id="item1">`) || !strings.Contains(dlMD, `<dd>`) {
		t.Fatalf("unexpected Markdown description list:\n%s", dlMD)
	}
	ty := &typst{export: &export{doc: doc}}
	dlTypst := ty.renderGroup(doc.Nodes["dl1"], []string{"Term definition."})
	if !strings.HasPrefix(dlTypst, "#list(marker: []") {
		t.Fatalf("unexpected Typst description list:\n%s", dlTypst)
	}
}

package html

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func TestDescriptionListRendersDLWithDivDtDd(t *testing.T) {
	doc := &paperdoc.Document{
		Root: "root",
		Nodes: map[string]*paperdoc.Node{
			"root":  {ID: "root", Type: "document", Children: []string{"dl1"}},
			"dl1":   {ID: "dl1", Type: "description_list", Children: []string{"item1"}},
			"item1": {ID: "item1", Type: "list_item", Children: []string{"p1"}},
			"p1": {ID: "p1", Type: "paragraph", Content: []*paperdoc.Span{
				{Type: "text", Text: new("Term: definition.")},
			}},
		},
	}
	paper := &Paper{doc: doc}
	got := paper.RenderNode("dl1")
	for _, want := range []string{
		`<dl id="dl1" data-structure="description_list" class="description_list" style="list-style:none">`,
		`<div id="item1" data-structure="list_item" class="list_item" style="list-style:none"><dt class="description-term" aria-hidden="true"></dt><dd class="description-body">`,
		`Term: definition.`,
		`</dd></div></dl>`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("description list HTML missing %q:\n%s", want, got)
		}
	}
}

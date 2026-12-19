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

func TestCellDescriptionItemSplitsBoldTermIntoDt(t *testing.T) {
	bold := &paperdoc.Style{
		Source: new("nfss-font-id"), FontID: new(int64(2)), FontName: new("cmbx10"),
		Encoding: new("OT1"), Family: new("cmr"), Series: new("bx"), Shape: new("n"),
		Generic: new("serif"), SizeSP: new(int64(655360)),
	}
	plain := &paperdoc.Style{
		Source: new("nfss-font-id"), FontID: new(int64(1)), FontName: new("cmr10"),
		Encoding: new("OT1"), Family: new("cmr"), Series: new("m"), Shape: new("n"),
		Generic: new("serif"), SizeSP: new(int64(655360)),
	}
	cell := &paperdoc.Cell{
		Children: []string{"dl1"},
		Content: []*paperdoc.Span{
			{Type: "text", Text: new("Alpha"), Style: bold},
			{Type: "text", Text: new(" "), Style: plain},
			{Type: "text", Text: new("first letter."), Style: plain},
		},
	}
	doc := &paperdoc.Document{
		Root: "root",
		Nodes: map[string]*paperdoc.Node{
			"root": {ID: "root", Type: "document"},
			"dl1":  {ID: "dl1", Type: "cell_list", List: new("description_list"), Range: []int64{0, 3}, Children: []string{"i1"}},
			"i1":   {ID: "i1", Type: "cell_item", Range: []int64{0, 3}, Children: []string{"p1"}},
			"p1":   {ID: "p1", Type: "cell_paragraph", Range: []int64{0, 3}},
		},
	}
	got := (&Paper{doc: doc, base: 655360}).cellBlocks(cell)
	for _, want := range []string{
		`<dt class="description-term" data-cell-block="term"><span `,
		`font-weight:700`,
		`data-kind="text">Alpha</span></dt>`,
		`<dd class="description-body" data-cell-block="body"><p data-cell-block="paragraph" id="p1" style="margin:0"><span `,
		`data-kind="text">first letter.</span></p></dd>`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("cell description HTML missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, `aria-hidden="true"`) {
		t.Fatalf("non-empty description term should not be aria-hidden:\n%s", got)
	}
}

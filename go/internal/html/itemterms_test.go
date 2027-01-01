package html

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func labelledList(kind string, items map[string][]*paperdoc.Span, labels map[string]*paperdoc.ItemLabel) string {
	doc := &paperdoc.Document{Root: "root", Citations: map[string]any{"entries": []any{}, "links": []any{}, "calls": []any{}},
		Nodes: map[string]*paperdoc.Node{"root": {ID: "root", Type: "document", Children: []string{"l"}}, "l": {ID: "l", Type: kind}}}
	for _, id := range []string{"a", "b", "c"} {
		if items[id] == nil {
			continue
		}
		doc.Nodes["l"].Children = append(doc.Nodes["l"].Children, id)
		doc.Nodes[id] = &paperdoc.Node{ID: id, Type: "list_item", Children: []string{"p" + id}, ItemLabel: labels[id]}
		doc.Nodes["p"+id] = &paperdoc.Node{ID: "p" + id, Type: "paragraph", Content: items[id]}
	}
	return (&Paper{doc: doc, base: 655360, labelsNamed: paperdoc.NamesItemLabels(doc.Nodes)}).RenderNode("l")
}

func plainSpan(text string) *paperdoc.Span { return &paperdoc.Span{Type: "text", Text: new(text)} }

func requireParts(t *testing.T, page string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(page, part) {
			t.Errorf("missing %q in\n%s", part, page)
		}
	}
}

// Decision 214: the label the document names is the term of a description item, whatever its words look like; an item without a label has
// an empty term, even when its words look like one.
func TestARecordedLabelIsTheTermOfItsItem(t *testing.T) {
	page := labelledList("description_list", map[string][]*paperdoc.Span{
		"a": {plainSpan("1984 a novel")}, "b": {plainSpan("Long term"), plainSpan(" text")}, "c": {plainSpan("(a) is no label")},
	}, map[string]*paperdoc.ItemLabel{"a": {Characters: 4}, "b": {Spans: 1}})
	requireParts(t, page,
		`<dt class="description-term"><span data-kind="text">1984</span></dt><dd class="description-body"><p id="pa" data-block="paragraph" class="paragraph"><span data-join-cont data-kind="text"> a novel</span>`,
		`<dt class="description-term"><span data-kind="text">Long term</span></dt><dd class="description-body"><p id="pb"`,
		`<dt class="description-term" aria-hidden="true"></dt><dd class="description-body"><p id="pc" data-block="paragraph" class="paragraph"><span data-kind="text">(a) is no label</span>`)
}

func TestARecordedLabelHangsInTheMargin(t *testing.T) {
	page := labelledList("ordered_list", map[string][]*paperdoc.Span{"a": {plainSpan("Own label Text")}, "b": {plainSpan("1. of May")}},
		map[string]*paperdoc.ItemLabel{"a": {Characters: 9}})
	requireParts(t, page, `<span data-list-label="list" data-kind="text">Own label</span><span data-list-space data-join-cont`,
		`<span data-kind="text">1. of May</span>`)
}

// The head of a theorem stands before the label of its first item, in the margin as before (papers/0229).
func TestATheoremHeadBeforeTheLabelHangs(t *testing.T) {
	head := plainSpan("Theorem 1.2.")
	head.Style = &paperdoc.Style{Source: new("nfss-font-id"), FontID: new(int64(2)), FontName: new("cmbx10"), Encoding: new("OT1"), Family: new("cmr"),
		Series: new("bx"), Shape: new("n"), Generic: new("serif"), SizeSP: new(int64(655360))}
	page := labelledList("ordered_list", map[string][]*paperdoc.Span{"a": {head, plainSpan(" (i) The logic")}, "b": {plainSpan("(ii) The other")}},
		map[string]*paperdoc.ItemLabel{"b": {Characters: 4}})
	requireParts(t, page, `>Theorem 1.2.</span><span data-list-space`, `<span data-list-label="list" data-kind="text">(ii)</span>`)
	if strings.Count(page, "data-list-label") != 2 {
		t.Error(page)
	}
}

// The term of an item stands although a list in the item has terms of its own.
func TestTheTermOfAnItemWithAListInIt(t *testing.T) {
	doc := &paperdoc.Document{Root: "o", Nodes: map[string]*paperdoc.Node{
		"o": {ID: "o", Type: "description_list", Children: []string{"i"}},
		"i": {ID: "i", Type: "list_item", Children: []string{"p", "n"}, ItemLabel: &paperdoc.ItemLabel{Characters: 5}},
		"p": {ID: "p", Type: "paragraph", Content: []*paperdoc.Span{plainSpan("Outer text")}},
		"n": {ID: "n", Type: "description_list", Children: []string{"j"}},
		"j": {ID: "j", Type: "list_item", Children: []string{"q"}, ItemLabel: &paperdoc.ItemLabel{Characters: 5}},
		"q": {ID: "q", Type: "paragraph", Content: []*paperdoc.Span{plainSpan("Inner text")}}}}
	page := (&Paper{doc: doc, base: 655360, labelsNamed: true}).RenderNode("o")
	requireParts(t, page, `data-kind="text">Outer</span></dt>`, `data-kind="text">Inner</span></dt>`)
}

// A list in a cell of a table holds only its items: the space that TeX set between two of them ends the first.
func TestTheSpaceBetweenTwoItemsOfACellIsInTheFirst(t *testing.T) {
	for list, want := range map[string]string{
		"unordered_list":   `<span data-kind="text">One.</span></p><span data-kind="text"> </span></li><li `,
		"description_list": `<span data-kind="text">One.</span></p><span data-kind="text"> </span></dd></div><div `,
	} {
		doc := &paperdoc.Document{Root: "l", Nodes: map[string]*paperdoc.Node{
			"l": {ID: "l", Type: "cell_list", List: new(list), Range: []int64{0, 3}, Children: []string{"a", "b"}},
			"a": {ID: "a", Type: "cell_item", Range: []int64{0, 1}, Children: []string{"p"}},
			"b": {ID: "b", Type: "cell_item", Range: []int64{2, 3}, Children: []string{"q"}},
			"p": {ID: "p", Type: "cell_paragraph", Range: []int64{0, 1}},
			"q": {ID: "q", Type: "cell_paragraph", Range: []int64{2, 3}}}}
		cell := &paperdoc.Cell{Children: []string{"l"}, Content: []*paperdoc.Span{plainSpan("One."), plainSpan(" "), plainSpan("Two.")}}
		requireParts(t, (&Paper{doc: doc, base: 655360}).cellBlocks(cell), want, `<span data-kind="text">Two.</span></p>`)
	}
}

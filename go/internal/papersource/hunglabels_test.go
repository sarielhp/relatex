package papersource

import (
	"slices"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

func letterItems(text string) []OwnerFlowItem {
	items := []OwnerFlowItem{}
	for _, letter := range text {
		items = append(items, OwnerFlowItem{Type: "text", Text: string(letter)})
	}
	return items
}

func hungRecords() []OwnerStreamRecord {
	label := func(kind string) OwnerStreamRecord {
		return OwnerStreamRecord{Kind: "range", Name: taskLabelRange, Type: kind}
	}
	flow := func(owner, item int64, text string) OwnerStreamRecord {
		return OwnerStreamRecord{Kind: "flow_candidate", Group: "paragraph", Owner: owner, Context: item, Items: letterItems(text)}
	}
	return []OwnerStreamRecord{
		flow(8, 2, "First"), label("begin"), flow(11, 2, "a)"), label("end"),
		// The line around the first item is recorded in the range of the second label.
		flow(17, 3, "Second"), label("begin"), flow(20, 3, "b)"), flow(25, 2, "Firsta)"), label("end"),
	}
}

func TestHungLabelsAreTheFirstParagraphsOfTheirRanges(t *testing.T) {
	labels := readHungLabels(hungRecords())
	if len(labels) != 2 || labels[2] != (hungLabel{owner: 11, text: "a)", length: 2}) || labels[3] != (hungLabel{owner: 20, text: "b)", length: 2}) {
		t.Fatalf("labels %v", labels)
	}
	if text := hungText([]OwnerFlowItem{{Type: "math", Formula: 4}, {Type: "math", Formula: 4}, {Type: "text", Text: ")"}}); text != "\uFFFC)" {
		t.Fatalf("a label with a formula: %q", text)
	}
	drawn := []OwnerStreamRecord{hungRecords()[1], {Kind: "flow_candidate", Group: "paragraph", Owner: 32, Context: 5, Items: []OwnerFlowItem{{Type: "graphic"}}}}
	if label, known := readHungLabels(drawn)[5]; !known || label.text != "" {
		t.Fatalf("a drawn label: %v", label)
	}
	if text := hungText([]OwnerFlowItem{{Type: "image"}}); text != "" {
		t.Fatalf("a picture as a label: %q", text)
	}
}

func hungNode(id, kind, key string, flow []any, texts ...string) *paperdoc.Node {
	node := &paperdoc.Node{ID: id, Type: kind, Provenance: paperdoc.Provenance{InspectionKey: key},
		Extra: map[string]any{"provenance": map[string]any{"inspection_key": key, "flow": flow}}}
	for _, text := range texts {
		node.Content = append(node.Content, &paperdoc.Span{Type: "text", Text: new(text), LineBreak: text == " "})
	}
	return node
}

func spanTexts(node *paperdoc.Node) (texts []string) {
	for _, span := range node.Content {
		texts = append(texts, *span.Text)
	}
	return texts
}

// The first item has its label at the end of its own paragraph, the second in a paragraph behind the text, the third behind a display.
func TestHungLabelsStandBeforeTheirText(t *testing.T) {
	document := &paperdoc.Document{Root: "root", Nodes: map[string]*paperdoc.Node{
		"i1": hungNode("i1", "list_item", "b0/structure:2", nil), "i2": hungNode("i2", "list_item", "b0/structure:3", nil),
		"i3": hungNode("i3", "list_item", "b0/structure:4", nil),
		"p1": hungNode("p1", "paragraph", "b1", []any{[]any{int64(25), int64(1), int64(7)}}, "First", " ", "a)"),
		"p2": hungNode("p2", "paragraph", "b2", []any{[]any{int64(17), int64(1), int64(6)}}, "Second"),
		"l2": hungNode("l2", "paragraph", "b3", []any{[]any{int64(20), int64(1), int64(2)}}, "b)"),
		"d3": hungNode("d3", "display_math", "b4", nil), "l3": hungNode("l3", "paragraph", "b5", nil, "c)"),
	}, BlockOrder: []string{"p1", "p2", "l2", "d3", "l3"}, MainBlockOrder: []string{"p1", "p2", "l2", "d3", "l3"}}
	document.Nodes["i1"].Children, document.Nodes["i2"].Children = []string{"p1"}, []string{"p2", "l2"}
	document.Nodes["i3"].Children = []string{"d3", "l3"}
	slot := reading.SlotKey{Owner: 20, Slot: 1}
	source := &Source{itemLabels: map[int64]string{}, slotBlocks: map[reading.SlotKey]string{slot: "b3"}, flowBlocks: map[reading.SlotKey]string{}}
	source.ownerHints.hungLabels = readHungLabels(hungRecords())
	source.ownerHints.hungLabels[4] = hungLabel{owner: 30, text: "c)", length: 2}

	source.recordItemLabels(document)
	for id, want := range map[string][]string{"p1": {"a)", " ", "First"}, "p2": {"b)", " ", "Second"}} {
		if got := spanTexts(document.Nodes[id]); !slices.Equal(got, want) {
			t.Errorf("%s reads %q", id, got)
		}
	}
	if got := flowOf(document.Nodes["p1"]); !slices.Equal(got, [][3]int64{{25, 6, 7}, {25, 1, 5}}) {
		t.Errorf("flow of the first %v", got)
	}
	if got := flowOf(document.Nodes["p2"]); !slices.Equal(got, [][3]int64{{20, 1, 2}, {17, 1, 6}}) {
		t.Errorf("flow of the second %v", got)
	}
	if document.Nodes["l2"] != nil || source.slotBlocks[slot] != "b2" {
		t.Error("the label's own paragraph is left")
	}
	if want := []string{"p1", "p2", "l3", "d3"}; !slices.Equal(document.BlockOrder, want) || !slices.Equal(document.Nodes["i3"].Children, []string{"l3", "d3"}) {
		t.Errorf("order %v", document.BlockOrder)
	}
	for _, id := range []string{"i1", "i2", "i3"} {
		if label := document.Nodes[id].ItemLabel; label == nil || *label != (paperdoc.ItemLabel{Spans: 1}) {
			t.Errorf("label of %s: %v", id, label)
		}
	}
}

// The label with a formula at the end of a paragraph with one ("Find $y$ now. $(a)$"), and one behind a display, before whose text it goes.
func TestHungLabelsTakeTheirFormulas(t *testing.T) {
	math := func(id string) *paperdoc.Span { return &paperdoc.Span{Type: "math", Node: &id} }
	item, first := hungNode("i", "list_item", "b0/structure:2", nil), hungNode("p", "paragraph", "b1", []any{[]any{int64(19), int64(1), int64(12)}}, "Find ", " now. ")
	first.Content = []*paperdoc.Span{first.Content[0], math("y"), first.Content[1], math("a")}
	first.Children, item.Children = []string{"y", "a"}, []string{"p"}
	other, before := hungNode("j", "list_item", "b0/structure:3", nil), hungNode("q", "paragraph", "b2", []any{[]any{int64(20), int64(1), int64(6)}}, "Before")
	after := hungNode("r", "paragraph", "b3", []any{[]any{int64(21), int64(1), int64(8)}}, "after.", " ", "b)")
	other.Children = []string{"q", "d", "r"}
	document := &paperdoc.Document{Root: "root", Nodes: map[string]*paperdoc.Node{"i": item, "p": first, "j": other, "q": before, "r": after,
		"d": hungNode("d", "display_math", "b4", nil)}}
	source := &Source{itemLabels: map[int64]string{}, slotBlocks: map[reading.SlotKey]string{}, flowBlocks: map[reading.SlotKey]string{}}
	source.ownerHints.hungLabels = map[int64]hungLabel{2: {owner: 15, text: string(labelFormula), length: 3}, 3: {owner: 22, text: "b)", length: 2}}

	source.recordItemLabels(document)
	if !slices.Equal(first.Children, []string{"a", "y"}) || *first.Content[0].Node != "a" || *item.ItemLabel != (paperdoc.ItemLabel{Spans: 1}) {
		t.Errorf("formulas %v", first.Children)
	}
	if got := flowOf(first); !slices.Equal(got, [][3]int64{{19, 10, 12}, {19, 1, 9}}) {
		t.Errorf("flow %v", got)
	}
	if got, rest := spanTexts(before), spanTexts(after); !slices.Equal(got, []string{"b)", " ", "Before"}) || !slices.Equal(rest, []string{"after."}) {
		t.Errorf("%q, %q", got, rest)
	}
}

// A paragraph that does not end with the recorded label keeps its text.
func TestOtherTextKeepsItsPlace(t *testing.T) {
	for _, texts := range [][]string{{"First"}, {"First", "xa)"}, {"a)", "First"}} {
		if at := hungStart(hungNode("p", "paragraph", "b", nil, texts...), "a)"); at != -1 {
			t.Errorf("%q: %d", texts, at)
		}
	}
}

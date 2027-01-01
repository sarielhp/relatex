package paperdoc

import "testing"

// Decision 214: a list item says where its label ends in its first block: after whole spans, or within a text.
func TestItemLabelEndsWithinTheFirstBlock(t *testing.T) {
	accepts := func(kind string, label map[string]any, marker any) (ok bool) {
		defer func() { ok = recover() == nil }()
		item := map[string]any{"id": "i", "type": kind, "children": []any{"p"}, "item_label": label}
		if marker != nil {
			item["marker"] = marker
		}
		block := map[string]any{"id": "p", "type": "paragraph", "content": []any{
			map[string]any{"type": "math", "node": "m"}, map[string]any{"type": "text", "text": " sum it up"}}}
		v := &validation{nodes: map[string]*Node{"i": NodeFromMap(item), "p": NodeFromMap(block)}}
		v.validateListItem(v.nodes["i"])
		return true
	}
	end := func(spans, characters int64) map[string]any {
		return map[string]any{"spans": spans, "characters": characters}
	}
	for _, label := range []map[string]any{end(1, 0), end(1, 4), end(2, 0)} {
		if !accepts("list_item", label, nil) {
			t.Errorf("refused %v", label)
		}
	}
	for _, label := range []map[string]any{end(0, 0), end(3, 0), end(2, 1), end(0, 1), end(1, 10), end(1, 1), end(-1, 0)} {
		if accepts("list_item", label, nil) {
			t.Errorf("accepted %v", label)
		}
	}
	if accepts("theorem", end(1, 0), nil) || accepts("list_item", end(1, 0), map[string]any{"shape": "disc"}) {
		t.Error("accepted a label beside a marker, or on another node")
	}
}

func TestItemLabelSplitsTheSpansItEndsIn(t *testing.T) {
	content := []*Span{{Type: "math"}, {Type: "text", Text: new("é sum")}, {Type: "text", Text: new("rest")}}
	before, after := (&ItemLabel{Spans: 1, Characters: 1}).Split(content)
	if len(before) != 2 || *before[1].Text != "é" || len(after) != 2 || *after[0].Text != " sum" || *content[1].Text != "é sum" {
		t.Fatalf("split %d and %d", len(before), len(after))
	}
	var none *ItemLabel
	if before, after := none.Split(content); before != nil || after != nil {
		t.Fatal("an item without a label was split")
	}
}

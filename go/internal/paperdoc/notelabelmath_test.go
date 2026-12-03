package paperdoc

import (
	"testing"
)

// labelMathDocument: a note whose label owns the formula its class set the mark as ($^{1}$), in
// the body's block b, which also prints a formula of its own (m2).
func labelMathDocument(label map[string]any) *Document {
	nodes := map[string]any{
		"note": map[string]any{"id": "note", "type": "note", "children": []any{"b"}, "labels": []any{label}, "callsites": []any{}},
		"b":    map[string]any{"id": "b", "type": "paragraph"},
		"m1":   map[string]any{"id": "m1", "type": "math"},
		"m2":   map[string]any{"id": "m2", "type": "math"},
	}
	return FromMap(map[string]any{"nodes": nodes, "note_order": []any{"note"}, "labels": map[string]any{}})
}

func refused(t *testing.T, name string, check func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Errorf("%s: accepted", name)
		}
	}()
	check()
}

// TestNoteLabelOwnsItsFormula: the label's formula is its block's first math child, before the
// content's; a block that drops it, or puts it after the content's, and a label naming no formula
// are refused.
func TestNoteLabelOwnsItsFormula(t *testing.T) {
	doc := labelMathDocument(map[string]any{"text": "1", "block": "b", "math": "m1"})
	v := &validation{doc: doc, nodes: doc.Nodes, labelMath: noteLabelMathTyped(doc)}
	content := []*Span{SpanFromMap(map[string]any{"type": "text", "text": "See "}), SpanFromMap(map[string]any{"type": "math", "node": "m2"})}
	v.validateInline(&Node{ID: "b", Content: content, Children: []string{"m1", "m2"}})
	v.validateNote(v.nodes["note"])
	for name, children := range map[string][]string{"dropped": {"m2"}, "after": {"m2", "m1"}, "twice": {"m1", "m1", "m2"}} {
		refused(t, name, func() { v.validateInline(&Node{ID: "b", Content: content, Children: children}) })
	}
	other := labelMathDocument(map[string]any{"text": "1", "block": "b", "math": "b"})
	w := &validation{doc: other, nodes: other.Nodes, labelMath: noteLabelMathTyped(other)}
	refused(t, "not a formula", func() { w.validateNote(w.nodes["note"]) })
}

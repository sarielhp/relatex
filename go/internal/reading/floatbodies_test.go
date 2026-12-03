package reading

import (
	"testing"

	"github.com/sarielhp/relatex/internal/printtree"
)

// A paragraph context opened inside a float's box, after its caption, belongs to the float (papers6/0004); the
// caption's own context, a paragraph of a list set in the float and a paragraph opened after the float do not.
func TestFloatBodiesAreParagraphsOpenedInsideTheFloat(t *testing.T) {
	records := []map[string]any{
		{"kind": "float", "type": "context", "entity": int64(36), "seq": int64(10), "parent": int64(28)},
		{"kind": "context", "role": "paragraph", "entity": int64(37), "seq": int64(11), "parent": int64(28), "box_entity": int64(1)},
		{"kind": "caption", "type": "context", "entity": int64(37), "seq": int64(11)},
		{"kind": "context", "role": "paragraph", "entity": int64(38), "seq": int64(12), "parent": int64(28), "box_entity": int64(1)},
		{"kind": "context", "role": "unordered_list", "entity": int64(40), "seq": int64(13), "parent": int64(28), "box_entity": int64(1)},
		{"kind": "context", "role": "paragraph", "entity": int64(50), "seq": int64(14), "parent": int64(40), "box_entity": int64(1)},
		{"kind": "context", "role": "paragraph", "entity": int64(39), "seq": int64(21), "parent": int64(28)},
	}
	entities := []printtree.Entity{
		{ID: 1, Type: "float", Class: printtree.ClassBox, Info: map[string]any{"context": int64(36)}},
		{ID: 2, Type: "caption", Class: printtree.ClassBox, Parent: 1, Info: map[string]any{"context": int64(37)}},
		{ID: 3, Type: "list", Class: printtree.ClassScope, Parent: 1, Info: map[string]any{"context": int64(40)}},
	}
	got, err := floatBodies(testInput(records), pluggedFloats(records, entities))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[int64(38)] != int64(36) {
		t.Fatalf("got %v, want only 38 in float 36", got)
	}
	if untreed, err := floatBodies(testInput(records), pluggedFloats(records, nil)); err != nil || len(untreed) != 0 {
		t.Fatalf("without the print tree: got %v, want none", untreed)
	}
}

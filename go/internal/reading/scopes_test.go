package reading

import (
	"testing"

	"github.com/sarielhp/relatex/internal/area/floats"
	"github.com/sarielhp/relatex/internal/area/formulas"
	"github.com/sarielhp/relatex/internal/area/tables"
	"github.com/sarielhp/relatex/internal/areas"
	"github.com/sarielhp/relatex/internal/notes"
	"github.com/sarielhp/relatex/internal/printtree"
)

func treeScopes(t *testing.T, records []map[string]any, entities []printtree.Entity) *scopes {
	t.Helper()
	s, err := newScopes(testInput(records), pluggedFloats(records, entities))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func floatEntity(id, context int64) printtree.Entity {
	return printtree.Entity{ID: id, Type: "float", Class: printtree.ClassBox, Info: map[string]any{"context": context}}
}

// A list set in a table float's body and its items are read in the float's partition (the print tree places them
// in the float): papers2/0309's cell label paragraph then resumes in a new block after the list, in order.
func TestMemberListReadsInItsFloatPartition(t *testing.T) {
	records := []map[string]any{
		{"kind": "context", "entity": int64(1), "parent": int64(0), "role": "paragraph", "seq": int64(6)},
		{"kind": "float", "type": "context", "seq": int64(7), "source": "latex-float-environment-hooks",
			"entity": int64(1), "parent": int64(0), "category": "table"},
		{"kind": "context", "entity": int64(2), "parent": int64(0), "role": "unordered_list", "seq": int64(20), "box_entity": int64(4)},
		{"kind": "context", "entity": int64(3), "parent": int64(2), "role": "list_item", "seq": int64(24), "box_entity": int64(4)},
		{"kind": "context", "entity": int64(9), "parent": int64(0), "role": "unordered_list", "seq": int64(90)},
		{"kind": "context", "entity": int64(10), "parent": int64(9), "role": "list_item", "seq": int64(91)},
	}
	// The float box (context 1), a table cell in it (entity 4), the list and its item opened in the cell.
	entities := []printtree.Entity{floatEntity(1, 1), {ID: 4, Type: "cell", Class: printtree.ClassBox, Parent: 1},
		{ID: 5, Type: "list", Class: printtree.ClassScope, Parent: 4, Info: map[string]any{"context": int64(2)}},
		{ID: 6, Type: "item", Class: printtree.ClassScope, Parent: 4, ScopeParent: 5, Info: map[string]any{"context": int64(3)}}}
	s := treeScopes(t, records, entities)
	item, ok := s.partition(&FlowCandidate{Entity: int64(3), Seq: int64(30)})
	if !ok || item != (partition{"float", int64(1)}) {
		t.Fatalf("list item in a float body: got %v %v, want the float partition", item, ok)
	}
	// A main-text paragraph captured under the float's box (float.sty's [H] ends it inside the float's group,
	// papers/0169) reads where its context opened: the main flow.
	captured, ok := s.partition(&FlowCandidate{Entity: int64(0), Seq: int64(31)})
	if ok || captured != (partition{}) {
		t.Fatalf("main paragraph captured under the float's box: got %v %v, want the main flow", captured, ok)
	}
	// A list outside any float stays in the main flow.
	other, ok := s.partition(&FlowCandidate{Entity: int64(10), Seq: int64(95)})
	if ok || other != (partition{}) {
		t.Fatalf("list item outside floats: got %v %v, want the main flow", other, ok)
	}
	// Without the print tree, the list reads in the main flow (declared float_membership_untreed).
	untreed, ok := treeScopes(t, records, nil).partition(&FlowCandidate{Entity: int64(3), Seq: int64(30)})
	if ok || untreed != (partition{}) {
		t.Fatalf("without the print tree: got %v %v, want the main flow", untreed, ok)
	}
}

// An equation set in a table float reads in the float's partition (its display entity lies in the float):
// papers6/0004's \Qcircuit display sits between the page's paragraph and its continuation and must not interleave it.
func TestEquationInAFloatReadsInItsFloatPartition(t *testing.T) {
	records := []map[string]any{
		{"kind": "context", "entity": int64(1), "parent": int64(0), "role": "paragraph", "seq": int64(6)},
		{"kind": "float", "type": "context", "seq": int64(7), "source": "latex-float-environment-hooks",
			"entity": int64(1), "parent": int64(0), "category": "table"},
		{"kind": "context", "entity": int64(2), "parent": int64(0), "role": "paragraph", "seq": int64(20), "box_entity": int64(1)},
		{"kind": "context", "entity": int64(5), "parent": int64(0), "role": "paragraph", "seq": int64(50)},
	}
	entities := []printtree.Entity{floatEntity(1, 1),
		{ID: 2, Type: "display", Class: printtree.ClassBox, Parent: 1, Info: map[string]any{"context": int64(2)}},
		{ID: 3, Type: "display", Class: printtree.ClassBox, Info: map[string]any{"context": int64(5)}}}
	s := treeScopes(t, records, entities)
	inside, ok := s.partition(&FlowCandidate{Entity: int64(2), Seq: int64(30)})
	if !ok || inside != (partition{"float", int64(1)}) {
		t.Fatalf("equation in a float: got %v %v, want the float partition", inside, ok)
	}
	outside, ok := s.partition(&FlowCandidate{Entity: int64(5), Seq: int64(60)})
	if ok || outside != (partition{}) {
		t.Fatalf("equation outside floats: got %v %v, want the main flow", outside, ok)
	}
}

// testAreas are the areas a conversion plugs in (pipeline/areas.go pluggedAreas).
var testAreas = Areas{Floats: areas.FloatsHook(floats.New), Notes: notes.NewTyped, Tables: tables.ReadMembership,
	Formulas: func(e []printtree.Entity, b map[int64]int64) areas.Formulas { return formulas.New(e, b) }}

// pluggedFloats reads the float membership through the registry, as a conversion does.
func pluggedFloats(records []map[string]any, entities []printtree.Entity) areas.Floats {
	return testAreas.ReadFloats(entities, testInput(records).ContextBoxes)
}

func TestFloatContextAcceptsOptionalBooleanStarred(t *testing.T) {
	for _, starred := range []bool{true, false} {
		records := []map[string]any{
			{"kind": "context", "entity": int64(1), "parent": int64(0), "role": "paragraph", "seq": int64(6)},
			{"kind": "float", "type": "context", "seq": int64(7), "source": "latex-float-environment-hooks",
				"entity": int64(1), "parent": int64(0), "category": "figure", "starred": starred},
		}
		if _, err := newScopes(testInput(records), nil); err != nil {
			t.Fatalf("starred=%v unexpectedly rejected: %v", starred, err)
		}
	}
	badRecords := []map[string]any{
		{"kind": "context", "entity": int64(1), "parent": int64(0), "role": "paragraph", "seq": int64(6)},
		{"kind": "float", "type": "context", "seq": int64(7), "source": "latex-float-environment-hooks",
			"entity": int64(1), "parent": int64(0), "category": "figure", "starred": "true"},
	}
	if _, err := newScopes(testInput(badRecords), nil); err == nil {
		t.Fatal("non-boolean starred unexpectedly accepted")
	}
}

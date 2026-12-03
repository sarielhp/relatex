package notes

import (
	"slices"
	"testing"

	"github.com/sarielhp/relatex/internal/printtree"
)

// A table cell (box 2) holds a note body (box 3, context 7) holding a formula (box 4); a minipage (box 5) is main
// text. Context 8 (a paragraph) opened inside the body, context 9 in the minipage.
func membershipFixture(t *testing.T) *Membership {
	t.Helper()
	entities := []printtree.Entity{
		{ID: 1, Type: "table", Class: printtree.ClassBox},
		{ID: 2, Type: "cell", Class: printtree.ClassBox, Parent: 1},
		{ID: 3, Type: "note", Class: printtree.ClassBox, Parent: 2, Info: map[string]any{"context": float64(7)}},
		{ID: 4, Type: "formula", Class: printtree.ClassBox, Parent: 3},
		{ID: 5, Type: "minipage", Class: printtree.ClassBox},
		{ID: 6, Type: "section", Class: printtree.ClassScope},
	}
	m, untreed := NewMembership(entities, map[int64]int64{7: 2, 8: 3, 9: 5}, []Binding{{Note: 11, Context: 7}})
	if len(untreed) != 0 {
		t.Fatalf("untreed = %v", untreed)
	}
	return m
}

func TestMembershipByBoxChain(t *testing.T) {
	m := membershipFixture(t)
	for box, want := range map[int64]int64{3: 11, 4: 11} {
		if note, ok := m.NoteOfBox(box); !ok || note != want {
			t.Errorf("box %d: got %d %v, want %d", box, note, ok, want)
		}
	}
	for _, box := range []int64{0, 1, 2, 5, 99} {
		if note, ok := m.NoteOfBox(box); ok {
			t.Errorf("box %d: main text expected, got note %d", box, note)
		}
	}
}

// The nearest note decides: a note set inside another note's box (a \footnote in a minipage footnote) is its own.
func TestMembershipNearestNote(t *testing.T) {
	entities := []printtree.Entity{
		{ID: 1, Type: "note", Class: printtree.ClassBox, Info: map[string]any{"context": float64(1)}},
		{ID: 2, Type: "minipage", Class: printtree.ClassBox, Parent: 1},
		{ID: 3, Type: "note", Class: printtree.ClassBox, Parent: 2, Info: map[string]any{"context": float64(2)}},
	}
	m, _ := NewMembership(entities, nil, []Binding{{Note: 1, Context: 1}, {Note: 2, Context: 2}})
	if note, _ := m.NoteOfBox(3); note != 2 {
		t.Errorf("inner note: got %d, want 2", note)
	}
	if note, _ := m.NoteOfBox(2); note != 1 {
		t.Errorf("the minipage in note 1: got %d, want 1", note)
	}
}

// The footnote context is its own note's, though the box in force when it opened is the cell; a context opened
// inside the body is the note's; one in the minipage is not.
func TestMembershipByContext(t *testing.T) {
	m := membershipFixture(t)
	for context, want := range map[int64]bool{7: true, 8: true, 9: false, 10: false} {
		if _, ok := m.NoteOfContext(context); ok != want {
			t.Errorf("context %d: in a note %v, want %v", context, ok, want)
		}
	}
}

// noteTree is the print tree of noteStream: the body's note entity (its footnote context is 9).
func noteTree() []printtree.Entity {
	return []printtree.Entity{{ID: 1, Type: "note", Class: printtree.ClassBox, Info: map[string]any{"context": float64(9)}}}
}

// A flow owner captured inside the note's box (box_entity) is the note's, whatever context it names; one captured
// outside every box entity is placed by its context.
func TestNoteForOwner(t *testing.T) {
	n := newFixtureNotes(t, noteStream(), noteTree())
	for _, tc := range []struct {
		owner OwnerRec
		want  int64
		found bool
	}{
		{OwnerRec{BoxEntity: 1, HasBox: true}, 1, true},
		{OwnerRec{BoxEntity: 5, HasBox: true, Entity: 9}, 0, false},
		{OwnerRec{Entity: 9}, 1, true},
		{OwnerRec{}, 0, false},
	} {
		if got, found := n.NoteOfOwner(tc.owner); got != tc.want || found != tc.found {
			t.Errorf("owner %v: note %d (%t), want %d (%t)", tc.owner, got, found, tc.want, tc.found)
		}
	}
}

// Without the tree file the body cannot be told apart from the main text: its block reads as main text, the
// report declares footnote_body_untreed and its call prints unlinked; the export goes on (the report is verified).
func TestNoTreeDegradesDeclared(t *testing.T) {
	stream := append(noteStream(), map[string]any{"kind": "flow_candidate", "owner": int64(8), "seq": int64(10)})
	n := newFixtureNotes(t, stream, nil)
	blocks := bodyBlock("A body.", " More.")
	content := blocks[0]["content"].([]any)
	blocks[0]["content"] = append([]any{map[string]any{"type": "note_number", "note": int64(1), "text": "1"}}, content...)
	blocks = append(blocks, map[string]any{"id": "b0", "type": "paragraph", "owner": int64(8), "entity": int64(0),
		"content": []any{map[string]any{"type": "text", "text": "Main"}, map[string]any{"type": "note_reference", "mark": int64(1), "text": "1"}}})
	report := projectFixture(t, n, blocks)
	if first := blocks[0]["content"].([]any)[0].(map[string]any); first["type"] != "text" || first["text"] != "1" {
		t.Errorf("the body's label = %v, want it as main text", first)
	}
	if call := blocks[1]["content"].([]any)[1].(map[string]any); call["type"] != "text" {
		t.Errorf("the call = %v, want it unlinked", call)
	}
	if notes := report["notes"].([]any); len(notes) != 0 {
		t.Errorf("notes = %v, want none", notes)
	}
	if _, inNote := n.NoteOfContext(9); inNote || !n.IsUntreedContext(9) {
		t.Error("the untreed body's footnote context should stay in main text and be declared")
	}
	if len(n.MainBlocksTyped()) != 2 {
		t.Errorf("main blocks = %d, want the body's and the call's", len(n.MainBlocksTyped()))
	}
	codes := []string{}
	for _, row := range report["diagnostics"].([]any) {
		codes = append(codes, row.(map[string]any)["code"].(string))
	}
	if !slices.Contains(codes, "footnote_body_untreed") || report["status"] != "verified" {
		t.Errorf("diagnostics %v, status %v: want footnote_body_untreed, verified", codes, report["status"])
	}
}

// A body the tree has no note entity for (no tree at all, or none for its context) is answered, never a failure.
func TestMembershipAnswersUntreedBodies(t *testing.T) {
	if _, untreed := NewMembership(nil, nil, []Binding{{Note: 1, Context: 2}}); !slices.Equal(untreed, []int64{1}) {
		t.Errorf("no tree: untreed = %v", untreed)
	}
	entities := []printtree.Entity{{ID: 1, Type: "note", Class: printtree.ClassBox, Info: map[string]any{"context": int64(3)}},
		{ID: 2, Type: "note", Class: printtree.ClassBox}}
	m, untreed := NewMembership(entities, nil, []Binding{{Note: 1, Context: 2}, {Note: 4, Context: 3}})
	if !slices.Equal(untreed, []int64{1}) {
		t.Errorf("untreed = %v, want [1]", untreed)
	}
	if _, ok := m.NoteOfContext(2); ok {
		t.Error("an untreed body's context was placed in a note")
	}
}

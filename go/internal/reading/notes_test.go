package reading

import (
	"testing"

	"github.com/sarielhp/relatex/internal/notes"
	"github.com/sarielhp/relatex/internal/printtree"
)

func TestNotesRecordSurvivesClearedInputBlockSlot(t *testing.T) {
	data := notes.StreamData{
		NotesEnabled: true, Adapter: "external",
		Contexts: []notes.ContextRec{{Seq: 1, Entity: 9, Role: "footnote", ValidEntity: true, ValidParent: true}},
		Bodies: []notes.BodyRec{{
			Seq: 2, Note: 1, Entity: 9, Source: "ordinary-footnote-hooks",
			Valid: true, ValidMarks: true, ValidNote: true, ValidEntity: true, ValidParent: true,
		}},
	}
	tree := []printtree.Entity{{ID: 1, Type: "note", Class: printtree.ClassBox, Info: map[string]any{"context": int64(9)}}}
	area, err := notes.NewTyped(data, tree)
	requireReadingSuccess(t, err)
	blocks := []*Block{{ID: "b1", Type: "paragraph", Entity: int64(9), Content: []*Span{{Type: "text", Text: "Body", HasText: true}}}}
	projected, main, err := (&readingNotes{area: area}).project(blocks)
	requireReadingSuccess(t, err)
	blocks[0] = nil

	report := (&Report{Blocks: main, HasNotes: true, Notes: projected}).Record().Map()
	items := report["notes"].(map[string]any)["notes"].([]any)
	if len(items) != 1 {
		t.Fatalf("serialized notes = %v, want one note", items)
	}
	body := items[0].(map[string]any)["blocks"].([]any)
	if len(body) != 1 || body[0].(map[string]any)["id"] != "b1" {
		t.Fatalf("serialized note body = %v, want block b1", body)
	}
}

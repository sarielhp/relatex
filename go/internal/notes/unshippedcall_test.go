package notes

import (
	"slices"
	"testing"
)

func unshippedStream() []map[string]any {
	return append(noteStream(), map[string]any{"kind": "flow_candidate", "owner": int64(8), "seq": int64(10)})
}

func unshippedCallBlock(text string) []map[string]any {
	return []map[string]any{{"id": "b0", "type": "paragraph", "owner": int64(8), "entity": int64(0),
		"content": []any{map[string]any{"type": "text", "text": "Text"}, map[string]any{"type": "note_reference", "mark": int64(1), "text": text}}}}
}

func diagnosticCodes(report map[string]any) []string {
	codes := []string{}
	for _, row := range report["diagnostics"].([]any) {
		codes = append(codes, row.(map[string]any)["code"].(string))
	}
	return codes
}

// A call whose body's insert never reached the page (a \footnote in a theorem's head set in an \hbox, books/0003)
// still prints its mark and hyperref links it: the document keeps the call to the body's empty note.
func TestUnshippedBodyKeepsItsCall(t *testing.T) {
	blocks := unshippedCallBlock("1")
	report := projectFixture(t, newFixtureNotes(t, unshippedStream(), noteTree()), blocks)
	notes := report["notes"].([]any)
	if len(notes) != 1 {
		t.Fatalf("notes = %v, want the empty note", notes)
	}
	note := notes[0].(map[string]any)
	calls := note["callsites"].([]any)
	call := blocks[0]["content"].([]any)[1].(map[string]any)
	nodes := note["structure"].(map[string]any)["nodes"].([]any)
	if len(note["blocks"].([]any)) != 0 || len(calls) != 1 || calls[0].(map[string]any)["block"] != "b0" ||
		call["type"] != "note_reference" || call["note"] != int64(1) || len(nodes) != 1 || nodes[0].(map[string]any)["id"] != int64(9) {
		t.Errorf("note %v, call %v: want no blocks, the call in b0 to the empty note, its structure root", note, call)
	}
	if codes := diagnosticCodes(report); !slices.Contains(codes, "footnote_body_unshipped") || report["status"] != "verified" {
		t.Errorf("diagnostics %v, status %v: want footnote_body_unshipped, verified", codes, report["status"])
	}
}

// An empty note's call is still mark-checked: mismatch alongside unshipped body, and the call is still kept.
func TestUnshippedBodyMismatchedMarkStillChecked(t *testing.T) {
	blocks := unshippedCallBlock("2")
	report := projectFixture(t, newFixtureNotes(t, unshippedStream(), noteTree()), blocks)
	call := blocks[0]["content"].([]any)[1].(map[string]any)
	if codes := diagnosticCodes(report); !slices.Contains(codes, "footnote_body_unshipped") ||
		!slices.Contains(codes, "footnote_call_number_mismatch") || call["type"] != "note_reference" || call["note"] != int64(1) {
		t.Errorf("diagnostics %v, call %v: want footnote_body_unshipped + mismatch, call kept", codes, call)
	}
}

// An empty note that nothing calls is still dropped from the report.
func TestUncalledEmptyNoteIsDropped(t *testing.T) {
	blocks := []map[string]any{{"id": "b0", "type": "paragraph", "owner": int64(8), "entity": int64(0),
		"content": []any{map[string]any{"type": "text", "text": "Text"}}}}
	report := projectFixture(t, newFixtureNotes(t, unshippedStream(), noteTree()), blocks)
	if notes := report["notes"].([]any); len(notes) != 0 {
		t.Errorf("notes = %v, want none", notes)
	}
	if discarded := report["discarded_notes"].([]any); len(discarded) != 1 || discarded[0] != int64(1) {
		t.Errorf("discarded_notes = %v, want the uncalled empty note", discarded)
	}
}

// An untreed empty note still degrades: its call prints as plain text, declared.
func TestUntreedEmptyNoteCallBecomesText(t *testing.T) {
	blocks := unshippedCallBlock("1")
	report := projectFixture(t, newFixtureNotes(t, unshippedStream(), nil), blocks)
	call := blocks[0]["content"].([]any)[1].(map[string]any)
	if codes := diagnosticCodes(report); !slices.Contains(codes, "footnote_body_untreed") ||
		!slices.Contains(codes, "unresolved_footnote_call") || report["status"] != "verified" ||
		call["type"] != "text" || call["text"] != "1" || len(report["notes"].([]any)) != 0 {
		t.Errorf("diagnostics %v, status %v, call %v: want untreed + unresolved, mark as text, no notes", codes, report["status"], call)
	}
}

// A mark whose target note has no view degrades to plain text instead of failing the projection.
func TestCallToNoteWithoutViewDegrades(t *testing.T) {
	area := newFixtureNotes(t, unshippedStream(), noteTree())
	area.links[1] = 99
	blocks := unshippedCallBlock("1")
	report := projectFixture(t, area, blocks)
	call := blocks[0]["content"].([]any)[1].(map[string]any)
	if codes := diagnosticCodes(report); !slices.Contains(codes, "unresolved_footnote_call") || report["status"] != "verified" ||
		call["type"] != "text" || call["text"] != "1" || len(report["notes"].([]any)) != 0 {
		t.Errorf("diagnostics %v, status %v, call %v: want unresolved, mark as text, no notes", codes, report["status"], call)
	}
}

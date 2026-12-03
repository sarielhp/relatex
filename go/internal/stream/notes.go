package stream

import "github.com/sarielhp/relatex/internal/stagefail"

func validateNoteAdapter(header, record map[string]any, kind string) {
	notes := Enabled(header, "notes-0.1")
	fields := flowHasField(record, "note_mark", "note_number")
	role := (kind == "context" || kind == "candidate" || kind == "flow_candidate") && record["role"] == "footnote"
	noted := role || (kind == "note" && (record["type"] == "mark" || record["type"] == "body"))
	if !notes && (fields || noted) {
		stagefail.Fail("Note evidence without declared extension")
	}
}

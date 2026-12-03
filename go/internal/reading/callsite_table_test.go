package reading

import (
	"testing"

	"github.com/sarielhp/relatex/internal/notes"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

// An author's \thanks in a title tabular: the rich table gathers the call into the block where
// the table starts, and the note's call site follows it (third cohort 565).
func TestCallsiteFollowsItsSpanIntoATableCell(t *testing.T) {
	call := map[string]any{"type": "note_reference", "id": "fn1", "text": "*"}
	grid := map[string]any{"schema_version": tablemodel.Version, "cells": []any{
		map[string]any{"id": int64(1), "row": int64(0), "column": int64(0), "content": []any{map[string]any{"type": "text", "text": "Author"}, call}},
	}}
	blocks := []*Block{{ID: "b7", Content: []*Span{decodeSpanMap(map[string]any{"type": "table_grid", "grid": grid})}}}
	calls := []notes.Callsite{{ID: "fn1", Mark: 1, Block: "b3"}}
	report := &notes.Report{Notes: []notes.NoteReport{{ID: 1, Callsites: calls}}}
	relocateCallsites(report, blocks)
	if calls[0].Block != "b7" {
		t.Fatalf("call site block = %v, want b7", calls[0].Block)
	}
}

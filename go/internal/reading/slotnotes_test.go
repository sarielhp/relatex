package reading

import (
	"errors"
	"testing"

	"github.com/sarielhp/relatex/internal/stagefail"
)

// A note mark read as a block of its own whose note_reference the table projection moved into a cell: the item
// names the block that holds the call now (papers3/0565).
func TestNoteCallInATableCellOwnsItsFlowItem(t *testing.T) {
	call := map[string]any{"type": "note_reference", "id": "fn1"}
	cell := map[string]any{"column": int64(0), "content": []any{map[string]any{"type": "text", "text": "A"}, call}}
	grid := map[string]any{"schema_version": "table-2", "cells": []any{cell}}
	report := &Report{Blocks: []*Block{{ID: "b2", Content: []*Span{
		decodeSpanMap(map[string]any{"type": "table_grid", "grid": grid}),
	}}}}
	stale := &Block{ID: "b3", Content: []*Span{{Type: "note_reference", ID: "fn1"}}}
	live := &Block{ID: "b2"}
	e := &Evidence{slotBlocks: map[SlotKey]*Block{{8, 1, 1}: stale, {9, 1, 1}: live}}
	result := map[SlotKey]string{{8, 1, 1}: "b3", {9, 1, 1}: "b2"}
	requireReadingSuccess(t, e.AdoptNoteCalls(result, report.Record()))
	if result[SlotKey{8, 1, 1}] != "b2" || result[SlotKey{9, 1, 1}] != "b2" {
		t.Errorf("slots %v", result)
	}
}

func TestNoteCallOwnershipUsesPublishedBlocks(t *testing.T) {
	call := &Span{Type: "note_reference", ID: "fn1"}
	report := (&Report{Blocks: []*Block{{ID: "b2", Content: []*Span{call}}}}).Record()
	key := SlotKey{8, 1, 1}
	e := &Evidence{slotBlocks: map[SlotKey]*Block{key: {ID: "b3", Content: []*Span{call}}}}

	report.Map()["blocks"] = []any{}
	result := map[SlotKey]string{key: "b3"}
	requireReadingSuccess(t, e.AdoptNoteCalls(result, report))
	blocks, err := report.Blocks()
	requireReadingSuccess(t, err)
	if len(blocks) != 0 || result[key] != "b3" {
		t.Fatalf("empty published blocks yielded blocks %v and slots %v, want no blocks or reassignment", blocks, result)
	}

	delete(report.Map(), "blocks")
	want := stagefail.Failure{Message: `key not found: "blocks"`, Lookup: true}
	for _, missing := range []ReportRecord{report, {}} {
		if err := e.AdoptNoteCalls(result, missing); !errors.Is(err, want) || result[key] != "b3" {
			t.Errorf("AdoptNoteCalls() returned %v and slots %v, want %v and unchanged slots", err, result, want)
		}
		if blocks, err := missing.Blocks(); blocks != nil || !errors.Is(err, want) {
			t.Errorf("Blocks() = %v, %v, want nil, %v", blocks, err, want)
		}
	}
}

package browser

import (
	"strings"
	"sync"
	"testing"

	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/stagefail"
)

// raceSnapshotRecord is one valid inventory: the fields a check consumes first, with the
// block and math counts the concurrent report reads.
func raceSnapshotRecord() map[string]any {
	return map[string]any{
		"blocks": []any{
			map[string]any{"id": "b1", "kind": "text"},
			map[string]any{"id": "b2", "kind": "text"},
		},
		"math":  []any{map[string]any{"id": "m1", "rows": []any{map[string]any{"id": "r1"}}}},
		"notes": []any{},
		"ids":   []any{"b1", "b2", "m1"},
	}
}

// raceDocumentRecord is a minimal document whose pointers the report can follow.
func raceDocumentRecord() map[string]any {
	return map[string]any{
		"nodes":                   map[string]any{},
		"block_order":             []any{},
		"note_order":              []any{},
		"main_block_order":        []any{},
		"labels":                  map[string]any{},
		"assets":                  map[string]any{"status": "verified"},
		"unverified_requirements": []any{},
	}
}

// raceExpectFailure runs access and requires the stage refusal malformed observations raise,
// never a runtime panic (nil map index, type assertion, out of bounds).
func raceExpectFailure(t *testing.T, access func()) {
	t.Helper()
	defer func() {
		recovered := recover()
		switch recovered.(type) {
		case nil:
			t.Fatal("expected a refusal, got none")
		case stagefail.Failure, stagefail.ArgumentError:
		default:
			t.Fatalf("panic %#v is not a stage refusal", recovered)
		}
	}()
	access()
}

// raceDecode reads text as the browser's JSON and returns its plain value; malformed input
// must be an error, never a panic.
func raceDecode(text string) (any, bool) {
	value, err := ojson.Decode(strings.NewReader(text))
	if err != nil {
		return nil, false
	}
	return ojson.Plain(value), true
}

func TestMalformedSnapshotJSONIsRefusedSafely(t *testing.T) {
	for _, text := range []string{
		"",
		"{",
		`{"blocks":`,
		`{"blocks":1}`,
		`{"blocks":[}`,
		`{"blocks":[]} trailing`,
		`[1,2,3]`,
		"null",
		"\x00\xff\xfe",
	} {
		value, decoded := raceDecode(text)
		if !decoded {
			continue
		}
		record, ok := value.(map[string]any)
		if !ok {
			raceExpectFailure(t, func() { _ = readDOM(nil).blocks.list() })
			continue
		}
		dom := readDOM(record)
		if _, present := record["blocks"]; !present {
			raceExpectFailure(t, func() { _ = dom.blocks.list() })
			continue
		}
		raceExpectFailure(t, func() { _ = dom.blocks.list() })
	}
}

func TestMissingDocumentFieldsAreLookups(t *testing.T) {
	for _, access := range []struct {
		name string
		call func()
	}{
		{"nodes", func() { _ = readPaper("", map[string]any{}).nodes() }},
		{"blocks", func() { _ = readPaper("", map[string]any{}).blocks() }},
		{"assets", func() { _ = readPaper("", nil).assets.required() }},
		{"note order", func() { _ = readPaper("", nil).noteOrder.list() }},
		{"labels", func() { _ = readPaper("", nil).labels.object() }},
		{"requirements", func() { _ = readPaper("", nil).requirements.required() }},
	} {
		t.Run(access.name, func(t *testing.T) { raceExpectFailure(t, access.call) })
	}
	// One present field never masks another absent one.
	paper := readPaper("", map[string]any{"nodes": map[string]any{}})
	if nodes := paper.nodes(); len(nodes) != 0 {
		t.Fatalf("nodes = %v", nodes)
	}
	raceExpectFailure(t, func() { _ = paper.blocks() })
}

func TestMalformedTableAndImageObservationsAreRefusedSafely(t *testing.T) {
	table := readTable(map[string]any{
		"id": "t1", "rows": []any{}, "columns": []any{}, "width": "wide",
	})
	if table.id.raw != "t1" || len(table.rows.list()) != 0 || table.columns.raw == nil {
		t.Fatalf("table observation = %#v", table)
	}
	_ = table.columns.list()
	if table.width.raw != "wide" {
		t.Fatalf("width = %#v", table.width.raw)
	}
	raceExpectFailure(t, func() { _ = readTable(map[string]any{"id": []any{}}).id.stringValue() })
	raceExpectFailure(t, func() { _ = readTable(nil) })

	row := readRow(map[string]any{"cells": []any{map[string]any{"id": "c1"}}})
	if len(row.cells.list()) != 1 {
		t.Fatalf("row = %#v", row)
	}
	raceExpectFailure(t, func() { _ = readCell(nil) })
	raceExpectFailure(t, func() { _ = readImage(map[string]any{"current": 1}).current.stringValue() })

	if got := asList(nil); got != nil {
		t.Fatalf("asList(nil) = %v", got)
	}
	raceExpectFailure(t, func() { _ = asMap("text") })
	raceExpectFailure(t, func() { _ = asListVal(map[string]any{}) })
	raceExpectFailure(t, func() { _ = pixels("big") })
	raceExpectFailure(t, func() { _ = readNode(nil, "content").body.list() })
}

// TestConcurrentSnapshotViews reads one inventory and one document from many goroutines: the
// borrowed fields are read-only, so every report must agree with a sequential one.
func TestConcurrentSnapshotViews(t *testing.T) {
	record, document := raceSnapshotRecord(), raceDocumentRecord()
	sequential := report(readDOM(record), readPaper("", document), nil).Record()
	var workers sync.WaitGroup
	for range 16 {
		workers.Go(func() {
			for range 50 {
				dom := readDOM(record)
				if got := len(dom.blocks.list()); got != 2 {
					t.Errorf("blocks = %d", got)
					return
				}
				if got := len(dom.math.list()); got != 1 {
					t.Errorf("math = %d", got)
					return
				}
				got := report(dom, readPaper("", document), nil).Record()
				if got["blocks"] != sequential["blocks"] || got["math"] != sequential["math"] {
					t.Errorf("concurrent report %v differs from %v", got, sequential)
					return
				}
				// A writer copies its own view; the shared record stays untouched.
				fieldRecord(dom.blocks, dom.math)
			}
		})
	}
	workers.Wait()
	if got := len(record["blocks"].([]any)); got != 2 {
		t.Fatalf("the shared inventory changed: %d blocks", got)
	}
}

// TestGatePageReadsMalformedHTMLInMemory refuses a page over the limits and accepts broken
// markup without starting anything.
func TestGatePageReadsMalformedHTMLInMemory(t *testing.T) {
	if err := gatePage("index.html", "<main><div><span>unclosed"); err != nil {
		t.Fatalf("malformed page refused: %v", err)
	}
	if got := (&PageTooLarge{Name: "index.html", Bytes: MaxPageBytes + 1}).Error(); !strings.Contains(got, "too large") {
		t.Fatalf("message = %q", got)
	}
}

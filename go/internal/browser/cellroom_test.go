package browser

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

// failureOf is the message a check fails with, "" when it passes.
func failureOf(check func()) (message string) {
	defer func() {
		if problem := recover(); problem != nil {
			message = problem.(stagefail.Failure).Message
		}
	}()
	check()
	return ""
}

// A column is as wide as printed or as wide as its widest entry needs, to a layout unit; a cell across columns widens them only as
// far as it needs.
func TestAColumnIsAsWideAsPrintedOrAsItsEntriesNeed(t *testing.T) {
	entry := func(column, count int, width float64) roomNeed { return roomNeed{column, count, width} }
	for _, test := range []struct {
		name          string
		first, second float64
		needs         []roomNeed
		want          string
	}{
		{"as printed", 40, 60, []roomNeed{entry(0, 1, 30), entry(1, 1, 60)}, ""},
		{"wider for nothing", 41, 60, []roomNeed{entry(0, 1, 30)}, "Browser changed rich table width"},
		{"narrower than printed", 39, 60, nil, "Browser changed rich table width"},
		{"as wide as its entry", 55, 60, []roomNeed{entry(0, 1, 55)}, ""},
		{"narrower than its entry", 40, 60, []roomNeed{entry(0, 1, 55)}, "Browser changed rich table width"},
		{"wider than its entry", 56, 60, []roomNeed{entry(0, 1, 55)}, "Browser changed rich table width"},
		{"an entry across both", 50, 70, []roomNeed{entry(0, 2, 120)}, ""},
		{"more than an entry across both needs", 50, 71, []roomNeed{entry(0, 2, 120)}, "Browser changed rich table width"},
		{"less than an entry across both needs", 40, 60, []roomNeed{entry(0, 2, 120)}, "Browser cut a rich table cell"},
	} {
		t.Run(test.name, func(t *testing.T) {
			check := &richCheck{scale: tableScale{1, 1}, layout: &tablemodel.Layout{ColumnWidths: []any{int64(40), int64(60)}}}
			columns := []any{map[string]any{"width_sp": int64(40), "width": test.first}, map[string]any{"width_sp": int64(60), "width": test.second}}
			failure := failureOf(func() { check.verifyColumns(columns, test.needs) })
			if test.want == "" && failure != "" || !strings.Contains(failure, test.want) {
				t.Errorf("the check says %q, want %q", failure, test.want)
			}
		})
	}
}

// The check wants the printed place of a cell's first line, and no other.
func TestTheCheckWantsThePrintedPlaceOfAnEntry(t *testing.T) {
	const height, size = int64(1_101_000), int64(655_360)
	cell := map[string]any{"source_cell": int64(1), "wrap": false, "content": []any{map[string]any{"type": "text", "text": "time"}}}
	grid := map[string]any{"cells": []any{cell}, "native_fragments": []any{map[string]any{
		"glyphs": []any{map[string]any{"cell": int64(1), "baseline_sp": []any{int64(0), height}, "size_sp": size, "width_sp": size}},
		"rows":   []any{map[string]any{"origin_sp": []any{int64(0), int64(0)}, "height": height, "depth": int64(471_864), "cells": []any{map[string]any{"cell": int64(1)}}}},
	}}}
	check := &richCheck{scale: tableScale{float64(size), 16}, records: &tablemodel.TableRecords{Grid: grid}}
	for _, test := range []struct {
		vertical string
		lead     float64
		want     string
	}{
		{"top", 16 * float64(height) / float64(size), ""},
		{"top", 0, "Browser changed rich table lead"},
		{"middle", 0, "Browser changed rich cell alignment"},
	} {
		seen := readCellStyle(map[string]any{"vertical_align": test.vertical, "lead": test.lead})
		if failure := failureOf(func() { check.verifyPlace(seen, cell) }); test.want == "" && failure != "" || !strings.Contains(failure, test.want) {
			t.Errorf("%s with %v px: the check says %q, want %q", test.vertical, test.lead, failure, test.want)
		}
	}
}

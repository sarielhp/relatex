package html

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

// tableFixture is a table_grid span from a cohort paper (testdata), its fonts, glyphs and math
// left out.
func tableFixture(t *testing.T, name string) map[string]any {
	t.Helper()
	file, err := os.Open(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	span, err := canonjson.Decode(file)
	if err != nil {
		t.Fatal(err)
	}
	return asMap(span)
}

func TestRuledFirstRowIsTheHeader(t *testing.T) {
	span := tableFixture(t, "ruled-table.json")
	layout, _ := tableLayout("../../..", fetchMap(span, "grid"), nil)
	if rows := layout.HeaderRows(); !slices.Equal(rows, []int{0}) {
		t.Fatalf("header rows %v", rows)
	}
	page := testPaper(nil, nil).richTableSpan(testSpan(span))
	if strings.Count(page, `<th scope="col" `) != 2 || !strings.Contains(page, `</th>`) {
		t.Fatalf("header cells: %d", strings.Count(page, "<th "))
	}
}

// A rule after every row marks no header by itself; the words over numbers do (decision 167 amendment 3).
func TestFullyRuledGridHasNoRuleHeader(t *testing.T) {
	layout, _ := tableLayout("../../..", fetchMap(tableFixture(t, "grid-table.json"), "grid"), nil)
	if rows := layout.HeaderRows(); !slices.Equal(rows, []int{0}) || layout.HeaderSource() != tablemodel.HeaderNumeric {
		t.Fatalf("a rule after every row marks no header, numbers under words do: %v %q", rows, layout.HeaderSource())
	}
}

func TestHeaderRowsNeedText(t *testing.T) {
	span := tableFixture(t, "ruled-table.json")
	grid := fetchMap(span, "grid")
	for _, value := range fetchList(grid, "cells") {
		if cell := asMap(value); fetchInt(cell, "row") == 0 {
			cell["content"] = []any{map[string]any{"type": "image", "asset": "a"}}
		}
	}
	layout, _ := tableLayout("../../..", grid, nil)
	if rows := layout.HeaderRows(); len(rows) != 0 {
		t.Fatalf("a row of images is no header: %v", rows)
	}
}

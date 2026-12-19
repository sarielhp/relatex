package html

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/tablemodel"
)

// testGrid is a rich grid of rows x columns of one-text cells; a nested rich grid in its first
// cell, and its declared header rows, when given.
func testGrid(rows, columns int, declared []any, nested map[string]any) map[string]any {
	cells := []any{}
	for row := range rows {
		for column := range columns {
			content := []any{map[string]any{"type": "text", "text": "x"}}
			if nested != nil && row == 0 && column == 0 {
				content = append(content, map[string]any{"type": "table_grid", "id": "nested", "grid": nested})
			}
			cells = append(cells, map[string]any{"id": fmt.Sprintf("c%d-%d", row, column), "row": int64(row), "column": int64(column),
				"rowspan": int64(1), "colspan": int64(1), "alignment": "l", "vertical_align": "top", "content": content})
		}
	}
	grid := map[string]any{"schema_version": tablemodel.Version, "row_count": int64(rows), "column_count": int64(columns), "cells": cells}
	if declared != nil {
		grid["declared_header_rows"] = declared
	}
	return grid
}

func tableSpan(id string, grid map[string]any) map[string]any {
	return map[string]any{"id": id, "type": "table_grid", "grid": grid}
}

// opener is the page's first table start tag.
func opener(page string) string {
	start := strings.Index(page, "<table")
	end := strings.Index(page[start:], ">")
	return page[start : start+end]
}

// A 1x1 grid nested in a cell (makecell's or multirowcell's tabular) is written role="presentation",
// so a reader announces no layout table as data; the 2x2 grid holding it stays a data table.
func TestNestedLayoutGridIsPresentational(t *testing.T) {
	paper := testPaper(nil, nil)
	page := paper.richTableSpan(testSpan(tableSpan("outer", testGrid(2, 2, nil, testGrid(1, 1, nil, nil)))))
	if strings.HasPrefix(opener(page), `<table role="presentation"`) {
		t.Errorf("the 2x2 grid is no layout: %s", opener(page))
	}
	_, inner, ok := strings.Cut(page, "<table")
	if !ok {
		t.Fatalf("no table in %s", page)
	}
	nested := strings.Index(inner, "<table")
	if nested < 0 {
		t.Fatalf("no nested table in %s", inner)
	}
	inner = inner[nested:] // the nested grid, after the outer one
	if !strings.HasPrefix(opener(inner), `<table role="presentation"`) {
		t.Errorf("the nested 1x1 grid is a layout: %s", opener(inner))
	}
	if strings.Count(page, `role="presentation"`) != 1 {
		t.Errorf("presentation roles = %d", strings.Count(page, `role="presentation"`))
	}
}

// A top-level table of one column (papers/0060's 6x1 author block) is presumed a layout too.
func TestTopLevelLayoutGridIsPresentational(t *testing.T) {
	page := testPaper(nil, nil).richTableSpan(testSpan(tableSpan("authors", testGrid(6, 1, nil, nil))))
	if !strings.HasPrefix(opener(page), `<table role="presentation"`) {
		t.Errorf("the 6x1 grid is a layout: %s", opener(page))
	}
}

// A one-row grid whose row is a header row is a data table: the accessibility report counts its
// header, not a presumed layout.
func TestHeaderRowGridIsNoLayout(t *testing.T) {
	page := testPaper(nil, nil).richTableSpan(testSpan(tableSpan("header", testGrid(1, 3, []any{int64(0)}, nil))))
	if strings.Contains(opener(page), "role=") {
		t.Errorf("a grid with a header row is no layout: %s", opener(page))
	}
}

func TestDataGridIsNoLayout(t *testing.T) {
	page := testPaper(nil, nil).richTableSpan(testSpan(tableSpan("data", testGrid(3, 3, nil, nil))))
	if strings.Contains(opener(page), "role=") {
		t.Errorf("the 3x3 grid is no layout: %s", opener(page))
	}
}

func TestOnlyCanonicalNamedCellsReceiveFragments(t *testing.T) {
	p := testPaper(nil, map[string]any{"c0-1": map[string]any{"id": "c0-1", "type": "table_cell"}})
	for _, headers := range [][]any{nil, {int64(0)}} {
		span := testSpan(tableSpan("grid", testGrid(2, 2, headers, nil)))
		p.repeatCopy = false
		page := p.richTableSpan(span)
		tag := "td"
		if headers != nil {
			tag = "th"
		}
		if strings.Count(page, `id="c0-1"`) != 1 || !strings.Contains(page, "<"+tag+` id="c0-1" tabindex="-1"`) || strings.Contains(page, ` id="c0-0"`) {
			t.Fatal(page)
		}
		p.repeatCopy = true
		if repeated := p.richTableSpan(span); strings.Contains(repeated, `id="c0-1"`) || strings.Contains(repeated, `tabindex=`) {
			t.Fatal("repeated fragment", repeated)
		}
	}
}

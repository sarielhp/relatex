// Package inline is the Go port of Relatex::PaperInline: a single semantic inline walk for
// ordinary blocks and owned rich table cells.
package inline

import (
	"fmt"
	"slices"

	"github.com/sarielhp/relatex/internal/rubynum"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

// Flat is PaperInline.flat: the spans of content with each table grid replaced by its
// cells' content, in row and column order (presentation: in display order, a repeated
// header row once per page it prints on).
func Flat(root string, content []any, presentation bool) []map[string]any {
	return flat(root, content, presentation, tablemodel.RowPrint{})
}

func flat(root string, content []any, presentation bool, at tablemodel.RowPrint) []map[string]any {
	result := []map[string]any{}
	for _, value := range content {
		span := asObj(value)
		if span["type"] != "table_grid" {
			result = append(result, span)
			continue
		}
		rows, _ := tableRows(root, span, presentation, at)
		for _, row := range rows {
			for _, cell := range row.cells {
				result = append(result, flat(root, fetchArray(cell, "content"), presentation, row.at)...)
			}
		}
	}
	return result
}

// Cells are a table grid span's cells, as Flat walks them: RichTable#rows flattened, or
// with presentation and a rich grid RichTableLayout#display_rows' cells.
func Cells(root string, span map[string]any, presentation bool) []map[string]any {
	result := []map[string]any{}
	rows, _ := tableRows(root, span, presentation, tablemodel.RowPrint{})
	for _, row := range rows {
		result = append(result, row.cells...)
	}
	return result
}

// shownRow is one row of a table as the walk meets it, its cells as their records.
type shownRow struct {
	cells []map[string]any
	copy  bool
	at    tablemodel.RowPrint
}

// tableRows are a table grid span's rows in the print at of an enclosing repeated row
// (tablemodel.RowPrint.ShownRows), printed with presentation and a rich grid, and the print that
// shows the table.
func tableRows(root string, span map[string]any, presentation bool, at tablemodel.RowPrint) ([]shownRow, tablemodel.RowPrint) {
	grid := fetchObj(span, "grid")
	table, records := readTable(root, grid)
	rows, own, err := at.ShownRows(table, presentation && grid["schema_version"] == tablemodel.Version)
	if err != nil {
		panic(err)
	}
	result := make([]shownRow, len(rows))
	for index, row := range rows {
		result[index] = shownRow{copy: row.Copy, at: row.At}
		for _, cell := range row.Cells {
			result[index].cells = append(result[index].cells, records.CellRecord(cell.ID))
		}
	}
	return result, own
}

func readTable(root string, grid map[string]any) (*tablemodel.Table, *tablemodel.TableRecords) {
	table, records, err := tablemodel.ReadTable(root, grid, nil)
	if err != nil {
		panic(err)
	}
	return table, records
}

// Shown is a span as the page shows it (Flat with presentation): Repeat when it is in a copy of a
// rich table row a later page sets again (a longtable head or foot), which has no ids.
type Shown struct {
	Span   map[string]any
	Repeat bool
}

// FlatShown is Flat with presentation, each span with whether it is in a repeated row's copy.
func FlatShown(root string, content []any) []Shown {
	result := []Shown{}
	WalkShown(root, content, func(span map[string]any, repeat bool, _ tablemodel.RowPrint) {
		if span["type"] != "table_grid" {
			result = append(result, Shown{span, repeat})
		}
	})
	return result
}

// WalkShown visits the spans of content as the page shows them: whether each is in a repeated row's
// copy and the print that holds it, for a table grid the print that shows it (RowPrint.Of).
func WalkShown(root string, content []any, visit func(span map[string]any, repeat bool, at tablemodel.RowPrint)) {
	walkShown(root, content, false, tablemodel.RowPrint{}, visit)
}

func walkShown(root string, content []any, repeat bool, at tablemodel.RowPrint, visit func(map[string]any, bool, tablemodel.RowPrint)) {
	for _, value := range content {
		span := asObj(value)
		if span["type"] != "table_grid" {
			visit(span, repeat, at)
			continue
		}
		rows, own := tableRows(root, span, true, at)
		visit(span, repeat, own)
		for _, row := range rows {
			for _, cell := range row.cells {
				walkShown(root, fetchArray(cell, "content"), repeat || row.copy, row.at, visit)
			}
		}
	}
}

// OfType are the spans of one type in a content list, those in the cells of its table grids too, in
// the order the lists hold them (cells as the grid lists them, nested tables included).
func OfType(content []any, kind string) []map[string]any {
	return appendOfType(nil, content, kind)
}

func appendOfType(spans []map[string]any, content []any, kind string) []map[string]any {
	for _, value := range content {
		span := asObj(value)
		switch span["type"] {
		case kind:
			spans = append(spans, span)
		case "table_grid":
			grid, _ := span["grid"].(map[string]any)
			cells, _ := grid["cells"].([]any)
			for _, cell := range cells {
				nested, _ := asObj(cell)["content"].([]any)
				spans = appendOfType(spans, nested, kind)
			}
		}
	}
	return spans
}

// Deep is PaperInline.deep: every span, table grids included, then the content of each
// rich cell in row and column order, nested tables' cells too. The image an author's QED mark shows (decision 176)
// follows its symbol.
func Deep(content []any) []map[string]any {
	result := []map[string]any{}
	if err := WalkDeep(content, func(span map[string]any) { result = append(result, span) }); err != nil {
		panic(err)
	}
	return result
}

// WalkDeep visits all spans in the same order as Deep and returns malformed-record errors.
func WalkDeep(content []any, visit func(map[string]any)) error {
	for _, value := range content {
		span, ok := value.(map[string]any)
		if !ok {
			return stagefail.Failure{Message: fmt.Sprintf("expected an object, got %T", value)}
		}
		visit(span)
		if mark, ok := span["image"].(map[string]any); ok && span["type"] == "symbol" {
			visit(mark)
		}
		if span["type"] != "table_grid" {
			continue
		}
		grid, _ := span["grid"].(map[string]any)
		if grid["schema_version"] == tablemodel.Version {
			if err := walkCellSpans(grid, visit); err != nil {
				return err
			}
		}
	}
	return nil
}

func walkCellSpans(grid map[string]any, visit func(map[string]any)) error {
	raw, ok := grid["cells"]
	if !ok {
		return stagefail.Failure{Message: `key not found: "cells"`, Lookup: true}
	}
	values, ok := raw.([]any)
	if !ok {
		return stagefail.Failure{Message: fmt.Sprintf("expected an array, got %T", raw)}
	}
	cells := make([]map[string]any, 0, len(values))
	for _, value := range values {
		cell, ok := value.(map[string]any)
		if !ok {
			return stagefail.Failure{Message: fmt.Sprintf("expected an object, got %T", value)}
		}
		cells = append(cells, cell)
	}
	slices.SortStableFunc(cells, compareCells)
	for _, cell := range cells {
		content, _ := cell["content"].([]any)
		if err := WalkDeep(content, visit); err != nil {
			return err
		}
	}
	return nil
}

func compareCells(a, b map[string]any) int {
	for _, key := range []string{"row", "column"} {
		left, _ := rubynum.Number(a[key])
		right, _ := rubynum.Number(b[key])
		if left != right {
			if left < right {
				return -1
			}
			return 1
		}
	}
	return 0
}

// Contents is the content list of spans.
func Contents(spans []map[string]any) []any {
	result := make([]any, len(spans))
	for index, span := range spans {
		result[index] = span
	}
	return result
}

func asObj(value any) map[string]any {
	m, ok := value.(map[string]any)
	if !ok {
		stagefail.Fail("expected an object, got %T", value)
	}
	return m
}

func fetchField(m map[string]any, key string) any {
	value, ok := m[key]
	if !ok {
		panic(stagefail.Failure{Message: fmt.Sprintf("key not found: %q", key), Lookup: true})
	}
	return value
}

func fetchObj(m map[string]any, key string) map[string]any { return asObj(fetchField(m, key)) }

func fetchArray(m map[string]any, key string) []any {
	value := fetchField(m, key)
	list, ok := value.([]any)
	if !ok {
		stagefail.Fail("expected an array, got %T", value)
	}
	return list
}

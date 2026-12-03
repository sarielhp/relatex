// Package inline is the Go port of Relatex::PaperInline: a single semantic inline walk for
// ordinary blocks and owned rich table cells.
package inline

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/sarielhp/relatex/internal/rubynum"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

// Flat is PaperInline.flat: the spans of content with each table grid replaced by its
// cells' content, in row and column order (presentation: in display order, a repeated
// header row once per page it prints on).
func Flat(root string, content []any, presentation bool) []map[string]any {
	result := []map[string]any{}
	for _, value := range content {
		span := asObj(value)
		if span["type"] != "table_grid" {
			result = append(result, span)
			continue
		}
		for _, cell := range Cells(root, span, presentation) {
			result = append(result, Flat(root, fetchArray(cell, "content"), presentation)...)
		}
	}
	return result
}

// Cells are a table grid span's cells, as Flat walks them: RichTable#rows flattened, or
// with presentation and a rich grid RichTableLayout#display_rows' cells.
func Cells(root string, span map[string]any, presentation bool) []map[string]any {
	grid := fetchObj(span, "grid")
	table, records := readTable(root, grid)
	rows := table.Rows
	if presentation && grid["schema_version"] == tablemodel.Version {
		rows, _ = displayRowCopies(grid, rows)
	}
	result := []map[string]any{}
	for _, row := range rows {
		for _, cell := range row {
			result = append(result, records.CellRecord(cell.ID))
		}
	}
	return result
}

func readTable(root string, grid map[string]any) (*tablemodel.Table, *tablemodel.TableRecords) {
	table, records, err := tablemodel.ReadTable(root, grid, nil)
	if err != nil {
		panic(err)
	}
	return table, records
}

// Shown is a span as the page shows it (Flat with presentation): Repeat when it is in a copy of a
// rich table row that a later page sets again (a display row's occurrence past the first, a
// longtable head or foot), which the page writes without ids.
type Shown struct {
	Span   map[string]any
	Repeat bool
}

// FlatShown is Flat with presentation, each span with whether it is in a repeated row's copy.
func FlatShown(root string, content []any) []Shown {
	return appendShown(root, nil, content, false)
}

func appendShown(root string, result []Shown, content []any, repeat bool) []Shown {
	for _, value := range content {
		span := asObj(value)
		if span["type"] != "table_grid" {
			result = append(result, Shown{span, repeat})
			continue
		}
		grid := fetchObj(span, "grid")
		table, records := readTable(root, grid)
		rows := table.Rows
		copies := make([]bool, len(rows))
		if grid["schema_version"] == tablemodel.Version {
			rows, copies = displayRowCopies(grid, rows)
		}
		for index, row := range rows {
			for _, cell := range row {
				result = appendShown(root, result, fetchArray(records.CellRecord(cell.ID), "content"), repeat || copies[index])
			}
		}
	}
	return result
}

// displayRowCopies returns the rows in printed fragment order and whether each is a copy.
func displayRowCopies(grid map[string]any, rows [][]*tablemodel.Cell) ([][]*tablemodel.Cell, []bool) {
	fragments, _ := grid["native_fragments"].([]any)
	if len(fragments) == 0 {
		return rows, make([]bool, len(rows))
	}
	result, copies, printed := [][]*tablemodel.Cell{}, []bool{}, map[int64]bool{}
	for _, fragment := range fragments {
		for _, native := range fetchArray(asObj(fragment), "rows") {
			row := fetchIntVal(asObj(native), "row")
			if row < 0 || row >= int64(len(rows)) {
				panic(stagefail.Failure{Message: "index " + itoa(row) + " outside of array bounds: " + itoa(-int64(len(rows))) + "..." +
					itoa(int64(len(rows))), Lookup: true})
			}
			result, copies = append(result, rows[row]), append(copies, printed[row])
			printed[row] = true
		}
	}
	return result, copies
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

func fetchIntVal(m map[string]any, key string) int64 {
	value := fetchField(m, key)
	number, ok := value.(int64)
	if !ok {
		stagefail.Fail("expected an integer, got %T", value)
	}
	return number
}

func itoa(value int64) string { return strconv.FormatInt(value, 10) }

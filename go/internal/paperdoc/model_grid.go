package paperdoc

import (
	"cmp"
	"slices"

	"github.com/sarielhp/relatex/internal/tablemodel"
)

// Grid is a table grid (tablemodel): its shape, its cells, whose content is spans, and the fields tablemodel owns.
type Grid struct {
	SchemaVersion         *string
	RowCount, ColumnCount *int64
	HeaderRows            []int64
	// Cells is nil when the grid has no list of cells.
	Cells []*Cell
	Extra map[string]any
}

// CellsInReadingOrder is a copy of the grid's cells by row, then column.
func (grid *Grid) CellsInReadingOrder() []*Cell {
	at := func(value *int64) int64 {
		if value == nil {
			return 0
		}
		return *value
	}
	cells := slices.Clone(grid.Cells)
	slices.SortStableFunc(cells, func(a, b *Cell) int {
		return cmp.Or(cmp.Compare(at(a.Row), at(b.Row)), cmp.Compare(at(a.Column), at(b.Column)))
	})
	return cells
}

// Cell is one grid cell: its id, place and span, role and alignment, content, and the cell blocks it holds.
type Cell struct {
	ID                            *string
	Row, Column, Rowspan, Colspan *int64
	Role, Alignment               *string
	Children                      []string
	Content                       []*Span
	Extra                         map[string]any
}

// Rich reports whether the grid has the current tablemodel shape (rich cells).
func (grid *Grid) Rich() bool {
	return grid != nil && grid.SchemaVersion != nil && *grid.SchemaVersion == tablemodel.Version
}

// GridFromMap reads a grid.
func GridFromMap(m map[string]any) *Grid { return gridFromFields(newFields(m)) }

func gridFromFields(f *fields) *Grid {
	grid := &Grid{SchemaVersion: take[string](f, "schema_version"), RowCount: take[int64](f, "row_count"),
		ColumnCount: take[int64](f, "column_count"), HeaderRows: f.ints("header_rows")}
	if cells, ok := f.rest["cells"].([]any); ok && allMaps(cells) {
		grid.Cells = make([]*Cell, len(cells))
		for index, value := range cells {
			cell, isMap := value.(map[string]any)
			if !isMap {
				fail("expected a grid cell object, got %T", value)
			}
			grid.Cells[index] = CellFromMap(cell)
		}
		delete(f.rest, "cells")
	}
	grid.Extra = f.extra()
	return grid
}

func allMaps(values []any) bool {
	for _, value := range values {
		if _, ok := value.(map[string]any); !ok {
			return false
		}
	}
	return true
}

// CellFromMap reads a grid cell.
func CellFromMap(m map[string]any) *Cell { return cellFromFields(newFields(m)) }

func cellFromFields(f *fields) *Cell {
	cell := &Cell{ID: take[string](f, "id"), Row: take[int64](f, "row"), Column: take[int64](f, "column"),
		Rowspan: take[int64](f, "rowspan"), Colspan: take[int64](f, "colspan"), Role: take[string](f, "role"),
		Alignment: take[string](f, "alignment"), Children: f.strings("children")}
	if content, ok := f.rest["content"].([]any); ok && allMaps(content) {
		cell.Content = spansFromList(content)
		delete(f.rest, "content")
	}
	cell.Extra = f.extra()
	return cell
}

// Map is the grid as its JSON object.
func (grid *Grid) Map() map[string]any {
	m := map[string]any{}
	set(m, "schema_version", grid.SchemaVersion)
	set(m, "row_count", grid.RowCount)
	set(m, "column_count", grid.ColumnCount)
	if grid.HeaderRows != nil {
		m["header_rows"] = anyList(grid.HeaderRows)
	}
	if grid.Cells != nil {
		cells := make([]any, len(grid.Cells))
		for index, cell := range grid.Cells {
			cells[index] = cell.Map()
		}
		m["cells"] = cells
	}
	return withExtra(m, grid.Extra)
}

// Map is the cell as its JSON object.
func (cell *Cell) Map() map[string]any {
	m := map[string]any{}
	set(m, "id", cell.ID)
	set(m, "row", cell.Row)
	set(m, "column", cell.Column)
	set(m, "rowspan", cell.Rowspan)
	set(m, "colspan", cell.Colspan)
	set(m, "role", cell.Role)
	set(m, "alignment", cell.Alignment)
	if cell.Children != nil {
		m["children"] = anyList(cell.Children)
	}
	if cell.Content != nil {
		m["content"] = spansToList(cell.Content)
	}
	return withExtra(m, cell.Extra)
}

// deepSpans is inline.Deep on typed spans: every span, then a symbol's image, then the content of each rich cell in
// row and column order, nested tables' cells too.
func deepSpans(content []*Span) []*Span {
	result := []*Span{}
	for _, span := range content {
		result = append(result, span)
		if span.Image != nil && span.Type == "symbol" {
			result = append(result, span.Image)
		}
		if span.Type != "table_grid" || !span.Grid.Rich() {
			continue
		}
		cells := slices.Clone(span.Grid.Cells)
		slices.SortStableFunc(cells, func(a, b *Cell) int {
			if order := cmp.Compare(intOr(a.Row), intOr(b.Row)); order != 0 {
				return order
			}
			return cmp.Compare(intOr(a.Column), intOr(b.Column))
		})
		for _, cell := range cells {
			result = append(result, deepSpans(cell.Content)...)
		}
	}
	return result
}

// spansOfType is inline.OfType on typed spans: the spans of one type, those in the cells of table grids too, in the
// order the lists hold them.
func spansOfType(content []*Span, kind string) []*Span {
	result := []*Span{}
	for _, span := range content {
		switch {
		case span.Type == kind:
			result = append(result, span)
		case span.Type == "table_grid" && span.Grid != nil:
			for _, cell := range span.Grid.Cells {
				result = append(result, spansOfType(cell.Content, kind)...)
			}
		}
	}
	return result
}

func intOr(value *int64) int64 {
	if value == nil {
		return 0
	}
	return *value
}

// textOf is an optional string's text ("" when absent).
func textOf(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

// keep keeps a value the model does not type in the node's extra keys.
func (node *Node) keep(key string, value any) {
	keepField(&node.Extra, key, value)
}

// nodesFromMap reads node objects into typed nodes, for the rules the builder and the validation share.
func nodesFromMap(nodes map[string]any) map[string]*Node {
	result := make(map[string]*Node, len(nodes))
	for id, value := range nodes {
		if node, ok := value.(map[string]any); ok {
			result[id] = NodeFromMap(node)
		}
	}
	return result
}

func identityFromMap(identity map[string]any) Identity {
	g := newFields(identity)
	return Identity{ID: take[string](g, "id"), InputSHA256: g.str("input_sha256"), Extra: g.extra()}
}

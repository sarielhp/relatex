package htmlkit

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

// TableHeaderMap assigns DOM id and headers attributes for spanning headers so HTML
// emission and browser verification share one exact contract.
type TableHeaderMap struct {
	IDs     map[string]string
	Headers map[string]string
}

// BuildTableHeaderMap links cells to multi-tier column labels and to row
// labels that span several rows in a single body.
func BuildTableHeaderMap(tableID string, display []tablemodel.DisplayRow, layout *tablemodel.Layout, isTableCell func(string) bool) *TableHeaderMap {
	if tableID == "" || !needsHeaderIDs(layout) {
		return nil
	}
	var colHeaders, rowHeaders []*tablemodel.Cell
	ids := map[string]string{}
	for _, entry := range display {
		if entry.Occurrence != 0 {
			continue
		}
		for _, cell := range entry.Cells {
			scope := layout.CellScope(cell)
			if scope == "" {
				continue
			}
			ids[cell.ID] = headerCellDOMID(tableID, cell.ID, isTableCell)
			if scope == tablemodel.ScopeColumn {
				colHeaders = append(colHeaders, cell)
			} else if scope == tablemodel.ScopeRow {
				rowHeaders = append(rowHeaders, cell)
			}
		}
	}
	if len(ids) == 0 {
		return nil
	}
	headers := map[string]string{}
	for _, entry := range display {
		for _, cell := range entry.Cells {
			if list := associatedHeaderIDs(cell, layout.CellScope(cell), headersOver(layout, cell, colHeaders), rowHeaders, ids); list != "" {
				headers[cell.ID] = list
			}
		}
	}
	return &TableHeaderMap{IDs: ids, Headers: headers}
}

// headersOver are the column headers of the head the cell stands under, when the table sets its head again further down.
func headersOver(layout *tablemodel.Layout, cell *tablemodel.Cell, headers []*tablemodel.Cell) []*tablemodel.Cell {
	start, own := layout.HeadStart(cell.Row), []*tablemodel.Cell{}
	for _, header := range headers {
		if layout.HeadStart(header.Row) == start {
			own = append(own, header)
		}
	}
	return own
}

// CellAttrs formats the id and headers HTML attributes for one cell.
func (m *TableHeaderMap) CellAttrs(hasAnchor bool, cellID string, repeatCopy bool) string {
	if m == nil {
		return ""
	}
	var out strings.Builder
	if !hasAnchor && !repeatCopy {
		if id := m.IDs[cellID]; id != "" {
			out.WriteString(`id="` + Escape(id) + `" `)
		}
	}
	if headers := m.Headers[cellID]; headers != "" {
		out.WriteString(`headers="` + Escape(headers) + `" `)
	}
	return out.String()
}

func needsHeaderIDs(layout *tablemodel.Layout) bool {
	multiTier := len(layout.HeaderRows()) >= 2
	for _, cell := range layout.Model.Data.Cells {
		if cell.Rowspan <= 1 && cell.Colspan <= 1 {
			continue
		}
		scope := layout.CellScope(cell)
		if scope == tablemodel.ScopeRow && cell.Rowspan > 1 || scope == tablemodel.ScopeColumn && multiTier {
			return true
		}
	}
	return false
}

func headerCellDOMID(tableID, cellID string, isTableCell func(string) bool) string {
	if isTableCell != nil && isTableCell(cellID) {
		return cellID
	}
	return tableID + "-" + cellID
}

func associatedHeaderIDs(cell *tablemodel.Cell, scope string, colHeaders, rowHeaders []*tablemodel.Cell, ids map[string]string) string {
	var refs []string
	switch scope {
	case "":
		refs = appendCoveringIDs(refs, colHeaders, ids, func(h *tablemodel.Cell) bool {
			return spansOverlap(cell.Column, cell.Colspan, h.Column, h.Colspan)
		})
		refs = appendCoveringIDs(refs, rowHeaders, ids, func(h *tablemodel.Cell) bool {
			return spansOverlap(cell.Row, cell.Rowspan, h.Row, h.Rowspan)
		})
	case tablemodel.ScopeColumn:
		refs = appendCoveringIDs(refs, colHeaders, ids, func(h *tablemodel.Cell) bool {
			return h.Row+h.Rowspan <= cell.Row && spansOverlap(cell.Column, cell.Colspan, h.Column, h.Colspan)
		})
	default:
		return ""
	}
	return strings.Join(refs, " ")
}

func appendCoveringIDs(refs []string, candidates []*tablemodel.Cell, ids map[string]string, match func(*tablemodel.Cell) bool) []string {
	for _, h := range candidates {
		if !match(h) {
			continue
		}
		if id := ids[h.ID]; id != "" && !slices.Contains(refs, id) {
			refs = append(refs, id)
		}
	}
	return refs
}

func spansOverlap(startA, lenA, startB, lenB int64) bool {
	return startA < startB+lenB && startB < startA+lenA
}

// RichTableSectionBounds returns the leading thead end and trailing tfoot start indices for a
// rich table's display rows without splitting any cell's rowspan across a section boundary.
func RichTableSectionBounds(display []tablemodel.DisplayRow, layoutHeaders []int, headerRows, footerRows []any) (headEnd, footStart int) {
	isHead := func(entry tablemodel.DisplayRow) bool {
		return slices.Contains(layoutHeaders, entry.Row) || rowIndexIn(headerRows, entry.Row)
	}
	isFoot := func(entry tablemodel.DisplayRow) bool {
		return entry.Role == "repeat_foot" || entry.Role == "last_foot" || rowIndexIn(footerRows, entry.Row)
	}
	headEnd = 0
	for headEnd < len(display) && isHead(display[headEnd]) {
		headEnd++
	}
	for headEnd > 0 && rowBoundaryCrossed(display, 0, headEnd) {
		headEnd--
	}
	footStart = len(display)
	for footStart > headEnd && isFoot(display[footStart-1]) {
		footStart--
	}
	for footStart < len(display) && rowBoundaryCrossed(display, headEnd, footStart) {
		footStart++
	}
	return headEnd, footStart
}

func rowIndexIn(values []any, row int) bool {
	return slices.ContainsFunc(values, func(value any) bool { return canonjson.Equal(value, int64(row)) })
}

func rowBoundaryCrossed(display []tablemodel.DisplayRow, start, end int) bool {
	if end <= start || end >= len(display) {
		return false
	}
	limit := display[end-1].Row + 1
	for _, entry := range display[start:end] {
		for _, cell := range entry.Cells {
			if int(cell.Row)+int(cell.Rowspan) > limit {
				return true
			}
		}
	}
	return false
}

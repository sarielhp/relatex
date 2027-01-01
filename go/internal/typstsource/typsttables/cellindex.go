package typsttables

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/contrast"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
)

// presentCells indexes a row's cells by column and records the column ranges
// their rowspans cover in the rows below, including inserted hFake rows inside
// each span.
func presentCells(cells []*paperdoc.Cell, final int, body *tableBody, coveredBy map[int][][2]int) map[int]*paperdoc.Cell {
	present := map[int]*paperdoc.Cell{}
	for _, cell := range cells {
		start := ReqInt(cell.Column, "column")
		present[start] = cell
		row := ReqInt(cell.Row, "row")
		span := ReqInt(cell.Rowspan, "rowspan")
		if body != nil {
			span += body.fakeRowsInSpan(row, span)
		}
		for offset := 1; offset < span; offset++ {
			coveredBy[final+offset] = append(coveredBy[final+offset], [2]int{start, start + ReqInt(cell.Colspan, "colspan")})
		}
	}
	return present
}

// spanCovers reports whether column lies in one of the covered spans; strictly
// inside them when interior, at their start otherwise.
func spanCovers(column int, covered [][2]int, interior bool) bool {
	for _, span := range covered {
		if span[0] <= column && column < span[1] && (!interior || span[0] < column) {
			return true
		}
	}
	return false
}

// cellHasContent reports whether a cell holds anything that shows: text, a line break, a formula, an image, a
// drawn rule, a nested grid, a reference or a note call. An empty cell has no line box of its own.
func cellHasContent(cell *paperdoc.Cell) bool {
	if cell == nil {
		return false
	}
	return slices.ContainsFunc(cell.Content, spanShows)
}

// spanShows is false for blank text, a blank symbol and a rule that draws nothing (a strut, or a colour fill).
func spanShows(span *paperdoc.Span) bool {
	if span == nil {
		return false
	}
	switch span.Type {
	case "text", "symbol":
		return span.LineBreak || span.Image != nil || span.Text != nil && strings.TrimSpace(*span.Text) != ""
	case "rule":
		return markup.DrawnRule(span) && contrast.FillOfSpan(span) == ""
	}
	return true
}

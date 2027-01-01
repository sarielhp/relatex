package typsttables

import (
	"sort"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
)

// rowGroups groups a grid's cells by row, in row order, and the row count the
// spans reach.
func rowGroups(cells []*paperdoc.Cell) (map[int][]*paperdoc.Cell, []int, int) {
	groups := map[int][]*paperdoc.Cell{}
	order := []int{}
	maxRow := 0
	for _, cell := range cells {
		row := ReqInt(cell.Row, "row")
		if _, ok := groups[row]; !ok {
			order = append(order, row)
		}
		groups[row] = append(groups[row], cell)
		maxRow = max(maxRow, row+ReqInt(cell.Rowspan, "rowspan"))
	}
	sort.Ints(order)
	return groups, order, maxRow
}

// tableRows writes the grid's rows, with the body's rule lines before the row each
// stands at and its inserted empty rows and columns in their places. A nil body
// writes the rows bare (the no-rule shape, header rule included by the caller).
// headerRows names the rows wrapped in table.header(repeat: true, ...); nil
// leaves the rows unwrapped.
func tableRows(ctx *core.Ctx, env core.Env, cells []*paperdoc.Cell, columns, head int, headerRows []int, body *tableBody, geometry *tableGeometry) []string {
	groups, order, maxRow := rowGroups(cells)
	if body == nil {
		return bareRows(ctx, env, groups, order, columns, head, contiguousRuns(headerRows), geometry)
	}
	return ruledRows(ctx, env, groups, columns, maxRow, body, finalHeaderRuns(headerRows, body))
}

// rowPiece is one final row's emitted lines (rule lines and its cell line),
// tagged with its final row index for header grouping.
type rowPiece struct {
	row   int
	lines []string
}

// contiguousRuns groups sorted row indexes into inclusive [start, end] runs of
// consecutive rows.
func contiguousRuns(rows []int) [][2]int {
	runs := [][2]int{}
	for _, row := range rows {
		if last := len(runs) - 1; last >= 0 && runs[last][1]+1 == row {
			runs[last][1] = row
		} else {
			runs = append(runs, [2]int{row, row})
		}
	}
	return runs
}

// finalHeaderRuns maps header original row indexes to inclusive final row
// ranges, including inserted rows between header rows and those of the lines over the first one.
func finalHeaderRuns(rows []int, body *tableBody) [][2]int {
	valid := []int{}
	for _, row := range rows {
		if row >= 0 && row < body.origRows {
			valid = append(valid, row)
		}
	}
	runs := contiguousRuns(valid)
	for index := range runs {
		under := runs[index][1] + 1
		if body.headEndsDouble {
			under++ // the row inserted between the two lines is the head's
		}
		runs[index][0] += body.rowShiftBelow(runs[index][0])
		runs[index][1] += body.rowShiftBelow(under)
	}
	return runs
}

// headerRunAt is the run index holding row, or -1.
func headerRunAt(runs [][2]int, row int) int {
	for index, run := range runs {
		if run[0] <= row && row <= run[1] {
			return index
		}
	}
	return -1
}

// assembleRowPieces emits the row pieces, wrapping each header run in
// table.header(repeat: true, ...). The rows over the first run, a longtable's caption, are a header printed once: Typst breaks no
// page between a header and the row after it (papers6/0622: the caption at the foot of a page, its table on the next).
func assembleRowPieces(pieces []rowPiece, runs [][2]int) []string {
	result := []string{}
	index, repeated := 0, "repeat: true"
	if len(runs) > 0 {
		over := []string{}
		for ; index < len(pieces) && pieces[index].row < runs[0][0]; index++ {
			over = append(over, pieces[index].lines...)
		}
		if len(over) > 0 {
			result = append(result, "table.header(repeat: false,\n    "+strings.Join(over, "\n    ")+"\n  ),")
			repeated = "repeat: true, level: 2"
		}
	}
	for index < len(pieces) {
		run := headerRunAt(runs, pieces[index].row)
		if run < 0 {
			result = append(result, pieces[index].lines...)
			index++
			continue
		}
		group := []string{}
		for index < len(pieces) && headerRunAt(runs, pieces[index].row) == run {
			group = append(group, pieces[index].lines...)
			index++
		}
		result = append(result, "table.header("+repeated+",\n    "+strings.Join(group, "\n    ")+"\n  ),")
	}
	return result
}

// bareRows is the no-rule shape: each row's cells, padded to the column count,
// with a rule under the header rows.
func bareRows(ctx *core.Ctx, env core.Env, groups map[int][]*paperdoc.Cell, order []int, columns, head int, headerRuns [][2]int, geometry *tableGeometry) []string {
	covered := map[int]int{}
	pieces := []rowPiece{}
	for _, row := range order {
		used := covered[row]
		for _, cell := range groups[row] {
			used += ReqInt(cell.Colspan, "colspan")
		}
		for _, cell := range groups[row] {
			for offset := 1; offset < ReqInt(cell.Rowspan, "rowspan"); offset++ {
				covered[row+offset] += ReqInt(cell.Colspan, "colspan")
			}
		}
		parts := []string{}
		for _, cell := range groups[row] {
			parts = append(parts, tableCellSpan(ctx, env, cell, 0, 0, "", geometry))
		}
		for range max(columns-used, 0) {
			parts = append(parts, emptyCellArg(geometry, row))
		}
		line := strings.Join(parts, ", ")
		lines := []string{}
		if row == head && head > 0 {
			lines = append(lines, "table.hline(),")
		}
		lines = append(lines, line+",")
		pieces = append(pieces, rowPiece{row: row, lines: lines})
	}
	return assembleRowPieces(pieces, headerRuns)
}

// origOfFinal is the original row a final row holds: the inserted rows stand
// before the rows they follow.
func (body *tableBody) origOfFinal(final int) int {
	row := final
	for at := range body.fakeRows {
		if at < final {
			row--
		}
	}
	return row
}

// ruledRows sweeps the final rows of a ruled table: its rule lines, its inserted
// empty rows, and each original row with its inserted columns and the parts of
// rowspans from above left to the cells that cover them.
func ruledRows(ctx *core.Ctx, env core.Env, groups map[int][]*paperdoc.Cell, columns, maxRow int, body *tableBody, headerRuns [][2]int) []string {
	origRows := max(maxRow, body.origRows)
	coveredBy := map[int][][2]int{} // final row -> covered original column intervals
	pieces := []rowPiece{}
	for final := 0; final <= body.finalRows; final++ {
		lines := ruledRowLines(ctx, env, groups, columns, origRows, final, coveredBy, body)
		if len(lines) > 0 {
			pieces = append(pieces, rowPiece{row: final, lines: lines})
		}
	}
	return assembleRowPieces(pieces, headerRuns)
}

// ruledRowLines emits one final row's rule lines and cell line: the final
// row after the last original row carries only trailing rule lines.
func ruledRowLines(ctx *core.Ctx, env core.Env, groups map[int][]*paperdoc.Cell, columns, origRows, final int, coveredBy map[int][][2]int, body *tableBody) []string {
	lines := []string{}
	for _, line := range body.before[final] {
		lines = append(lines, line+",")
	}
	if final == body.finalRows {
		return lines
	}
	if body.fakeRows[final] {
		// A cell Typst would place in a column a rowspan from above covers
		// spills the row's remaining cells into later rows; emit only the
		// uncovered columns, and nothing when a span covers them all.
		if line := fakeRowLine(body, final, coveredBy[final]); line != "" {
			lines = append(lines, line+",")
		}
		return lines
	}
	row := body.origOfFinal(final)
	if row >= origRows {
		return lines
	}
	// A row every column of which a rowspan from above covers prints no cells: an empty
	// entry would be a bare comma (papers6/0496: a second header row under \multirow cells).
	if cells := ruledRow(ctx, env, groups[row], coveredBy[final], columns, body, final, coveredBy); cells != "" {
		lines = append(lines, cells+",")
	}
	return lines
}

// fakeRowLine is one inserted empty row: a plain empty cell per final column
// a rowspan from above does not cover (covered intervals are in original
// columns), or a stroked empty cell where the stroke scheme puts a rule piece
// on this row. It returns "" when a span covers every column: emitting a cell
// for a covered column would spill the row's cells into later rows.
func fakeRowLine(body *tableBody, final int, covered [][2]int) string {
	finalCovered := make([][2]int, 0, len(covered))
	for _, span := range covered {
		finalCovered = append(finalCovered, [2]int{span[0] + body.colShiftAtOrBelow(span[0]), span[1] + body.colShiftBelow(span[1])})
	}
	parts := []string{}
	for col := 0; col < body.finalCols; col++ {
		if spanCovers(col, finalCovered, false) {
			continue
		}
		if seg, ok := rowLineAt(body.rowLines[final], col); ok {
			parts = append(parts, pieceCell(seg))
			col = seg.end - 1
			continue
		}
		if seg, ok := rowStrokeAt(body.rowStrokes[final], col); ok {
			parts = append(parts, "table.cell(stroke: ("+seg.side+": "+seg.stroke+"))[ ]")
		} else {
			parts = append(parts, "[]")
		}
	}
	return strings.Join(parts, ", ")
}

// ruledRow is one original row as final cells: inserted columns as empty cells,
// rowspans from above skipped (their own cell covers them), and a spanning
// cell widened over the inserted columns inside it.
func ruledRow(ctx *core.Ctx, env core.Env, cells []*paperdoc.Cell, covered [][2]int, columns int, body *tableBody, final int, coveredBy map[int][][2]int) string {
	present := presentCells(cells, final, body, coveredBy)
	row := body.origOfFinal(final)
	parts := []string{}
	for column := 0; column < columns; column++ {
		part, last, emitted := rowColumn(ctx, env, column, row, present, covered, body)
		if emitted {
			parts = append(parts, part)
		}
		column = last
	}
	if _, ok := body.vFake[columns]; ok {
		parts = append(parts, vFakeCellArg(body, row, columns))
	}
	return strings.Join(parts, ", ")
}

// vFakeCellArg is an inserted double-rule gap column's cell in a real row,
// carrying the horizontal rule's bottom stroke when a breakable table's stroke
// scheme draws a rule across the gap.
func vFakeCellArg(body *tableBody, row, column int) string {
	if stroke := body.vFakeStrokes[[2]int{row, column}]; stroke != "" {
		return "table.cell(stroke: (bottom: " + stroke + "))[" + body.geometry.rowBox(row) + "]"
	}
	return emptyCellArg(body.geometry, row)
}

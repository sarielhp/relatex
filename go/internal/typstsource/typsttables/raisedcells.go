package typsttables

import (
	"maps"
	"math"
	"slices"
	"unicode"

	"github.com/sarielhp/relatex/internal/contrast"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/rubynum"
)

const (
	// joinedMiddle is how far from the middle of the rows it is joined over a text stands at most, in rows.
	joinedMiddle = 0.2
	// raisedEdge is how near to the edge of its row, as a share of the row, the middle of a raised text comes at least: over two
	// equal rows it is the edge itself.
	raisedEdge = 0.15
)

// raisedText is a cell of one row whose text the PDF has over the rows beside it: \multirow{-6} on the last row of a group, or a
// \raisebox by hand. middle is the middle of the text down the page, among the bands of its fragment's rows.
type raisedText struct {
	cell   *paperdoc.Cell
	row    int
	middle float64
	bands  map[int]rowBand
}

// joinRaised gives a text that stands in the middle of its own and the empty rows above or below it a cell of all these rows, in
// place of theirs. The grid it returns is a copy where a cell changes. Rows with a rule between them, of another colour, or partly
// in the head are not joined: the text stays in its own row.
func joinRaised(grid *paperdoc.Grid, cells []*paperdoc.Cell, rules []tableRule, headerRows []int) (*paperdoc.Grid, []*paperdoc.Cell) {
	texts := raisedTexts(grid, cells)
	if len(texts) == 0 {
		return grid, cells
	}
	written := writtenCells(grid)
	joined := slices.Clone(cells)
	for _, text := range texts {
		first, last, ok := text.rows(func(row int) bool {
			beside := cellAt(joined, row, text.cell)
			return beside != nil && !written[sourceCell(beside)] && len(beside.Content) == 0 && len(beside.Children) == 0 &&
				contrast.CellFillOf(beside) == contrast.CellFillOf(text.cell) &&
				slices.Contains(headerRows, row) == slices.Contains(headerRows, text.row)
		})
		if !ok || ruledBetween(rules, text.cell, first, last) {
			continue
		}
		joined = joinCells(joined, text.cell, first, last)
	}
	copied := *grid
	copied.Cells = joined
	return &copied, joined
}

// raisedTexts are the cells of one row whose letters stand, by their middle, outside that row or at its edge, and not on its baseline.
func raisedTexts(grid *paperdoc.Grid, cells []*paperdoc.Cell) []raisedText {
	texts := []raisedText{}
	turns := recordedTurns(grid)
	fragments, _ := grid.Extra["native_fragments"].([]any)
	for _, raw := range fragments {
		fragment, _ := raw.(map[string]any)
		bands, glyphs := rowBands(fragment), fragmentGlyphs(fragment)
		for _, cell := range cells {
			id, row := sourceCell(cell), ReqInt(cell.Row, "row")
			band, known := bands[row]
			if id < 0 || !known || ReqInt(cell.Rowspan, "rowspan") != 1 {
				continue
			}
			letters := slices.DeleteFunc(slices.Clone(glyphs[id]), func(glyph cellGlyph) bool { return !glyph.lettered() })
			if len(letters) == 0 {
				continue
			}
			middle, based := middleOf(letters, band.base)
			if turns[id] != 0 {
				extent := turnedExtent(fragment, id)
				middle, based = float64((extent.top+extent.bottom)/2), false
			}
			edge := float64(raisedEdge * (band.bottom - band.top))
			if !based && (middle <= band.top+edge || middle >= band.bottom-edge) {
				texts = append(texts, raisedText{cell: cell, row: row, middle: middle, bands: bands})
			}
		}
	}
	return texts
}

// lettered reports whether the glyph is a letter or a digit. A radical sign hangs from its own point and tells no line.
func (glyph *cellGlyph) lettered() bool {
	return slices.ContainsFunc([]rune(glyph.text), func(char rune) bool { return unicode.IsLetter(char) || unicode.IsDigit(char) })
}

// middleOf is the middle of level lines down the page, and whether one of them is on the baseline.
func middleOf(glyphs []cellGlyph, base float64) (middle float64, based bool) {
	upper, lower, size := math.Inf(1), math.Inf(-1), 0.0
	for _, glyph := range glyphs {
		upper, lower, size = min(upper, glyph.y), max(lower, glyph.y), max(size, glyph.size)
		based = based || math.Abs(glyph.y-base) <= atEdgeSP
	}
	return float64((upper+lower)/2) - float64(middleShare*size), based
}

// rows are the fewest rows from the text's own on, up or down over free ones, that have it in their middle.
func (text *raisedText) rows(free func(row int) bool) (first, last int, ok bool) {
	step := 1
	if own := text.bands[text.row]; text.middle < float64((own.top+own.bottom)/2) {
		step = -1
	}
	for row := text.row + step; free(row); row += step {
		first, last = min(row, text.row), max(row, text.row)
		from, starts := text.bands[first]
		to, ends := text.bands[last]
		if !starts || !ends {
			return 0, 0, false
		}
		height := float64((to.bottom - from.top) / float64(last-first+1))
		if math.Abs(text.middle-float64((from.top+to.bottom)/2)) <= float64(joinedMiddle*height) {
			return first, last, true
		}
	}
	return 0, 0, false
}

// writtenCells are the native cells that print a glyph.
func writtenCells(grid *paperdoc.Grid) map[int64]bool {
	written := map[int64]bool{}
	fragments, _ := grid.Extra["native_fragments"].([]any)
	for _, raw := range fragments {
		fragment, _ := raw.(map[string]any)
		for id := range fragmentGlyphs(fragment) {
			written[id] = true
		}
	}
	return written
}

// sourceCell is the cell's native number, -1 without one.
func sourceCell(cell *paperdoc.Cell) int64 {
	if cell == nil || cell.Extra["source_cell"] == nil {
		return -1
	}
	return int64(rubynum.Float(cell.Extra["source_cell"]))
}

// cellAt is the cell of one row in the row that covers the same columns as the given one, else nil.
func cellAt(cells []*paperdoc.Cell, row int, like *paperdoc.Cell) *paperdoc.Cell {
	at := slices.IndexFunc(cells, func(cell *paperdoc.Cell) bool {
		return ReqInt(cell.Row, "row") == row && ReqInt(cell.Column, "column") == ReqInt(like.Column, "column")
	})
	if at < 0 || ReqInt(cells[at].Rowspan, "rowspan") != 1 || ReqInt(cells[at].Colspan, "colspan") != ReqInt(like.Colspan, "colspan") {
		return nil
	}
	return cells[at]
}

// ruledBetween reports whether a level rule crosses the cell's columns inside the rows.
func ruledBetween(rules []tableRule, cell *paperdoc.Cell, first, last int) bool {
	left := ReqInt(cell.Column, "column")
	right := left + ReqInt(cell.Colspan, "colspan")
	return slices.ContainsFunc(rules, func(rule tableRule) bool {
		return rule.axis == "horizontal" && rule.y > first && rule.y <= last && rule.start < right && rule.end > left
	})
}

// joinCells puts the cell over the rows, in the place of the first one's and as high as that, and takes the cells it covers out.
func joinCells(cells []*paperdoc.Cell, own *paperdoc.Cell, first, last int) []*paperdoc.Cell {
	kept := make([]*paperdoc.Cell, 0, len(cells))
	for _, cell := range cells {
		row := ReqInt(cell.Row, "row")
		if ReqInt(cell.Column, "column") != ReqInt(own.Column, "column") || row < first || row > last {
			kept = append(kept, cell)
			continue
		}
		if row == first {
			tall, top, rows := *own, int64(first), int64(last-first+1)
			tall.Row, tall.Rowspan, tall.Extra = &top, &rows, maps.Clone(own.Extra)
			for _, size := range []string{"height_sp", "depth_sp"} {
				tall.Extra[size] = cell.Extra[size]
			}
			kept = append(kept, &tall)
		}
	}
	return kept
}

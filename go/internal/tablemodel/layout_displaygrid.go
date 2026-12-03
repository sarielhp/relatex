package tablemodel

import (
	"fmt"
	"slices"
)

// DisplayGrid is the typed grid as a page shows it, row by printed row (DisplayRows).
// A grid whose every cell lies in one run is returned as it is.
func DisplayGrid(grid *Grid) (*Grid, bool) {
	ends, first := runEnds(grid.NativeFragments)
	if len(ends) == 0 {
		return grid, false
	}
	cells := make([]*Cell, 0, len(grid.Cells))
	cut := false
	for _, cell := range grid.Cells {
		row, last := int(cell.Row), int(cell.Row+cell.Rowspan-1)
		end := runEnd(ends, first, row)
		if end >= last {
			cells = append(cells, cell)
			continue
		}
		cut = true
		shown := *cell
		shown.Rowspan = int64(end - row + 1)
		cells = append(cells, &shown)
		for start := end + 1; start <= last; start = end + 1 {
			end = min(runEnd(ends, first, start), last)
			filler := *cell
			filler.ID = fmt.Sprintf("%s-continued-%d", cell.ID, start)
			filler.Row = int64(start)
			filler.Rowspan = int64(end - start + 1)
			filler.Content = []InlineSpan{}
			filler.ContentValid = true
			filler.ContinuedFrom = cell.ID
			cells = append(cells, &filler)
		}
	}
	if !cut {
		return grid, false
	}
	slices.SortStableFunc(cells, func(a, b *Cell) int {
		if order := a.Row - b.Row; order != 0 {
			return int(order)
		}
		return int(a.Column - b.Column)
	})
	copied := *grid
	copied.Cells = cells
	return &copied, true
}

// runEnds are, by display position, the logical row the run of consecutive logical rows it is in ends at, and by
// logical row its first display position.
func runEnds(fragments []*NativeFragment) ([]int, map[int]int) {
	rows := []int{}
	for _, fragment := range fragments {
		if fragment == nil {
			continue
		}
		for _, native := range fragment.Rows {
			rows = append(rows, int(native.Row))
		}
	}
	ends := make([]int, len(rows))
	first := map[int]int{}
	for index := len(rows) - 1; index >= 0; index-- {
		ends[index] = rows[index]
		if index+1 < len(rows) && rows[index+1] == rows[index]+1 {
			ends[index] = ends[index+1]
		}
		first[rows[index]] = index
	}
	return ends, first
}

// runEnd is the last row of the run a row is first shown in; a row never shown is a run of its own.
func runEnd(ends []int, first map[int]int, row int) int {
	if index, ok := first[row]; ok {
		return ends[index]
	}
	return row
}

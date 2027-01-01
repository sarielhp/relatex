package pdftag

import "github.com/sarielhp/relatex/internal/tablemodel"

// A longtable repeats rows on every page: its \endhead rows (and the "continued" caption it holds) after the first page, its
// \endfoot rows before each break. The model lists those rows as cells of their own. Only one print is content, of the rows the
// web page shows (decision 088, amendment 7; tablemodel.WithoutPagination). The copies the page breaks add are pagination,
// Artifacts: they are no TR of the structure and their glyphs are not bound to a leaf (ISO 32000-2 14.8.2.2.2).

// The parts of a table in the order they are read.
const (
	partHead  = iota
	partNames // names of columns that stand in the head of the later pages alone
	partBody
	partFoot
)

// withoutRepeats are the cells that are content, their rows numbered in the order they are read, and the ids of the repeated ones.
func withoutRepeats(grid *tableGrid) ([]tableCell, []string) {
	parts, end := grid.readingParts(), 0
	if parts == nil {
		return grid.Cells, nil
	}
	for _, cell := range grid.Cells {
		end = max(end, cell.Row+1)
	}
	kept, dropped := make([]tableCell, 0, len(grid.Cells)), []string{}
	for _, cell := range grid.Cells {
		part, shown := parts[cell.Row]
		if !shown {
			dropped = append(dropped, cell.ID)
			continue
		}
		cell.Row += part * end
		kept = append(kept, cell)
	}
	return kept, dropped
}

// readingParts gives each row that is content its part, nil for a table of a body alone.
func (g *tableGrid) readingParts() map[int]int {
	parts, sections := map[int]int{}, false
	for _, cell := range g.Cells {
		if ofBody(cell.Role) {
			parts[cell.Row] = partBody
		} else {
			sections = true
		}
	}
	if !sections {
		return nil
	}
	printed, body := g.printedRows(), false
	later := tablemodel.HeadOfLaterPages(printed)
	for _, row := range tablemodel.WithoutPagination(printed) {
		part := partHead
		switch {
		case row.Role == "repeat_foot" || row.Role == "last_foot":
			part = partFoot
		case row.Role == "repeat_head" && later:
			part = partNames
		case body || ofBody(row.Role):
			part, body = partBody, true
		}
		if _, ok := parts[row.Row]; !ok {
			parts[row.Row] = part
		}
	}
	return parts
}

func ofBody(role string) bool { return role == "" || role == "body" }

// tableRow is the row of the table a printed row shows, by the first of its cells that is one of the table's.
func (r nativePrintRow) tableRow(rowOf map[int]int) (int, bool) {
	for _, cell := range r.Cells {
		if cell.Cell == nil {
			continue
		}
		if number, ok := rowOf[*cell.Cell]; ok {
			return number, true
		}
	}
	return 0, false
}

// printedRows are the table's rows as its pages print them, a grid without printed pages as one page.
func (g *tableGrid) printedRows() []tablemodel.DisplayRow {
	rows, rowOf, order := map[int]*tablemodel.DisplayRow{}, map[int]int{}, []int{}
	for _, cell := range g.Cells {
		row := rows[cell.Row]
		if row == nil {
			row = &tablemodel.DisplayRow{Row: cell.Row, Role: cell.Role}
			rows[cell.Row], order = row, append(order, cell.Row)
		}
		row.Cells = append(row.Cells, cell.model())
		if cell.SourceCell != nil {
			rowOf[*cell.SourceCell] = cell.Row
		}
	}
	printed, prints := []tablemodel.DisplayRow{}, map[int]int{}
	show := func(number, page int) {
		row := *rows[number]
		row.Page, row.Occurrence = page, prints[number]
		prints[number]++
		printed = append(printed, row)
	}
	if len(g.NativeFragments) == 0 {
		for _, number := range order {
			show(number, 0)
		}
	}
	for page, fragment := range g.NativeFragments {
		var placed []tablemodel.Placed
		first := len(printed)
		for _, native := range fragment.Rows {
			if number, ok := native.tableRow(rowOf); ok {
				show(number, page)
				placed = append(placed, native.placed(rows[number].Role))
			}
		}
		parts, _ := tablemodel.PartsOf(placed)
		for at, part := range parts {
			printed[first+at].Part = part
		}
	}
	return printed
}

// model is the cell as the table's model reads it: what it holds, no more.
func (c tableCell) model() *tablemodel.Cell {
	cell := &tablemodel.Cell{ID: c.ID}
	for _, item := range c.Content {
		cell.Content = append(cell.Content, tablemodel.InlineSpan{Type: item.Type, Text: item.Text})
	}
	return cell
}

package tablemodel

import "slices"

// RowPrint is one print of a table row a later page sets again (a longtable head or foot): the
// print's index, 0 for the first, and the pages of all the prints in order. The zero value is
// content outside repeated rows.
type RowPrint struct {
	Index int
	Pages []any
	// Once says the content is written in the first print alone: a nested table's records do not
	// give each print its rows (Of).
	Once bool
}

// Copies is the number of copies of the row beyond its first print.
func (p RowPrint) Copies() int {
	if p.Once {
		return 0
	}
	return max(len(p.Pages)-1, 0)
}

// Within is the print that holds the content of entry's cells: entry's own when its row printed
// more than once, else the enclosing one.
func (p RowPrint) Within(display []DisplayRow, entry DisplayRow) RowPrint {
	if p.Once {
		return p
	}
	pages := []any{}
	for _, other := range display {
		if other.Row == entry.Row {
			pages = append(pages, other.Page)
		}
	}
	if len(pages) < 2 {
		return p
	}
	return RowPrint{Index: entry.Occurrence, Pages: pages}
}

// Of is the print that shows a table with this display inside the enclosing print p. A table
// nested in a repeated row is set again with it, so its native fragments hold every row once per
// print of that row, on the same pages: each print shows its own. A table recorded once shows the
// same rows in every print. Any other record does not say what each print holds: the table is then
// written in the first print alone (Once), and the export declares the loss.
func (p RowPrint) Of(display []DisplayRow) RowPrint {
	if p.Once || len(p.Pages) < 2 {
		return p
	}
	prints := map[int]int{}
	for _, entry := range display {
		prints[entry.Row]++
	}
	repeated, exact := false, true
	for _, entry := range display {
		count := prints[entry.Row]
		repeated = repeated || count > 1
		exact = exact && count == len(p.Pages) && valuesEqual(entry.Page, p.Pages[entry.Occurrence])
	}
	if repeated && !exact {
		p.Once = true
	}
	return p
}

// Written says whether print p (an Of result) writes its table at all.
func (p RowPrint) Written() bool { return !p.Once || p.Index == 0 }

// Rows are the rows of a table's display that print p (an Of result) shows on a page that flows (WithoutPagination).
func (p RowPrint) Rows(display []DisplayRow) []DisplayRow {
	return WithoutPagination(p.printed(display))
}

// printed are the rows of a table's display that print p holds: its own rows, all of
// them in a table recorded once, and in a table written once each row's first record.
func (p RowPrint) printed(display []DisplayRow) []DisplayRow {
	index := p.Index
	switch {
	case !p.Written():
		return nil
	case p.Once:
		index = 0
	case len(p.Pages) < 2 || !slices.ContainsFunc(display, func(entry DisplayRow) bool { return entry.Occurrence > 0 }):
		return display
	}
	shown := []DisplayRow{}
	for _, entry := range display {
		if entry.Occurrence == index {
			shown = append(shown, entry)
		}
	}
	return shown
}

// ShownRow is one row of a table as a print of the page shows it: its cells, whether it is a copy
// of an earlier print, and the print of a repeated row that holds the cells' content.
type ShownRow struct {
	Cells []*Cell
	Copy  bool
	At    RowPrint
}

// ShownRows are the table's rows in this print of an enclosing repeated row: in grid order, or,
// printed, the rows that print displays. The returned print is the one that shows the table (Of).
func (p RowPrint) ShownRows(t *Table, printed bool) ([]ShownRow, RowPrint, error) {
	var display []DisplayRow
	var err error
	if printed {
		display, err = t.DisplayRows()
	} else {
		for row, cells := range t.Rows {
			display = append(display, DisplayRow{Row: row, Cells: cells})
		}
	}
	if err != nil {
		return nil, p, err
	}
	own := p.Of(display)
	shown := own.Rows(display)
	result := make([]ShownRow, len(shown))
	for index, entry := range shown {
		result[index] = ShownRow{Cells: entry.Cells, Copy: entry.Occurrence > 0, At: own.Within(display, entry)}
	}
	return result, own, nil
}

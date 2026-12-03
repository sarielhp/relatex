package tablemodel

import "slices"

// HeaderFirstColumnSpan is the source of a row header column read from a \multirow first column (decision 186),
// beside withLabelRow, a head a rule ends early: two readings of what the typesetting shows, neither a guess at content.
const HeaderFirstColumnSpan = "first_column_span"

// withLabelRow extends head rows read from a rule (booktabs' \midrule or a ruled head) to the row of
// column labels under their group headings: the last head row holds a written cell spanning two or more
// columns but not all, the next row has a cell of its own under every spanned column (a single column,
// text that is no number), no later row holds a group span, and a body row follows. A \cmidrule under the
// group headings ends the head there for the rule readers; the labels belong to it all the same. The head
// stays within maxBooktabsHead rows.
func (l *Layout) withLabelRow(rows []int) []int {
	count := int(l.Model.Data.RowCount)
	last := rows[len(rows)-1]
	labels := last + 1
	if len(rows) >= maxBooktabsHead || labels+1 >= count || !l.groupRow(last) || !l.labelsUnder(labels, labels) || !l.plainLabels(labels) {
		return rows
	}
	for row := labels + 1; row < count; row++ {
		if l.groupRow(row) {
			return rows
		}
	}
	return append(slices.Clone(rows), labels)
}

// plainLabels: under every column a group heading above spans, the label cell spans one column and
// holds words, not a number.
func (l *Layout) plainLabels(labels int) bool {
	for row := range labels {
		for _, group := range l.rowCells(row) {
			if group.Colspan < 2 {
				continue
			}
			first := int(group.Column)
			for column := first; column < first+int(group.Colspan); column++ {
				label := l.cell(l.Model.Occupancy[labels][column])
				if label.Colspan != 1 || numberCell(label) {
					return false
				}
			}
		}
	}
	return true
}

// spanHeaderColumns is [0] when the first column below the header rows is a column of row-group labels:
// at least one of its cells spans two or more rows (and one column) and holds words, and none holds a
// number (a numeric first column is data).
func (l *Layout) spanHeaderColumns() []int {
	count := int(l.Model.Data.RowCount)
	// A cell spanning down from the first row heads columns (a head no reader found), it names no group.
	start := max(l.bodyStart(), 1)
	if count-start < 2 || l.Model.Data.ColumnCount < 2 {
		return nil
	}
	groups := 0
	for _, cell := range l.Model.Data.Cells {
		if cell.Column != 0 || int(cell.Row) < start {
			continue
		}
		if numberCell(cell) {
			return nil
		}
		groups += boolCount(cell.Rowspan > 1 && cell.Colspan == 1 && wordsCell(cell))
	}
	if groups == 0 {
		return nil
	}
	return []int{0}
}

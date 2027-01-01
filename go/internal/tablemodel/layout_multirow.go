package tablemodel

import "slices"

// HeaderFirstColumnSpan is the source of a row header column read from a \multirow first column (decision 186),
// beside withLabelRow, a head a rule ends early: two readings of what the typesetting shows, neither a guess at content.
const HeaderFirstColumnSpan = "first_column_span"

// withLabelRow extends head rows read from a rule (booktabs' \midrule or a ruled head) to the row of
// column labels under their group headings: the last head row holds a written cell spanning two or more
// columns but not all, the next row has a cell of its own under every spanned column (a single column,
// text that is no number), no later row holds a group heading, and a body row follows. A \cmidrule under the
// group headings ends the head there for the rule readers; the labels belong to it all the same. A row of
// narrower group headings between them belongs to it too (papers4/0999). The head stays within
// maxBooktabsHead rows.
func (l *Layout) withLabelRow(rows []int) []int {
	head := slices.Clone(rows)
	for len(head) < maxBooktabsHead {
		last := head[len(head)-1]
		labels := last + 1
		if labels+1 >= int(l.Model.Data.RowCount) || !l.groupRow(last) || !l.labelsUnder(labels, labels) {
			return rows
		}
		head = append(head, labels)
		if l.plainLabels(labels) {
			if l.groupHeadingAfter(labels) {
				return rows
			}
			return head
		}
		if !l.groupRow(labels) || slices.ContainsFunc(l.rowCells(labels), numberCell) {
			return rows
		}
	}
	return rows
}

// groupHeadingAfter: a row below labels holds a group heading: words spanning two or more columns, not all. A number
// that stands for several columns (the p-value of two samples, a sum) heads none, and a copy of the whole head below
// (repeatedHeads) is none of the body's.
func (l *Layout) groupHeadingAfter(labels int) bool {
	columns, copies := l.Model.Data.ColumnCount, l.repeatedHeads(leading(labels+1))
	return slices.ContainsFunc(l.Model.Data.Cells, func(cell *Cell) bool {
		copied := slices.ContainsFunc(copies, func(start int) bool { return int(cell.Row) >= start && int(cell.Row) <= start+labels })
		return !copied && int(cell.Row) > labels && cell.Colspan >= 2 && cell.Colspan < columns && textCell(cell) && !numberCell(cell)
	})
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

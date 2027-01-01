package tablemodel

import (
	"slices"
	"strings"
	"unicode/utf8"
)

// Row header columns under an empty corner, and the first column of a list of pairs (decision 186, amendment 2).
const (
	HeaderFirstColumnCorner = "first_column_corner"
	HeaderFirstColumnPairs  = "first_column_pairs"
)

// cornerHeaderColumns are the leading columns the head leaves without a label: each has a head of blank cells only
// (the empty corner), labels in at least half of the rows below it, and no number, picture or nested table there. The
// columns after them are labelled, so the corner's own columns label the rows: one, or several where a \multirow
// cell groups the names beside it.
func (l *Layout) cornerHeaderColumns() []int {
	rows, columns := l.HeaderRows(), int(l.Model.Data.ColumnCount)
	if len(rows) == 0 {
		return nil
	}
	count := 0
	for count < columns && l.unheadedLabels(rows, count) {
		count++
	}
	if count == columns {
		return nil
	}
	return leading(count)
}

// unheadedLabels: the column's cells in the head are blank, and those below it are labels.
func (l *Layout) unheadedLabels(head []int, column int) bool {
	for _, row := range head {
		if !blankCell(l.cell(l.Model.Occupancy[row][column])) {
			return false
		}
	}
	written, below := 0, 0
	for row := head[0] + 1; row < int(l.Model.Data.RowCount); row++ {
		if slices.Contains(head, row) {
			continue
		}
		cell := l.cell(l.Model.Occupancy[row][column])
		if numberCell(cell) || slices.ContainsFunc(cell.Content, func(span InlineSpan) bool { return !slices.Contains(headerTextTypes, span.Type) && !stackedSpan(span) }) {
			return false
		}
		below++
		written += boolCount(!blankCell(cell))
	}
	return written > 0 && written*2 >= below
}

// pairs: the table lists names and their values and has no head: two columns, whose first written row is a word
// beside a value that begins with a digit, and a second written row above the first rule (Project code 31_072 |
// Observation date 26 Feb 2017). A rule after such rows divides the list; a head of two rows holds labels.
func (l *Layout) pairs() bool {
	if l.Model.Data.ColumnCount != 2 {
		return false
	}
	boundaries, first, written := l.boundaryRules(), l.captionRows(), 0
	for first < int(l.Model.Data.RowCount) && !l.writtenRow(first) {
		first++
	}
	for row := first; row < int(l.Model.Data.RowCount) && (row == first || !l.fullRule(boundaries[row])); row++ {
		written += boolCount(l.writtenRow(row))
	}
	if written < 2 {
		return false
	}
	cells := l.rowCells(first)
	if len(cells) != 2 || !wordsCell(cells[0]) {
		return false
	}
	value, ok := cellText(cells[1])
	return ok && value != "" && value[0] >= '0' && value[0] <= '9'
}

// pairColumns is [0] for a list of pairs: its first column names the values.
func (l *Layout) pairColumns() []int {
	if len(l.HeaderRows()) > 0 || !l.pairs() {
		return nil
	}
	return []int{0}
}

// proseRunes is how long a text is no label any more: a column whose cells are mostly longer holds passages.
const proseRunes = 120

// proseColumn: more than half of the column's written cells below the head hold passages, not labels (two columns of
// prose with a rule between them, papers2/0309).
func (l *Layout) proseColumn(column int) bool {
	written, long := 0, 0
	for _, cell := range l.Model.Data.Cells {
		if int(cell.Column) != column || int(cell.Row) < l.bodyStart() || blankCell(cell) {
			continue
		}
		written++
		length := 0
		for _, span := range cell.Content {
			length += utf8.RuneCountInString(strings.TrimSpace(span.Text))
		}
		long += boolCount(length > proseRunes)
	}
	return long*2 > written
}

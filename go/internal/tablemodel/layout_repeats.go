package tablemodel

import "slices"

// A table may set its head again further down, over the next group of rows (papers4/0919: the same labels under the
// names of three more methods). The print shows the same words in the same columns, so these rows are a head there too:
// the cells below them belong to the names over them, not to those at the top (decision 131, amendment of 2026-12-27).

// repeatedHeads are the first rows of the later copies of the head's rows, a leading run from row 0. The rows of group
// headings may name other groups; every row of labels says the same. A row of the body follows each copy.
func (l *Layout) repeatedHeads(head []int) []int {
	height, count := len(head), int(l.Model.Data.RowCount)
	if height == 0 || head[height-1] != height-1 {
		return nil
	}
	groups := 0
	for groups < height && l.groupRow(groups) {
		groups++
	}
	if groups == height {
		groups = 0
	}
	var starts []int
	for start := height + 1; start+height < count; start++ {
		if l.sameHead(groups, height, start) {
			starts = append(starts, start)
			start += height
		}
	}
	return starts
}

// sameHead: the rows from start on repeat the head's. Two words at least are the same, and no fewer than there are
// formulas, whose signs are not compared here.
func (l *Layout) sameHead(groups, height, start int) bool {
	words, formulas := 0, 0
	for row := range height {
		own, later := l.rowCells(row), l.rowCells(start+row)
		if len(own) != len(later) {
			return false
		}
		for index, cell := range own {
			other := later[index]
			if cell.Column != other.Column || cell.Colspan != other.Colspan || cell.Rowspan != other.Rowspan || blankCell(cell) != blankCell(other) || numberCell(other) {
				return false
			}
			if row < groups || blankCell(cell) {
				continue
			}
			text, plain := cellText(cell)
			again, ok := cellText(other)
			if plain != ok || text != again || FormulaCell(cell) != FormulaCell(other) {
				return false
			}
			words += boolCount(plain && letterPattern.MatchString(text))
			formulas += boolCount(!plain)
		}
	}
	return words >= 2 && words >= formulas
}

// withRepeats adds the rows of the later copies to a head read from the print.
func (l *Layout) withRepeats(head []int) []int {
	rows := slices.Clone(head)
	for _, start := range l.repeatedHeads(head) {
		l.heads = append(l.heads, start)
		for row := range len(head) {
			rows = append(rows, start+row)
		}
	}
	return rows
}

// HeadStart is the first row of the head a row of the table stands under: 0, or the last copy of the head at or above it.
func (l *Layout) HeadStart(row int64) int64 {
	l.HeaderRows()
	found := 0
	for _, start := range l.heads {
		if int64(start) <= row {
			found = start
		}
	}
	return int64(found)
}

// stackedLabels: the labels under the group headings are set on two rows ("Ref." over "price"), the upper one only over
// some of the columns: words or formulas spanning nothing, then a row with a label under every spanned column. Most of
// what stands below them is numbers.
func (l *Layout) stackedLabels(groups, upper int) bool {
	lower := upper + 1
	if lower+1 >= int(l.Model.Data.RowCount) || l.spanningRow(upper) || l.spanningRow(lower) || !l.labelsUnder(groups, lower) {
		return false
	}
	numbers, written := 0, 0
	for _, cell := range l.Model.Data.Cells {
		switch row := int(cell.Row); {
		case row < upper || blankCell(cell):
		case row <= lower:
			if !headLabelCell(cell) {
				return false
			}
		default:
			written++
			numbers += boolCount(numberCell(cell))
		}
	}
	return numbers*2 >= written
}

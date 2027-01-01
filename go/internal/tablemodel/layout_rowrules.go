package tablemodel

import "slices"

// Header rows decision 131 reads beside decisions 088 and 111: booktabs' rules and \multicolumn
// group headings. Each is a rule of typesetting, never a guess at content; the acceptance reads the
// same rules on its own (lib/relatex/table_header_rows.rb).

// maxBooktabsHead and maxGroupRows bound the head these rules read: a \midrule below the fourth
// row, or more than two rows of group headings, is no head relatex recognises.
const (
	maxBooktabsHead = 3
	maxGroupRows    = 2
)

// booktabsHeaderRows: booktabs' \toprule … \midrule … \bottomrule. The table's top and bottom
// boundaries carry a full rule, and the first full rule below the top (after row 1, 2 or 3, with a
// body row below it) is thinner than both: the rows above it are the header rows, whatever rules
// the body holds (a \midrule between body rows is no evidence against the head). A table whose \toprule
// sits under leading blank rows (a stray \\ right after the preamble) has its top there (booktabsTop).
func (l *Layout) booktabsHeaderRows() []int {
	count := int(l.Model.Data.RowCount)
	if count < 2 || l.Model.Data.ColumnCount < 2 {
		return nil
	}
	boundaries := l.boundaryRules()
	top := l.booktabsTop(boundaries, count)
	if !l.fullRule(boundaries[top]) || !l.fullRule(boundaries[count]) {
		return nil
	}
	for head := top + 1; head <= top+maxBooktabsHead && head < count; head++ {
		if !l.fullRule(boundaries[head]) {
			continue
		}
		middle := ruleThickness(boundaries[head])
		if middle >= ruleThickness(boundaries[top]) || middle >= ruleThickness(boundaries[count]) {
			return nil
		}
		return leading(head)[top:]
	}
	return nil
}

// booktabsTop is the boundary booktabs' top rule is read at: 0, or below the leading blank rows when no rule is
// above them.
func (l *Layout) booktabsTop(boundaries map[int][]boundaryRule, count int) int {
	if l.fullRule(boundaries[0]) {
		return 0
	}
	top := 0
	for top < count && !l.writtenRow(top) {
		top++
	}
	return top
}

// spanHeaderRows: \multicolumn group headings over a row of column labels. The leading rows (one
// or two) each hold a written cell spanning two or more columns but not all of them; the next written row
// spans no columns and has a written cell starting in it under every column the headings span, or is the upper of two
// rows that do so together (stackedLabels); no
// later row holds a group span, and a body row follows. Blank spacer rows between them (\cline … \\) are skipped;
// the heading rows through the label row are the header rows.
func (l *Layout) spanHeaderRows() []int {
	count := int(l.Model.Data.RowCount)
	if count < 3 || l.Model.Data.ColumnCount < 3 {
		return nil
	}
	groups := 0
	for groups < maxGroupRows && groups < count && l.groupRow(groups) {
		groups++
	}
	labels := groups
	for labels < count && !l.writtenRow(labels) {
		labels++
	}
	if groups > 0 && l.stackedLabels(groups, labels) && !l.labelsUnder(groups, labels) {
		labels++
	}
	if groups == 0 || labels+1 >= count || l.spanningRow(labels) || !l.labelsUnder(groups, labels) {
		return nil
	}
	if l.groupHeadingAfter(labels) {
		return nil
	}
	if l.dataUnder(groups, labels) {
		return leading(groups)
	}
	return leading(labels + 1)
}

// dataUnder: the row under the group headings is the first one of the body: every cell under a group is a number, and a column
// beside the groups that has its label in their rows is written in this row too ("Monday 2 4 3" under "Day Replicates Mean").
func (l *Layout) dataUnder(groups, labels int) bool {
	labelled := false
	for column, id := range l.Model.Occupancy[labels] {
		under, label := l.headingOver(groups, column), l.cell(id)
		switch {
		case under != nil && under.Colspan >= 2:
			if !numberCell(label) {
				return false
			}
		case under != nil && label.Row == int64(labels) && !blankCell(label):
			labelled = true
		}
	}
	return labelled
}

// headingOver is the written cell of the first groups rows over a column, the lowest one; nil without one.
func (l *Layout) headingOver(groups, column int) *Cell {
	for row := groups - 1; row >= 0; row-- {
		if cell := l.cell(l.Model.Occupancy[row][column]); !blankCell(cell) {
			return cell
		}
	}
	return nil
}

// groupRow: a cell starting in the row spans two or more columns, not all, and holds text or a formula ($z<1$).
func (l *Layout) groupRow(row int) bool {
	columns := l.Model.Data.ColumnCount
	for _, cell := range l.rowCells(row) {
		if cell.Colspan >= 2 && cell.Colspan < columns && (textCell(cell) || FormulaCell(cell)) {
			return true
		}
	}
	return false
}

// spanningRow: a cell starting in the row spans two or more columns.
func (l *Layout) spanningRow(row int) bool {
	for _, cell := range l.rowCells(row) {
		if cell.Colspan >= 2 {
			return true
		}
	}
	return false
}

// labelsUnder: under every column a group heading of the first groups rows spans, the label row labels has a cell of
// its own that holds text or a formula.
func (l *Layout) labelsUnder(groups, labels int) bool {
	for row := range groups {
		for _, group := range l.rowCells(row) {
			if group.Colspan < 2 {
				continue
			}
			first := int(group.Column)
			for column := first; column < first+int(group.Colspan); column++ {
				label := l.cell(l.Model.Occupancy[labels][column])
				if label.Row != int64(labels) || !textCell(label) && !l.formulaLabel(label) {
					return false
				}
			}
		}
	}
	return true
}

// formulaLabel: a formula that heads its column: fewer than half of the written cells below it are formulas too (a
// row of formulas over formulas is a row of the body).
func (l *Layout) formulaLabel(label *Cell) bool {
	if !FormulaCell(label) {
		return false
	}
	formulas, written := 0, 0
	for _, cell := range l.Model.Data.Cells {
		if cell.Column == label.Column && cell.Row > label.Row && !blankCell(cell) {
			written++
			formulas += boolCount(FormulaCell(cell))
		}
	}
	return formulas*2 < written
}

// maxDoubleRuledHead is how many written rows a ruled head holds when double rules set it off (decision 088,
// amendment 2); without them a ruled head holds maxRuledHead.
const maxDoubleRuledHead = 3

// doubleRuledHead: a full rule lies above the head's first written row (the nearest one, with only blank rows
// between) as well as under the head, and one of the two is a double rule (decision 088, amendment 2: stargazer's
// \hline\hline over the head and \hline under it, revtex's ruledtabular, or \hline over and \hline\hline under).
func (l *Layout) doubleRuledHead(boundaries map[int][]boundaryRule, top, head int) bool {
	first := top
	for first < head && !l.writtenRow(first) {
		first++
	}
	for above := first; above >= top; above-- {
		if l.fullRule(boundaries[above]) {
			return ruleLines(boundaries[above]) >= 2 || ruleLines(boundaries[head]) >= 2
		}
	}
	return false
}

// titleRow: the head's only written row so far (below the captions, above the rule at head) holds one written
// cell, which spans every column: a title over the table (decision 131 point 1.6). A rule under a title that does
// not set it apart leaves the head open to the next full rule (decision 088, amendment 3).
func (l *Layout) titleRow(top, head int) bool {
	for row := top; row < head; row++ {
		if !l.writtenRow(row) {
			continue
		}
		written := slices.DeleteFunc(l.rowCells(row), blankCell)
		return len(written) == 1 && written[0].Colspan == l.Model.Data.ColumnCount
	}
	return false
}

// rowCells are the cells that start in a row.
func (l *Layout) rowCells(row int) []*Cell {
	cells := []*Cell{}
	for _, cell := range l.Model.Data.Cells {
		if cell.Row == int64(row) {
			cells = append(cells, cell)
		}
	}
	return cells
}

// leading are the indices 0 … count-1.
func leading(count int) []int {
	indices := make([]int, count)
	for index := range indices {
		indices[index] = index
	}
	return indices
}

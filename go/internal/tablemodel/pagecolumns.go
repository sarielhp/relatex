package tablemodel

import (
	"slices"

	"github.com/sarielhp/relatex/internal/rubynum"
)

// A longtable may break within a page: at the foot of a column of a two-column page (\LongTables of emulateapj, papers6/1382) it goes on
// at the head of the next one, with its head set again; and where the class evens out the columns of a last page, that head stands in the
// middle of one. The parts of a table are its pages and, on a page, what stands between such breaks.

// Placed is a row as it is printed on its page, the height growing downward, with its role in the longtable.
type Placed struct {
	Left, Right, Top float64
	Role             string
}

// PartsOf numbers the parts that the rows printed on a page stand in, from 0, and the columns of the page.
func PartsOf(rows []Placed) (parts, columns []int) {
	parts, columns = make([]int, len(rows)), make([]int, len(rows))
	part, column, right := 0, 0, 0.0
	for at, row := range rows {
		switch {
		case at > 0 && row.Left >= right && row.Top < rows[at-1].Top: // beside all rows before it and higher than the last of them
			part, column, right = part+1, column+1, 0
		case at > 0 && headAgain(rows, at):
			part++
		}
		right = max(right, row.Right)
		parts[at], columns[at] = part, column
	}
	return parts, columns
}

// headAgain: a row of the body or a foot stands before the row, and with it begins the head of the pages after the first, perhaps under a caption.
func headAgain(rows []Placed, at int) bool {
	if row := rows[at-1].Role; row == roleRepeatHead || row == roleFirstHead || row == roleCaption {
		return false
	}
	for _, row := range rows[at:] {
		if row.Role != roleCaption {
			return row.Role == roleRepeatHead
		}
	}
	return false
}

// parts are the parts of a page of a table, each with its rows and the lines among them.
func (t *Table) parts(fragment *NativeFragment) []*NativeFragment {
	rows := make([]Placed, len(fragment.Rows))
	for at, row := range fragment.Rows {
		if len(row.OriginSP) == 0 || row.Width == nil || row.Row < 0 || int(row.Row) >= len(t.Rows) {
			return []*NativeFragment{fragment}
		}
		left := rubynum.Float(row.OriginSP[0])
		rows[at] = Placed{left, left + rubynum.Float(row.Width), rubynum.Float(row.OriginSP[len(row.OriginSP)-1]), rowRoleTyped(t.Rows[row.Row])}
	}
	numbers, columns := PartsOf(rows)
	if len(numbers) == 0 || numbers[len(numbers)-1] == 0 {
		return []*NativeFragment{fragment}
	}
	parts := make([]*NativeFragment, numbers[len(numbers)-1]+1)
	for at, row := range fragment.Rows {
		if parts[numbers[at]] == nil {
			parts[numbers[at]] = &NativeFragment{Page: fragment.Page}
		}
		parts[numbers[at]].Rows = append(parts[numbers[at]].Rows, row)
	}
	for _, rule := range fragment.Rules {
		part := numbers[rowOver(rule, rows, columns)]
		parts[part].Rules = append(parts[part].Rules, rule)
	}
	return parts
}

// rowOver is the place of the last row that begins over a line in its column of the page, of the column's first row for a line over them all.
func rowOver(rule *NativeRule, rows []Placed, columns []int) int {
	if len(rule.RectSP) != 4 {
		return 0
	}
	across, down := rubynum.Float(rule.RectSP[0])+float64(rubynum.Float(rule.RectSP[2])/2), middleOf(rule)
	column := 0
	for at, row := range rows {
		if row.Left <= across {
			column = max(column, columns[at])
		}
	}
	found := slices.Index(columns, column)
	for at, row := range rows {
		if columns[at] == column && row.Top <= down {
			found = at
		}
	}
	return found
}

// printedParts are the parts of the table in the order they are printed.
func (t *Table) printedParts() []*NativeFragment {
	parts := []*NativeFragment{}
	for _, fragment := range t.Data.NativeFragments {
		if fragment != nil && !fragment.NilPlaceholder {
			parts = append(parts, t.parts(fragment)...)
		}
	}
	return parts
}

// samePart tells that two rows are printed on the same page, in the same part of it.
func samePart(a, b DisplayRow) bool { return valuesEqual(a.Page, b.Page) && a.Part == b.Part }

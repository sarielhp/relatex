package tables

import "testing"

// `l@{\quad=\quad}l` sets the "=" in the first column's v-part, inside the cell's box but after the cell's own hook
// ended: its item names the table and no cell. Another table's item, or another cell's, is not the insertion's.
// cellTables: cells 3 and 4 are table 1's, cell 9 an enclosing table 2's, cell 7 none declared.
func cellTables(id any) any {
	switch {
	case equalValues(id, int64(9)):
		return int64(2)
	case equalValues(id, int64(7)):
		return nil
	}
	return int64(1)
}

func TestInsertedTextNamesTheTableAndNoCell(t *testing.T) {
	cases := map[string]struct {
		item FlowItem
		want bool
	}{
		"the table's insertion":    {FlowItem{Table: int64(1), HasTable: true, Text: "=", HasText: true}, true},
		"another table's text":     {FlowItem{Table: int64(2), HasTable: true, Text: "=", HasText: true}, false},
		"another cell's text":      {FlowItem{Table: int64(1), HasTable: true, TableCell: int64(4), HasTableCell: true, Text: "=", HasText: true}, false},
		"an outer table's cell":    {FlowItem{Table: int64(1), HasTable: true, TableCell: int64(9), HasTableCell: true, Text: "+", HasText: true}, true},
		"an undeclared cell":       {FlowItem{Table: int64(1), HasTable: true, TableCell: int64(7), HasTableCell: true, Text: "+", HasText: true}, false},
		"text of no table at all":  {FlowItem{Text: "=", HasText: true}, false},
		"the cell's own text slot": {FlowItem{Table: int64(1), HasTable: true, TableCell: int64(3), HasTableCell: true}, false},
	}
	for name, test := range cases {
		if got := insertedText(test.item, int64(1), cellTables); got != test.want {
			t.Errorf("%s: insertedText = %v, want %v", name, got, test.want)
		}
	}
}

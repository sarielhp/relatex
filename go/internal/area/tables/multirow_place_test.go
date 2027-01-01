package tables

import "testing"

// A \multirow in a paragraph column stands where it says, and any other cell of the column where the column says.
func TestMultirowInAParagraphColumnKeepsItsPlace(t *testing.T) {
	for _, test := range []struct {
		kind, declared string
		rows           int64
		want           string
	}{{"p", "middle", 3, "middle"}, {"m", "top", 2, "top"}, {"p", "top", 1, "top"}, {"m", "top", 1, "middle"}, {"l", "middle", 2, "middle"}} {
		cell := &CellDecl{ID: int64(1), Table: int64(1), Row: int64(1), Column: int64(1), Kind: test.kind, Colspan: int64(1),
			Rowspan: test.rows, VerticalAlign: test.declared, PaddingSP: int64(0)}
		e := &rich{cells: map[string]*CellDecl{key(int64(1)): cell}}
		entry := &NativeRowCell{Cell: int64(1), Width: int64(10), Height: int64(10), Depth: int64(0)}
		if got := e.gridCell(entry, []any{int64(1)}, nil).VerticalAlign; got != test.want {
			t.Errorf("%s over %d rows, declared %s: %v, want %s", test.kind, test.rows, test.declared, got, test.want)
		}
	}
}

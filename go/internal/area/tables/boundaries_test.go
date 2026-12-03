package tables

import (
	"slices"
	"testing"
)

func spanAnchor(cell, left, width int64) *NativeRowCell {
	return &NativeRowCell{Cell: cell, Left: left, HasLeft: true, Width: width, HasWidth: true}
}

// A column pair every row spans (\multicolumn{2} in each row; papers 1911.11597, 2411.14501) has
// a boundary no cell starts or ends at: the column before it measures one scaled point, and
// dropHiddenColumns later narrows the span by it.
func TestColumnBoundaryEveryRowSpansIsHiddenColumn(t *testing.T) {
	e := &rich{cells: map[string]*CellDecl{
		key(int64(1)): {Column: int64(1), Colspan: int64(2)},
		key(int64(2)): {Column: int64(3), Colspan: int64(1)},
	}}
	got := e.columnBoundaries([]*NativeRowCell{spanAnchor(1, 100, 500), spanAnchor(2, 700, 200)}, 3, nil)
	if want := []int64{100, 101, 700, 900}; !slices.Equal(got, want) {
		t.Fatalf("boundaries %v, want %v", got, want)
	}
}

// The outer boundaries stay observed or fail: nothing is derived at a table's edge.
func TestColumnBoundaryAtTheEdgeStillFails(t *testing.T) {
	e := &rich{cells: map[string]*CellDecl{key(int64(2)): {Column: int64(2), Colspan: int64(1)}}}
	defer func() {
		if recover() == nil {
			t.Fatal("an unobserved first boundary was derived")
		}
	}()
	e.columnBoundaries([]*NativeRowCell{spanAnchor(2, 700, 200)}, 2, nil)
}

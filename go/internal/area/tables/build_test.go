package tables

import "testing"

func buildNativeRow(logical, page, x, y, width int64) *NativeRow {
	return &NativeRow{
		Table:      int64(1),
		Page:       page,
		LogicalRow: logical,
		OriginSP:   []any{x, y},
		Width:      width,
		Height:     int64(100),
		Depth:      int64(20),
	}
}

// A \noalign row whose section's regular rows are all on a later page goes before the
// first of them, as floats_observed_cells.rb body_row_order orders the printed rows.
func TestNoalignInsertIndexBeforeLaterPageRows(t *testing.T) {
	rows := []*NativeRow{
		buildNativeRow(1, 2, 100, 100, 400),
		buildNativeRow(2, 2, 100, 400, 400),
		buildNativeRow(3, 1, 100, 250, 400), // the \noalign row
	}
	ranks := map[string]int{key(int64(1)): 1, key(int64(2)): 1, key(int64(3)): 1}
	ordered := []any{int64(1), int64(2)}
	if got := noalignInsertIndex(ordered, rows, ranks, int64(3)); got != 0 {
		t.Fatalf("noalignInsertIndex = %d, want 0 before the later-page rows", got)
	}
}

// A same-page row before the later page's rows is not shadowed by the later-page early return:
// the \noalign row stays after it and before the row on the next page.
func TestNoalignInsertIndexKeepsEarlierSamePageRows(t *testing.T) {
	rows := []*NativeRow{
		buildNativeRow(1, 1, 100, 100, 400),
		buildNativeRow(2, 2, 100, 100, 400),
		buildNativeRow(3, 1, 100, 250, 400), // the \noalign row
	}
	ranks := map[string]int{key(int64(1)): 1, key(int64(2)): 1, key(int64(3)): 1}
	ordered := []any{int64(1), int64(2)}
	if got := noalignInsertIndex(ordered, rows, ranks, int64(3)); got != 1 {
		t.Fatalf("noalignInsertIndex = %d, want 1 after the same-page row and before the later page", got)
	}
}

// A zero-width \noalign box sits where its x falls inside a row's horizontal span, not after
// every row of the section.
func TestNoalignInsertIndexZeroWidthBox(t *testing.T) {
	rows := []*NativeRow{
		buildNativeRow(1, 1, 100, 100, 400),
		buildNativeRow(2, 1, 100, 400, 400),
		buildNativeRow(3, 1, 100, 250, 0), // the zero-width \noalign row
	}
	ranks := map[string]int{key(int64(1)): 1, key(int64(2)): 1, key(int64(3)): 1}
	ordered := []any{int64(1), int64(2)}
	if got := noalignInsertIndex(ordered, rows, ranks, int64(3)); got != 1 {
		t.Fatalf("noalignInsertIndex = %d, want 1 between the two rows", got)
	}
}

func TestRowsOverlapXZeroWidth(t *testing.T) {
	box := func(x, width int64) *NativeRow {
		return &NativeRow{OriginSP: []any{x, int64(0)}, Width: width}
	}
	if !rowsOverlapX(box(50, 0), box(40, 20)) {
		t.Fatal("zero-width row inside another row's span must overlap")
	}
	if rowsOverlapX(box(50, 0), box(60, 20)) {
		t.Fatal("zero-width row outside another row's span must not overlap")
	}
	if !rowsOverlapX(box(40, 20), box(50, 0)) {
		t.Fatal("another row's span must contain a zero-width row")
	}
	if !rowsOverlapX(box(50, 0), box(50, 0)) {
		t.Fatal("zero-width rows at the same x must overlap")
	}
	if rowsOverlapX(box(50, 0), box(60, 0)) {
		t.Fatal("zero-width rows at different x must not overlap")
	}
}

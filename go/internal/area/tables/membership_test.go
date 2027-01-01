package tables

import (
	"testing"

	"github.com/sarielhp/relatex/internal/areas"
	"github.com/sarielhp/relatex/internal/printtree"
)

// tableTree is one table (rich serial 1) with one row of two cells, and a note set in cell 1.
func tableTree() []printtree.Entity {
	box := func(id int64, kind string, parent int64, info map[string]any) printtree.Entity {
		return printtree.Entity{ID: id, Type: kind, Class: printtree.ClassBox, Parent: parent, Info: info}
	}
	return []printtree.Entity{
		box(1, "table", 0, map[string]any{"table": float64(1)}),
		box(2, "row", 1, map[string]any{"table": float64(1), "row": float64(1)}),
		box(3, "cell", 2, map[string]any{"table": float64(1), "cell": float64(1)}),
		box(4, "cell", 2, map[string]any{"table": float64(1), "cell": float64(2)}),
		box(5, "note", 3, nil),
	}
}

// leaf is one glyph of owner 7 at slot on page, in box.
func leaf(page, index int, slot, box, copies int64) printtree.Leaf {
	return printtree.Leaf{Page: page, Index: index, Owner: 7, Slot: slot, BoxEntity: box, Copy: copies}
}

// `@{[}l@{=}r@{]}` then a \noalign line: the row's own text before the first cell joins it, the text between two
// cells joins the cell before, the text after the last cell joins the last; the table's own text is no cell's; a note
// in a cell is no table's.
func TestMembershipPlacesTheRowsOwnTextAndLeavesTheRest(t *testing.T) {
	leaves := []printtree.Leaf{
		leaf(1, 0, 1, 2, 0), // "[" (the row's)
		leaf(1, 1, 2, 3, 0), // "a" (cell 1)
		leaf(1, 2, 3, 2, 0), // "=" (the row's)
		leaf(1, 3, 4, 4, 0), // "b" (cell 2)
		leaf(1, 4, 5, 2, 0), // "]" (the row's)
		leaf(1, 5, 6, 1, 0), // "C" (the table's: \noalign)
		leaf(1, 6, 8, 5, 0), // the note's body
	}
	m := NewMembership(tableTree(), leaves)
	if !m.Treed() {
		t.Fatal("not treed")
	}
	want := map[int64]areas.TablePlace{
		1: {Table: 1, Cell: 1, Inserted: true},
		2: {Table: 1, Cell: 1},
		3: {Table: 1, Cell: 1, Inserted: true},
		4: {Table: 1, Cell: 2},
		5: {Table: 1, Cell: 2, Inserted: true},
		6: {Table: 1},
	}
	for slot, place := range want {
		if got, ok := m.Place(7, slot, 1); !ok || got != place {
			t.Errorf("slot %d: %+v %v, want %+v", slot, got, ok, place)
		}
	}
	if _, ok := m.Place(7, 8, 1); ok {
		t.Error("the note in a cell was placed in the table")
	}
}

// A repeated longtable head ships the same owner and slot on two pages: each page keeps its own copy ordinal, and an
// insertion joins the cell of its own copy.
func TestMembershipKeysThePage(t *testing.T) {
	leaves := []printtree.Leaf{
		leaf(1, 0, 1, 3, 0), leaf(1, 1, 2, 2, 0),
		leaf(2, 0, 1, 3, 1), leaf(2, 1, 2, 2, 1),
	}
	m := NewMembership(tableTree(), leaves)
	for page, copy := range map[int64]int64{1: 0, 2: 1} {
		got, ok := m.Place(7, 2, page)
		if want := (areas.TablePlace{Table: 1, Cell: 1, Copy: copy, Inserted: true}); !ok || got != want {
			t.Errorf("page %d: %+v %v, want %+v", page, got, ok, want)
		}
	}
}

// A cell holding only a nested table has no glyph of its own: the outer row's text after it still joins it, and the
// inner row's text joins the inner cell.
func TestMembershipNestedTableCell(t *testing.T) {
	entities := append(tableTree(),
		printtree.Entity{ID: 10, Type: "table", Class: printtree.ClassBox, Parent: 3, Info: map[string]any{"table": float64(2)}},
		printtree.Entity{ID: 11, Type: "row", Class: printtree.ClassBox, Parent: 10, Info: map[string]any{"table": float64(2)}},
		printtree.Entity{ID: 12, Type: "cell", Class: printtree.ClassBox, Parent: 11, Info: map[string]any{"table": float64(2), "cell": float64(5)}})
	leaves := []printtree.Leaf{leaf(1, 0, 1, 12, 0), leaf(1, 1, 2, 11, 0), leaf(1, 2, 3, 2, 0), leaf(1, 3, 4, 4, 0)}
	m := NewMembership(entities, leaves)
	want := map[int64]areas.TablePlace{1: {Table: 2, Cell: 5}, 2: {Table: 2, Cell: 5, Inserted: true},
		3: {Table: 1, Cell: 1, Inserted: true}, 4: {Table: 1, Cell: 2}}
	for slot, place := range want {
		if got, ok := m.Place(7, slot, 1); !ok || got != place {
			t.Errorf("slot %d: %+v %v, want %+v", slot, got, ok, place)
		}
	}
}

// Without a glyph map the membership is untreed and places nothing.
func TestMembershipWithoutGlyphsIsUntreed(t *testing.T) {
	m := NewMembership(tableTree(), nil)
	if m.Treed() {
		t.Fatal("treed without glyphs")
	}
	if _, ok := m.Place(7, 1, 1); ok {
		t.Fatal("placed without glyphs")
	}
}

// A \noalign box declared as its own cell under the table adopts its glyphs into that cell while leaving other
// table-level text outside any cell.
func TestMembershipNoalignCell(t *testing.T) {
	entities := append(tableTree(),
		printtree.Entity{ID: 6, Type: "row", Class: printtree.ClassBox, Parent: 1, Info: map[string]any{"table": float64(1), "row": float64(2), "noalign": true}},
		printtree.Entity{ID: 7, Type: "cell", Class: printtree.ClassBox, Parent: 6, Info: map[string]any{"table": float64(1), "cell": float64(3)}})
	leaves := []printtree.Leaf{
		leaf(1, 0, 1, 3, 0),
		leaf(1, 1, 2, 7, 0),
		leaf(1, 2, 3, 1, 0),
	}
	m := NewMembership(entities, leaves)
	want := map[int64]areas.TablePlace{
		1: {Table: 1, Cell: 1},
		2: {Table: 1, Cell: 3},
		3: {Table: 1},
	}
	for slot, place := range want {
		if got, ok := m.Place(7, slot, 1); !ok || got != place {
			t.Errorf("slot %d: %+v %v, want %+v", slot, got, ok, place)
		}
	}
}

// `r@{.}l` with an empty whole part: the point stands behind the empty cell, as a row without a gap shows; so does each of several texts.
// Without such a row, or where the texts do not make up what printed, the text stays with the cell that printed before it.
func TestMembershipPlacesTheTextBehindAnEmptyCell(t *testing.T) {
	entity := func(id int64, kind string, parent, cell, column int64) printtree.Entity {
		return printtree.Entity{ID: id, Type: kind, Class: printtree.ClassBox, Parent: parent,
			Info: map[string]any{"table": float64(1), "cell": float64(cell), "column": float64(column)}}
	}
	tree := []printtree.Entity{entity(1, "table", 0, 0, 0)}
	for row := range int64(2) {
		at := 10 + 10*row
		tree = append(tree, entity(at, "row", 1, 0, 0))
		for column := int64(1); column <= 4; column++ {
			tree = append(tree, entity(at+column, "cell", at, at+column, column))
		}
	}
	for name, test := range map[string]struct {
		full, gap string // a digit is the column whose cell prints it, any other sign the row's own
		want      []int64
	}{
		"empty whole part":    {"12.34", "1.34", []int64{21, 22, 23, 24}},
		"two empty cells":     {"12.3-4", "1.-4", []int64{21, 22, 23, 24}},
		"one cell after both": {"12.3-4", "12.-", []int64{21, 22, 22, 23}},
		"text before all":     {"(1234", "(234", []int64{21, 22, 23, 24}},
		"no full row":         {"", "1.34", []int64{21, 21, 23, 24}},
		"another text":        {"12.34", "1:34", []int64{21, 21, 23, 24}},
	} {
		var leaves []printtree.Leaf
		for row, text := range []string{test.full, test.gap} {
			for index, sign := range text {
				box := int64(10 + 10*row)
				if sign >= '1' && sign <= '4' {
					box += int64(sign - '0')
				}
				leaves = append(leaves, printtree.Leaf{Page: 1, Index: len(leaves), Owner: int64(row + 1), Slot: int64(index), BoxEntity: box, Text: string(sign)})
			}
		}
		m := NewMembership(tree, leaves)
		for slot, want := range test.want {
			if got, _ := m.Place(2, int64(slot), 1); got.Cell != want {
				t.Errorf("%s: sign %d in cell %d, want %d", name, slot, got.Cell, want)
			}
		}
	}
}

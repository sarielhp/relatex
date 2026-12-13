package formulas

import (
	"testing"

	"github.com/sarielhp/relatex/internal/areas"
	"github.com/sarielhp/relatex/internal/printtree"
)

// The tree of case 20261124-cov3-s-multline (one multline of two lines, the second tagged) beside an align of two
// rows, a float holding an inline formula, a minipage set inside the multline's math and a theorem (a scope entity).
func fixture() []printtree.Entity {
	info := func(pairs ...any) map[string]any {
		m := map[string]any{}
		for i := 0; i < len(pairs); i += 2 {
			m[pairs[i].(string)] = pairs[i+1]
		}
		return m
	}
	return []printtree.Entity{
		{ID: 1, Type: "display", Parent: 0, Info: info("context", float64(1), "environment", "multline")},
		{ID: 2, Type: "math", Parent: 1, Info: info("display", true, "unread", true)},
		{ID: 3, Type: "formula", Parent: 2, Info: info("formula", float64(1), "trial", true)},
		{ID: 4, Type: "minipage", Parent: 2},
		{ID: 8, Type: "formula", Parent: 1, Info: info("formula", float64(5), "display", true, "native_row", true)},
		{ID: 9, Type: "line", Parent: 8, Info: info("formula", float64(5), "line", float64(1), "row", float64(1))},
		{ID: 10, Type: "line", Parent: 8, Info: info("formula", float64(5), "line", float64(2), "row", float64(2), "tag", "(1)")},
		{ID: 11, Type: "display", Parent: 0, Info: info("context", float64(2), "environment", "align")},
		{ID: 13, Type: "formula", Parent: 11, Info: info("formula", float64(7), "native_row", true)},
		{ID: 14, Type: "line", Parent: 13, Info: info("formula", float64(7), "line", float64(1), "row", float64(1), "tag", "(2)")},
		{ID: 12, Type: "formula", Parent: 11, Info: info("formula", float64(6), "native_row", true)},
		{ID: 15, Type: "line", Parent: 12, Info: info("formula", float64(6), "line", float64(1), "row", float64(2))},
		{ID: 20, Type: "float", Parent: 0, Info: info("context", float64(3))},
		{ID: 21, Type: "formula", Parent: 20, Info: info("formula", float64(9))},
		{ID: 30, Type: "float", Parent: 0, Info: info("context", float64(4))},
		{ID: 40, Type: "theorem", Class: printtree.ClassScope, Parent: 0, Info: info("context", float64(12))},
		{ID: 41, Type: "label", Class: printtree.ClassBox, Parent: 0, Info: info("context", float64(12))},
		{ID: 50, Type: "label", Class: printtree.ClassBox, Parent: 30, Info: info("context", float64(13))},
	}
}

// boxes are the context records' box entities: context 10 opened in the minipage 4, the paragraph context 11, the
// theorem context 12 and the section paragraph context 13 (only a bibitem label box carries it) in the main flow.
func boxes() map[int64]int64 { return map[int64]int64{10: 4, 11: 0, 12: 0, 13: 0} }

func TestPlacesReadDisplaysLinesAndTags(t *testing.T) {
	f := New(fixture(), boxes())
	if !f.Treed() {
		t.Fatal("a tree with entities is treed")
	}
	if _, ok := f.Place(1); ok {
		t.Fatal("a trial formula places nothing")
	}
	place, ok := f.Place(5)
	if !ok || place.DisplayContext != 1 || place.Environment != "multline" || place.LastRow() != 2 ||
		len(place.Lines) != 2 || place.Lines[1].Tag != "(1)" {
		t.Fatalf("multline place %+v", place)
	}
	rows := f.InDisplay(2)
	if len(rows) != 2 || rows[0].Formula != 6 || rows[1].Formula != 7 {
		t.Fatalf("align rows %+v, want formulas 6 then 7 (entity order)", rows)
	}
	if rows := f.InDisplay(3); len(rows) != 0 {
		t.Fatalf("a float holds no display rows: %+v", rows)
	}
	if inline, ok := f.Place(9); !ok || inline.Display != 0 {
		t.Fatalf("inline formula %+v", inline)
	}
}

func TestForeignFlows(t *testing.T) {
	f := New(fixture(), boxes())
	for _, test := range []struct {
		formula, context int64
		foreign          bool
	}{
		{5, 13, false}, // a section paragraph's context a later list or bibitem label box carries: that box does not place it
		{5, 0, false},  // the page's main flow holds every formula
		{5, 10, false}, // a context opened in a minipage of the multline's math
		{5, 1, false},  // the display's own context
		{5, 11, false}, // a paragraph TeX broke when the display started: placed by its record, not its capture box
		{5, 3, true},   // a float shipped beside it
		{9, 3, false},  // the float that holds the formula
		{9, 4, true},   // another float
		{9, 10, true},  // a context of another formula's display
		{9, 12, false}, // a theorem context (a scope entity) opened in the main flow
		{5, 12, false}, // the same: its label box, opened later with the same context, does not place it
	} {
		foreign, known := f.Foreign(test.formula, test.context)
		if !known || foreign != test.foreign {
			t.Errorf("Foreign(%d, %d) = %v, %v; want %v", test.formula, test.context, foreign, known, test.foreign)
		}
	}
	if _, known := f.Foreign(1, 0); known {
		t.Error("a trial formula is not placed")
	}
}

// An IEEEeqnarray's cells are direct children of its display's math entity, beside sibling
// formulas (papers6/0519); a single display formula and a boxed align row are not cells.
func TestCellFormulasOfADisplay(t *testing.T) {
	info := func(pairs ...any) map[string]any {
		m := map[string]any{}
		for i := 0; i < len(pairs); i += 2 {
			m[pairs[i].(string)] = pairs[i+1]
		}
		return m
	}
	entities := []printtree.Entity{
		{ID: 1, Type: "display", Parent: 0, Info: info("source", "math_shift")},
		{ID: 2, Type: "math", Parent: 1, Info: info("display", true, "unread", true)},
		{ID: 3, Type: "formula", Parent: 2, Info: info("formula", float64(1))},
		{ID: 4, Type: "formula", Parent: 2, Info: info("formula", float64(2))},
		{ID: 5, Type: "formula", Parent: 2, Info: info("formula", float64(3))},
		{ID: 6, Type: "display", Parent: 0, Info: info("source", "math_shift")},
		{ID: 7, Type: "math", Parent: 6, Info: info("display", true, "unread", true)},
		{ID: 8, Type: "formula", Parent: 7, Info: info("formula", float64(4))},
	}
	f := New(entities, nil)
	for formula := int64(1); formula <= 3; formula++ {
		place, ok := f.Place(formula)
		if !ok || !place.Cells || place.Display != 1 {
			t.Fatalf("cell formula %d place %+v, want a cell of display 1", formula, place)
		}
	}
	if place, ok := f.Place(4); !ok || place.Cells {
		t.Fatalf("a display's only formula %+v is no cell", place)
	}
}

func TestNoTreeIsNoFormulas(t *testing.T) {
	f := New(nil, nil)
	var none areas.Formulas = areas.NoFormulas{}
	if f.Treed() != none.Treed() {
		t.Fatal("an empty tree answers as no formulas area")
	}
	if _, ok := f.Place(5); ok {
		t.Fatal("nothing is placed without a tree")
	}
}

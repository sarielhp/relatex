package areas

import (
	"testing"

	"github.com/sarielhp/relatex/internal/printtree"
)

func TestNoFloats(t *testing.T) {
	var n NoFloats
	if n.Treed() {
		t.Error("Treed() = true, want false")
	}
	if n.IsFloat(7) {
		t.Error("IsFloat(7) = true, want false")
	}
	if got, ok := n.FloatOf(7); got != 0 || ok {
		t.Errorf("FloatOf(7) = (%d, %v), want (0, false)", got, ok)
	}
	if got, ok := n.DisplayFloat(7); got != 0 || ok {
		t.Errorf("DisplayFloat(7) = (%d, %v), want (0, false)", got, ok)
	}
	if got, ok := n.MemberFloat(7); got != 0 || ok {
		t.Errorf("MemberFloat(7) = (%d, %v), want (0, false)", got, ok)
	}
	if got := n.Members(7); got != nil {
		t.Errorf("Members(7) = %v, want nil", got)
	}
}

func TestFloatsHook(t *testing.T) {
	want := []printtree.Entity{{ID: 1}, {ID: 2}}
	boxes := map[int64]int64{3: 1}
	var gotEntities []printtree.Entity
	var gotBoxes map[int64]int64
	hook := FloatsHook(func(entities []printtree.Entity, contextBoxes map[int64]int64) NoFloats {
		gotEntities, gotBoxes = entities, contextBoxes
		return NoFloats{}
	})
	floats := hook(want, boxes)
	if floats == nil {
		t.Fatal("FloatsHook returned a nil Floats")
	}
	if len(gotEntities) != len(want) || gotEntities[0].ID != 1 || gotEntities[1].ID != 2 {
		t.Errorf("entities = %v, want %v", gotEntities, want)
	}
	if gotBoxes[3] != 1 {
		t.Errorf("contextBoxes = %v, want map[3:1]", gotBoxes)
	}
}

func TestNoTables(t *testing.T) {
	var n NoTables
	if n.Treed() {
		t.Error("Treed() = true, want false")
	}
	if place, ok := n.Place(1, 2, 3); ok || place != (TablePlace{}) {
		t.Errorf("Place(1, 2, 3) = (%+v, %v), want zero, false", place, ok)
	}
}

func TestFormulaPlaceLastRow(t *testing.T) {
	if got := (FormulaPlace{}).LastRow(); got != 0 {
		t.Errorf("empty LastRow() = %d, want 0", got)
	}
	p := FormulaPlace{Lines: []FormulaLine{{Line: 1, Row: 2}, {Line: 2, Row: 5}, {Line: 3, Row: 3}}}
	if got := p.LastRow(); got != 5 {
		t.Errorf("LastRow() = %d, want 5", got)
	}
}

func TestNoFormulas(t *testing.T) {
	var n NoFormulas
	if n.Treed() {
		t.Error("Treed() = true, want false")
	}
	if place, ok := n.Place(4); ok || place.Formula != 0 || place.Lines != nil {
		t.Errorf("Place(4) = (%+v, %v), want zero, false", place, ok)
	}
	if got := n.InDisplay(4); got != nil {
		t.Errorf("InDisplay(4) = %v, want nil", got)
	}
	if foreign, known := n.Foreign(4, 5); foreign || known {
		t.Errorf("Foreign(4, 5) = (%v, %v), want (false, false)", foreign, known)
	}
}

func TestNoLists(t *testing.T) {
	var n NoLists
	if n.Treed() {
		t.Error("Treed() = true, want false")
	}
	if got, ok := n.DrawnIn(9); got != 0 || ok {
		t.Errorf("DrawnIn(9) = (%d, %v), want (0, false)", got, ok)
	}
}

func TestNoHeadings(t *testing.T) {
	var n NoHeadings
	if n.Treed() {
		t.Error("Treed() = true, want false")
	}
	if place, ok := n.Heading(9); ok || place != (HeadingPlace{}) {
		t.Errorf("Heading(9) = (%+v, %v), want zero, false", place, ok)
	}
}

type stubFloats struct{ NoFloats }

func TestOrNone(t *testing.T) {
	if got, ok := OrNone(nil).(NoFloats); !ok {
		t.Errorf("OrNone(nil) = %T, want NoFloats", got)
	}
	stub := stubFloats{}
	got := OrNone(stub)
	if _, ok := got.(stubFloats); !ok {
		t.Errorf("OrNone(stub) = %T, want stubFloats", got)
	}
}

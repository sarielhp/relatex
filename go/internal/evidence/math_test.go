package evidence

import "testing"

// empheq sets its alignat in a box (an equation context of its own), then the box in an equation of the
// enclosing paragraph: the composed formula adopts a cell of another entity, but only that kind.
func TestAdoptableCellOfAnEquationContext(t *testing.T) {
	boxed := MathCandidate{Entity: 9, Seq: 5}
	parent := MathCandidate{Entity: 1, Seq: 8}
	m := &mathEvidence{in: MathStreamInput{Equations: []EquationContext{{Entity: 9, Seq: 2}}}}
	if !m.adoptable(boxed, parent) {
		t.Error("a cell of an earlier equation context must be adoptable")
	}
	if m.adoptable(MathCandidate{Entity: 7, Seq: 5}, parent) {
		t.Error("a cell of a foreign entity must not be adoptable")
	}
	if m.adoptable(MathCandidate{Entity: 9, Seq: 1}, parent) {
		t.Error("a cell set before its context opened must not be adoptable")
	}
}

package reading

import (
	"testing"

	"github.com/sarielhp/relatex/internal/omap"
)

// The line 9 of the paragraph 1 ships a minipage with the list 2: the formula 1 of the item 3 is read in it. The formula 2 of a paragraph of
// the line's own part stays with the line, and so do one set outside the line's part and one without a record.
func TestADisplayInABoxIsReadWhereItWasSet(t *testing.T) {
	in := &StreamInput{}
	parents := map[any]any{}
	for _, one := range []struct {
		entity, parent int64
		role           string
	}{{1, 0, "paragraph"}, {2, 0, "ordered_list"}, {3, 2, "list_item"}, {4, 3, "paragraph"}, {5, 0, "paragraph"}, {6, 0, "theorem"}} {
		in.Contexts = append(in.Contexts, ContextRecord{Entity: one.entity, Parent: one.parent, Role: one.role})
		parents[one.entity] = one.parent
	}
	formulas := omap.New[any, *FormulaCandidate]()
	for formula, entity := range map[int64]int64{1: 4, 2: 5, 3: 6} {
		formulas.Set(formula, &FormulaCandidate{Formula: formula, Entity: entity, Display: true})
	}
	e := &Evidence{input: in, parents: parents, formulas: formulas}
	for _, one := range []struct{ formula, line, want int64 }{{1, 1, 4}, {2, 1, 1}, {1, 3, 3}, {3, 3, 3}, {9, 1, 1}} {
		if got := e.setIn(one.formula, &FlowCandidate{Owner: int64(9), Entity: one.line}); got.Entity != one.want || got.Owner != int64(9) {
			t.Errorf("formula %d in a line of %d: read in %v, not in %d", one.formula, one.line, got.Entity, one.want)
		}
	}
	display, number := &Block{Type: "display_math", Owner: int64(9), Entity: int64(4)}, &Block{Type: "paragraph", Owner: int64(9), Entity: int64(1)}
	if !numbers(display, number) || numbers(display, &Block{Type: "paragraph", Owner: int64(8), Entity: int64(1)}) {
		t.Error("the number of a formula stands in the formula's line")
	}
}

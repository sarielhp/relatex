package reading

import (
	"testing"

	"github.com/sarielhp/relatex/internal/omap"
)

// A formula built after a finished line, before another line box of the same place, opens that line; one built before
// its box, or with no such box behind it, stays with the finished one.
func TestAFormulaOpensTheNextLine(t *testing.T) {
	for name, test := range map[string]struct {
		formula int64
		next    *FlowCandidate
		want    bool
	}{
		"next line":       {7, &FlowCandidate{Group: "adjusted_hbox", Entity: int64(0)}, true},
		"own box":         {4, &FlowCandidate{Group: "adjusted_hbox", Entity: int64(0)}, false},
		"nothing behind":  {7, nil, false},
		"a paragraph":     {7, &FlowCandidate{Group: "paragraph", Entity: int64(0)}, false},
		"another caption": {7, &FlowCandidate{Group: "hbox", Entity: int64(3)}, false},
	} {
		formula := &FlowCandidate{Owner: test.formula, Group: "math", Entity: int64(0)}
		finished := &FlowCandidate{Owner: int64(6), Group: "adjusted_hbox", Entity: int64(0)}
		evidence := &Evidence{owners: omap.New[any, *FlowCandidate]()}
		evidence.owners.Set(int64(6), finished)
		evidence.owners.Set(test.formula, formula)
		evidence.owners.Set(int64(8), &FlowCandidate{Owner: int64(8), Group: "math", Entity: int64(0)})
		if test.next != nil {
			evidence.owners.Set(int64(9), test.next)
		}
		if got := evidence.opensNextLine(finished, formula); got != test.want {
			t.Errorf("%s: %v, want %v", name, got, test.want)
		}
	}
}

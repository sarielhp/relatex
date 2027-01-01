package reading

import (
	"testing"

	"github.com/sarielhp/relatex/internal/omap"
)

// The box behind a formula ends its line, unless TeX marked it as the number of the equation (fleqn, papers/1237).
func TestTheNumberOfAnEquationEndsNoFormulaLine(t *testing.T) {
	for name, tag := range map[string]bool{"line": false, "number": true} {
		formula := &FlowCandidate{Owner: int64(1), Group: "math", Entity: int64(1)}
		box := &FlowCandidate{Owner: int64(2), Group: "hbox", Entity: int64(1), Items: []*FlowItem{{Type: "text", Text: "(1)", Space: " ", Tag: tag}}}
		evidence := &Evidence{activeSlot: 1, mathSpace: map[ruleKey]string{{int64(1), int64(1)}: ""}, owners: omap.New[any, *FlowCandidate]()}
		evidence.owners.Set(int64(1), formula)
		last := &Block{Type: "paragraph", Entity: int64(1), Content: []*Span{{Type: "math"}}}
		if got := evidence.endsFormulaBox(last, int64(1), box); got == tag {
			t.Errorf("%s: joined %v", name, got)
		}
	}
}

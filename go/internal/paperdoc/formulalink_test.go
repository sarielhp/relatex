package paperdoc

import (
	"testing"
)

// TestFormulaLinkNamesItsLabelsTarget: a formula inside a \hyperref text carries the link's
// label and that label's target; another target, a missing half or a link on text is invalid.
func TestFormulaLinkNamesItsLabelsTarget(t *testing.T) {
	v := &validation{doc: &Document{Labels: map[string]*Label{"dfn:a": {Target: "n-1"}}}}
	v.validateMathLink(SpanFromMap(map[string]any{"type": "math", "node": "m", "link_label": "dfn:a", "link_target": "n-1"}))
	v.validateMathLink(SpanFromMap(map[string]any{"type": "math", "node": "m"}))
	for _, span := range []map[string]any{
		{"type": "math", "link_label": "dfn:a", "link_target": "n-2"},
		{"type": "math", "link_label": "dfn:a"},
		{"type": "math", "link_label": "dfn:b", "link_target": "n-1"},
		{"type": "text", "link_label": "dfn:a", "link_target": "n-1"},
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("accepted %v", span)
				}
			}()
			v.validateMathLink(SpanFromMap(span))
		}()
	}
}

package paperdoc

import (
	"math"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
)

func rejectsRuleAfter(node *Node) (failed bool) {
	defer func() { failed = recover() != nil }()
	validateRuleAfter(node)
	return false
}

func TestRuleAfterValidationAndRoundTrip(t *testing.T) {
	valid := []map[string]any{
		{"type": "paragraph", "rule_after": map[string]any{"width": float64(1), "thickness_pt": 0.4, "align": "center"}},
		{"type": "heading", "rule_after": map[string]any{"width": 0.25, "thickness_pt": 1.5, "align": "left"}},
		{"type": "figure_float", "rule_after": map[string]any{"width": 0.3, "thickness_pt": 0.5, "align": "center"}},
		{"type": "paragraph", "rule_after": map[string]any{"width": int64(1), "thickness_pt": int64(1), "align": "center"}},
	}
	for _, raw := range valid {
		node := NodeFromMap(raw)
		validateRuleAfter(node)
		if node.RuleAfter == nil {
			t.Fatalf("RuleAfter not decoded from %v", raw)
		}
		round := NodeFromMap(node.Map())
		if round.RuleAfter == nil || !canonjson.Equal(round.RuleAfter.Map(), node.RuleAfter.Map()) {
			t.Fatalf("round-trip mismatch: %v vs %v", round.RuleAfter, node.RuleAfter)
		}
	}

	invalid := []struct {
		kind string
		rule any
	}{
		{"section", map[string]any{"width": 1.0, "thickness_pt": 0.4, "align": "center"}},
		{"float_caption", map[string]any{"width": 1.0, "thickness_pt": 0.4, "align": "center"}},
		{"display_math", map[string]any{"width": 1.0, "thickness_pt": 0.4, "align": "center"}},
		{"paragraph", map[string]any{"width": 0.0, "thickness_pt": 0.4, "align": "center"}},
		{"paragraph", map[string]any{"width": 1.1, "thickness_pt": 0.4, "align": "center"}},
		{"paragraph", map[string]any{"width": math.NaN(), "thickness_pt": 0.4, "align": "center"}},
		{"paragraph", map[string]any{"width": 0.5, "thickness_pt": 0.0, "align": "center"}},
		{"paragraph", map[string]any{"width": 0.5, "thickness_pt": 1.6, "align": "center"}},
		{"paragraph", map[string]any{"width": 0.5, "thickness_pt": 0.4, "align": "right"}},
		{"paragraph", map[string]any{"width": 0.5, "thickness_pt": 0.4, "align": "center", "extra": true}},
		{"paragraph", map[string]any{"width": 0.5, "align": "center"}},
		{"paragraph", "center"},
	}
	for _, tc := range invalid {
		if !rejectsRuleAfter(NodeFromMap(map[string]any{"type": tc.kind, "rule_after": tc.rule})) {
			t.Errorf("accepted invalid rule_after: %s %v", tc.kind, tc.rule)
		}
	}
}

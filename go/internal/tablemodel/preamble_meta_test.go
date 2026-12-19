package tablemodel

import (
	"slices"
	"testing"
)

func TestDecodeGridPreambleMeta(t *testing.T) {
	raw := map[string]any{
		"schema_version":     Version,
		"row_count":          int64(1),
		"column_count":       int64(2),
		"cells":              []any{},
		"vrules":             []any{int64(1), int64(2), int64(0)},
		"rule_width_sp":      int64(52429),
		"double_rule_sep_sp": int64(131072),
		"booktabs_rules": map[string]any{
			"heavy_rule_width_sp": int64(52429),
			"light_rule_width_sp": int64(32768),
		},
	}
	grid, err := DecodeGrid(raw)
	if err != nil {
		t.Fatalf("DecodeGrid failed: %v", err)
	}
	if !slices.Equal(grid.VRules, []int64{1, 2, 0}) ||
		grid.RuleWidthSP == nil || *grid.RuleWidthSP != 52429 ||
		grid.DoubleRuleSepSP == nil || *grid.DoubleRuleSepSP != 131072 ||
		grid.BooktabsRules == nil ||
		grid.BooktabsRules.HeavyRuleWidthSP == nil || *grid.BooktabsRules.HeavyRuleWidthSP != 52429 ||
		grid.BooktabsRules.LightRuleWidthSP == nil || *grid.BooktabsRules.LightRuleWidthSP != 32768 ||
		grid.BooktabsRules.CmidRuleWidthSP != nil {
		t.Fatalf("unexpected decoded preamble meta: %+v", grid)
	}
	if DecodeBooktabsRules(map[string]any{}) != nil {
		t.Fatal("empty booktabs_rules should decode to nil")
	}
}

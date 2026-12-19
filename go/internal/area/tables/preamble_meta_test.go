package tables

import (
	"slices"
	"testing"

	"github.com/sarielhp/relatex/internal/tablemodel"
)

func TestDecodeRichPreambleMetaAndRoundTrip(t *testing.T) {
	records := []map[string]any{
		{"protocol": "0.6", "extensions": []any{"tables-0.2"}},
		{
			"kind":               "rich_table",
			"seq":                int64(5),
			"type":               "preamble",
			"source":             RichSource,
			"table":              int64(1),
			"preamble":           "|l||c|r|",
			"vrules":             []any{int64(1), int64(2), int64(1), int64(1)},
			"rule_width_sp":      int64(78643),
			"double_rule_sep_sp": int64(196608),
			"booktabs_rules": map[string]any{
				"heavy_rule_width_sp": int64(52429),
				"light_rule_width_sp": int64(32768),
				"cmidrule_width_sp":   int64(19661),
			},
		},
	}
	in, err := DecodeRichStream(records)
	if err != nil {
		t.Fatalf("DecodeRichStream failed: %v", err)
	}
	if len(in.Events) != 1 || in.Events[0].Type != "preamble" || in.Events[0].PreambleMeta == nil {
		t.Fatalf("expected one preamble event, got %+v", in.Events)
	}
	meta := in.Events[0].PreambleMeta
	if !slices.Equal(meta.VRules, []int64{1, 2, 1, 1}) ||
		meta.RuleWidthSP == nil || *meta.RuleWidthSP != 78643 ||
		meta.DoubleRuleSepSP == nil || *meta.DoubleRuleSepSP != 196608 ||
		meta.BooktabsRules == nil || *meta.BooktabsRules.HeavyRuleWidthSP != 52429 {
		t.Fatalf("unexpected preamble meta: %+v", meta)
	}
	grid := &RichGrid{
		SchemaVersion:   tablemodel.Version,
		RowCount:        1,
		ColumnCount:     3,
		Cells:           []*GridCell{},
		VRules:          meta.VRules,
		RuleWidthSP:     meta.RuleWidthSP,
		DoubleRuleSepSP: meta.DoubleRuleSepSP,
		BooktabsRules:   meta.BooktabsRules,
	}
	encoded := encodeObject(grid)
	decoded := decodeObject[RichGrid](encoded)
	if !slices.Equal(decoded.VRules, []int64{1, 2, 1, 1}) ||
		decoded.RuleWidthSP == nil || *decoded.RuleWidthSP != 78643 ||
		decoded.DoubleRuleSepSP == nil || *decoded.DoubleRuleSepSP != 196608 ||
		decoded.BooktabsRules == nil || *decoded.BooktabsRules.LightRuleWidthSP != 32768 ||
		*decoded.BooktabsRules.CmidRuleWidthSP != 19661 {
		t.Fatalf("RichGrid preamble round-trip mismatch: %+v", decoded)
	}
}

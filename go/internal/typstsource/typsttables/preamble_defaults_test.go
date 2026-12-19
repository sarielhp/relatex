package typsttables

import (
	"slices"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
)

func TestTableRuleDefaultsPrecedence(t *testing.T) {
	ctx := &core.Ctx{
		Doc: core.DocFacts{
			Document: &paperdoc.Document{
				PageGeometry: &paperdoc.PageGeometry{
					TabColSepSP:      new(int64(2 * 65536)),
					ArrayRuleWidthSP: new(int64(52429)),  // 0.8pt
					DoubleRuleSepSP:  new(int64(196608)), // 3.0pt
					HeavyRuleWidthSP: new(int64(65536)),  // 1.0pt
				},
			},
		},
	}
	grid := &paperdoc.Grid{
		Extra: map[string]any{
			"rule_width_sp":      int64(78643),  // 1.2pt overrides doc 0.8pt
			"double_rule_sep_sp": int64(163840), // 2.5pt overrides doc 3.0pt
			"vrules":             []any{int64(1), int64(2), int64(0)},
		},
	}
	defaults := tableRuleDefaultsFor(ctx, grid)
	if !defaults.hasTabColSep || defaults.paddingPT() != 2.0 {
		t.Fatalf("paddingPT = %v (has=%v), want 2.0", defaults.paddingPT(), defaults.hasTabColSep)
	}
	if round2(defaults.ruleWidthPT) != 1.2 || round2(defaults.doubleRuleSepPT) != 2.5 || round2(defaults.heavyRulePT) != 1.0 {
		t.Fatalf("unexpected defaults: %+v", defaults)
	}
	if !slices.Equal(defaults.vrules, []int64{1, 2, 0}) {
		t.Fatalf("vrules = %v, want [1 2 0]", defaults.vrules)
	}
	rules := defaults.vruleFallbackRules(2, 3)
	if len(rules) != 2 || rules[0].thickness != 1.2 || rules[1].style != "double" || rules[1].gap != 2.5 {
		t.Fatalf("vruleFallbackRules = %+v", rules)
	}
}

func TestDoubleGapAndLineUseObservedDefaults(t *testing.T) {
	rule := tableRule{axis: "horizontal", style: "double", start: 0, end: 2, y: 1, thickness: 4.5}
	if got := doubleGap(rule, 2.5); got != 2.5 {
		t.Fatalf("doubleGap with observed sep = %v, want 2.5", got)
	}
	if got := doubleLine(rule, 0.8); got != 0.8 {
		t.Fatalf("doubleLine with observed rule width = %v, want 0.8", got)
	}
	painted := tableRule{axis: "horizontal", style: "double", start: 0, end: 2, y: 1, thickness: 3.0, line: 0.4, gap: 1.8}
	if got := doubleGap(painted, 2.5); got != 1.8 {
		t.Fatalf("painted doubleGap should win over default: got %v, want 1.8", got)
	}
	if got := doubleLine(painted, 0.8); got != 0.4 {
		t.Fatalf("painted doubleLine should win over default: got %v, want 0.4", got)
	}
	body := typstTableBodyScaled([]tableRule{rule}, 2, 2, nil, false, false, nil, false, tableRuleDefaults{
		ruleWidthPT:     0.8,
		doubleRuleSepPT: 2.5,
	})
	if body.rowsArg != "(auto, 2.5pt, auto)" {
		t.Fatalf("rowsArg = %q, want (auto, 2.5pt, auto)", body.rowsArg)
	}
	if got := strings.Join(body.before[1], ", "); !strings.Contains(got, "stroke: 0.8pt") {
		t.Fatalf("expected 0.8pt stroke from observed ruleWidthPT, got %q", got)
	}
}

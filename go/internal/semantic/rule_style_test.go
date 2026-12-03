package semantic

import (
	"testing"

	"github.com/sarielhp/relatex/internal/tablemodel"
)

// A solid rule's tuple has no style fields; a dashed one its dash and gap, a double one its line and
// gap, for table_layout.typ to draw.
func TestRuleStyleFields(t *testing.T) {
	cases := []struct {
		name string
		rule tablemodel.RuleLook
		want string
	}{
		{"solid", tablemodel.RuleLook{}, ""},
		{"dashed", tablemodel.RuleLook{Style: "dashed", DashSP: int64(262_144), HasDashSP: true, GapSP: int64(131_072), HasGapSP: true}, `, style: "dashed", dash: 3.985056039850561pt, gap: 1.9925280199252804pt`},
		{"double", tablemodel.RuleLook{Style: "double", LineSP: int64(65_536), HasLineSP: true, GapSP: int64(131_072), HasGapSP: true}, `, style: "double", gap: 1.9925280199252804pt, line: 0.9962640099626402pt`},
	}
	for _, test := range cases {
		if got := ruleStyleFields(test.rule); got != test.want {
			t.Errorf("%s: %q, want %q", test.name, got, test.want)
		}
	}
}

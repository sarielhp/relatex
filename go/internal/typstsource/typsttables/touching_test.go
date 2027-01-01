package typsttables

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

func across(offset, thickness float64) tableRule {
	return tableRule{axis: "horizontal", end: 3, y: 2, offset: offset, thickness: thickness, side: "bottom"}
}

// Lines with nothing between them are one line as thick as they are together; with a space between them they are two.
func TestTouchingLinesAreOneLine(t *testing.T) {
	for name, want := range map[string]struct {
		rules []tableRule
		style string
		thick float64
	}{
		"two":               {[]tableRule{across(0.2, 0.4), across(0.6, 0.4)}, "", 0.8},
		"of two weights":    {[]tableRule{across(0.2, 0.4), across(0.8, 0.8)}, "", 1.2},
		"three":             {[]tableRule{across(0.2, 0.4), across(0.4, 0.8), across(0.8, 0.8)}, "", 1.2},
		"the same twice":    {[]tableRule{across(0.2, 0.4), across(0.21, 0.4)}, "", 0.41},
		"after a double":    {[]tableRule{across(0.2, 0.4), across(2.6, 0.4), across(3, 0.4)}, "double", 3.2},
		"apart is a double": {[]tableRule{across(0.2, 0.4), across(2.6, 0.4)}, "double", 2.8},
	} {
		joined := pairDoubles(want.rules)
		if len(joined) != 1 || joined[0].style != want.style || round2(joined[0].thickness) != want.thick {
			t.Errorf("%s: %+v, want one line %q of %v", name, joined, want.style, want.thick)
		}
	}
}

// The layout gives two lines of one weight as one double rule, also when the gap between them is nothing.
func TestADoubleRuleWithoutAGapIsOneLine(t *testing.T) {
	cell := paperdoc.CellFromMap(map[string]any{"row": int64(0), "column": int64(0), "rowspan": int64(1), "colspan": int64(1)})
	for gap, want := range map[int64]string{0: "", 2 * 65536: "double"} {
		total := 2*26214 + gap
		rule, ok := segmentRule(cell, tablemodel.RuleSegment{
			Axis: "horizontal", Side: "bottom", Start: int64(0), End: int64(1), OffsetSP: int64(0), ThicknessSP: total,
			Look: tablemodel.RuleLook{Style: "double", LineSP: int64(26214), HasLineSP: true, GapSP: gap, HasGapSP: true},
		}, nil)
		if !ok || rule.style != want || rule.thickness != round2(spPoints(total)) {
			t.Errorf("gap %d: %+v, want style %q", gap, rule, want)
		}
	}
}

// The rule before a \multicolumn{2}{|c|} is there twice in its row: it is one line of 0.8pt there and one of 0.4pt below.
func TestUprightRulesThatTouchInOneRowAreOneLineThere(t *testing.T) {
	column := tableRule{axis: "vertical", y: 1, end: 4, thickness: 0.4, side: "right"}
	head := tableRule{axis: "vertical", y: 1, end: 1, thickness: 0.4, offset: 0.4, side: "right"}
	rules := mergeRules([]tableRule{column, head})
	if len(rules) != 2 || rules[0].thickness != 0.8 || rules[0].end != 1 || rules[0].style != "" ||
		rules[1].thickness != 0.4 || rules[1].start != 1 || rules[1].end != 4 || rules[1].atRight {
		t.Errorf("rules %+v, want 0.8pt in the first row and 0.4pt in the rows below", rules)
	}
}

// The same after a double rule (||): the thick line is the second one of the double rule in that row.
func TestAnUprightRuleThatTouchesADoubleOne(t *testing.T) {
	line := func(offset float64, end int) tableRule {
		return tableRule{axis: "vertical", y: 1, end: end, thickness: 0.4, offset: offset, side: "right"}
	}
	rules := mergeRules([]tableRule{line(0, 3), line(2.4, 3), line(2.8, 1)})
	if len(rules) != 2 || rules[0].style != "double" || rules[1].style != "double" {
		t.Fatalf("rules %+v, want a double rule in the first row and one below", rules)
	}
	for _, rule := range rules {
		want := 0.4
		if rule.start == 0 {
			want = 0.8
		}
		if rule.line != 0.4 || rule.line2 != want || rule.gap != 2 {
			t.Errorf("double rule %+v, want lines 0.4 and %v with 2pt between them", rule, want)
		}
	}
}

// The layout gives the first two of three lines as a double rule; the third touches its second line, which is thicker for it.
func TestALineThatTouchesADoubleRule(t *testing.T) {
	double := across(1.4, 2.8)
	double.style, double.line, double.gap = "double", 0.4, 2
	for offset, want := range map[float64][2]float64{3: {0.4, 0.8}, -0.2: {0.8, 0.4}} {
		for _, rules := range [][]tableRule{{double, across(offset, 0.4)}, {across(offset, 0.4), double}} {
			joined := pairDoubles(rules)
			if len(joined) != 1 || joined[0].line != want[0] || joined[0].line2 != want[1] || joined[0].gap != 2 || joined[0].thickness != 3.2 {
				t.Errorf("line at %v: %+v, want lines %v", offset, joined, want)
			}
		}
	}
	if apart := pairDoubles([]tableRule{double, across(5, 0.4)}); len(apart) != 2 {
		t.Errorf("rules %+v, want the double rule and the line below it", apart)
	}
}

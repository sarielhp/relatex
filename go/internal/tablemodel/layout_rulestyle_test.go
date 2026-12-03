package tablemodel

import (
	"github.com/sarielhp/relatex/internal/canonjson"
	"testing"

	"github.com/sarielhp/relatex/internal/tablemodel/tablefixture"
)

// gapped is a two-row, two-column table whose second row lies gap sp lower (the row gap \hline\hline
// and hhline's rules fill), with the rules given: a rule is {x, y, width, height} relative to the
// table's origin and the first row's top, plus any extra keys.
func gapped(t *testing.T, gap int64, rules ...map[string]any) *Layout {
	t.Helper()
	rows := [][]tablefixture.Cell{{{Text: "A"}, {Text: "B"}}, {{Text: "C"}, {Text: "D"}}}
	grid := tablefixture.Grid(rows, nil)
	fragment := grid["native_fragments"].([]any)[0].(map[string]any)
	natives := fragment["rows"].([]any)
	second := natives[1].(map[string]any)
	origin := second["origin_sp"].([]any)
	second["origin_sp"] = []any{origin[0], origin[1].(float64) + float64(gap)}
	fragment["rules"] = []any{}
	first := natives[0].(map[string]any)
	left, top := first["origin_sp"].([]any)[0].(float64), first["origin_sp"].([]any)[1].(float64)
	for _, rule := range rules {
		rect := rule["rect_sp"].([]any)
		rule["rect_sp"] = []any{left + rect[0].(float64), top + rect[1].(float64), rect[2], rect[3]}
		rule["math"], rule["in_row"] = false, false
		fragment["rules"] = append(fragment["rules"].([]any), rule)
	}
	return testLayout(t, grid)
}

func rect(x, y float64, width, height int64) []any { return []any{x, y, width, height} }

func segmentsOf(l *Layout, id string) []map[string]any {
	rules := l.RulesFor(l.cell(id))
	result := make([]map[string]any, len(rules))
	for index, rule := range rules {
		result[index] = rule.BrowserRecord()
	}
	return result
}

const (
	line       = int64(26_214)
	boundary   = 700_000.0 // the first row's height and depth
	rowGap     = int64(183_500)
	columnSpan = int64(4_000_000)
)

// Two rules with only the gap between them are one border of style double and the true total width,
// on the lower edge of the row above; the row below has no rule of its own.
func TestDoubleRuleIsOneBorder(t *testing.T) {
	l := gapped(t, rowGap,
		map[string]any{"rect_sp": rect(0, boundary, columnSpan, line)},
		map[string]any{"rect_sp": rect(0, boundary+float64(rowGap-line), columnSpan, line)})
	above := segmentsOf(l, "c0-0")
	if len(above) != 1 {
		t.Fatalf("segments above: %v", above)
	}
	rule := above[0]
	if rule["style"] != "double" || !canonjson.Equal(rule["thickness_sp"], rowGap) || !canonjson.Equal(rule["line_sp"], line) || !canonjson.Equal(rule["gap_sp"], rowGap-2*line) {
		t.Errorf("double rule: %v", rule)
	}
	if below := segmentsOf(l, "c1-0"); len(below) != 0 {
		t.Errorf("the lower row kept a rule: %v", below)
	}
}

// A short double rule (hhline's cap at a '|', wider than a line is thick, narrower than the gap it
// spans is tall) is still a horizontal border.
func TestShortDoubleRuleStaysHorizontal(t *testing.T) {
	l := gapped(t, rowGap,
		map[string]any{"rect_sp": rect(0, boundary, 131_072, line)},
		map[string]any{"rect_sp": rect(0, boundary+float64(rowGap-line), 131_072, line)})
	above := segmentsOf(l, "c0-0")
	if len(above) != 1 || above[0]["axis"] != "horizontal" || above[0]["style"] != "double" {
		t.Errorf("short double rule: %v", above)
	}
}

// A double rule counts as two lines of a line's thickness, as its two rules did, so a header rule
// is as strong as before.
func TestDoubleRuleIsTwoBoundaryLines(t *testing.T) {
	l := gapped(t, rowGap,
		map[string]any{"rect_sp": rect(0, boundary, columnSpan, line)},
		map[string]any{"rect_sp": rect(0, boundary+float64(rowGap-line), columnSpan, line)})
	rules := l.axisRules(horizontalAxis)[1]
	if len(rules) != 4 || ruleLines(rules[:2]) != 2 || ruleThickness(rules) != float64(line) {
		t.Errorf("boundary rules: %v", rules)
	}
}

// A rule painted on both sides of a page break (longtable's \hline under the last row of a page and over
// the first of the next) lies a quantum to either side of the boundary: one line, not a double rule.
func TestPageBreakRuleIsOneLine(t *testing.T) {
	under := boundaryRule{from: 0, to: 100, side: "bottom", centre: 1, thickness: float64(line)}
	over := boundaryRule{from: 0, to: 100, side: "top", centre: -1, thickness: float64(line)}
	if lines := ruleLines([]boundaryRule{under, over}); lines != 1 {
		t.Errorf("page-break rule: %d lines", lines)
	}
	double := boundaryRule{from: 0, to: 100, side: "double", centre: 10, thickness: float64(line)}
	if lines := ruleLines([]boundaryRule{under, over, double}); lines != 2 {
		t.Errorf("double rule at a page break: %d lines", lines)
	}
}

// A vertical pair (a '||' column) merges alike.
func TestDoubleColumnIsOneBorder(t *testing.T) {
	l := gapped(t, 0,
		map[string]any{"rect_sp": rect(2_000_000-65_536-13_107, 0, line, 700_000)},
		map[string]any{"rect_sp": rect(2_000_000+65_536-13_107, 0, line, 700_000)})
	segments := segmentsOf(l, "c0-0")
	if len(segments) != 1 || segments[0]["style"] != "double" || !canonjson.Equal(segments[0]["thickness_sp"], 2*65_536+line) {
		t.Errorf("double column: %v", segments)
	}
}

// Rules with a row between them, of another extent, or a gap wider than a double rule's are separate.
func TestSeparateRulesStaySeparate(t *testing.T) {
	apart := gapped(t, 0,
		map[string]any{"rect_sp": rect(0, boundary-300_000, columnSpan, line)},
		map[string]any{"rect_sp": rect(0, boundary+10_000, columnSpan, line)})
	for _, id := range []string{"c0-0", "c1-0"} {
		for _, rule := range segmentsOf(apart, id) {
			if rule["style"] != nil {
				t.Errorf("%s: rules around a row merged: %v", id, rule)
			}
		}
	}
	shorter := gapped(t, rowGap,
		map[string]any{"rect_sp": rect(0, boundary, columnSpan, line)},
		map[string]any{"rect_sp": rect(0, boundary+float64(rowGap-line), columnSpan/2, line)})
	if rule := segmentsOf(shorter, "c0-0")[0]; rule["style"] != nil {
		t.Errorf("rules of another extent merged: %v", rule)
	}
	wide := gapped(t, 500_000,
		map[string]any{"rect_sp": rect(0, boundary, columnSpan, line)},
		map[string]any{"rect_sp": rect(0, boundary+500_000-float64(line), columnSpan, line)})
	if rule := segmentsOf(wide, "c0-0")[0]; rule["style"] != nil {
		t.Errorf("rules far apart merged: %v", rule)
	}
}

// A dashed rule keeps its style, dash and gap; one a dot long is dotted.
func TestDashedRuleKeepsItsStyle(t *testing.T) {
	l := gapped(t, rowGap,
		map[string]any{"rect_sp": rect(0, boundary, columnSpan, line), "rule_style": "dashed", "dash_sp": int64(262_144), "gap_sp": int64(262_144)},
		map[string]any{"rect_sp": rect(0, boundary+float64(rowGap-line), columnSpan, line), "rule_style": "dotted", "dash_sp": line, "gap_sp": line})
	if rule := segmentsOf(l, "c0-0")[0]; rule["style"] != "dashed" || !canonjson.Equal(rule["dash_sp"], int64(262_144)) || !canonjson.Equal(rule["gap_sp"], int64(262_144)) {
		t.Errorf("dashed rule: %v", rule)
	}
	if rule := segmentsOf(l, "c1-0")[0]; rule["style"] != "dotted" {
		t.Errorf("dotted rule: %v", rule)
	}
}

// A rule the collector recorded an ink for (rule_paint, carried into the fragment's rule) keeps it on its segment;
// a rule with none stays as it was, and a double rule keeps the ink only when its lines share it.
func TestSegmentKeepsItsRulesInk(t *testing.T) {
	l := gapped(t, rowGap, map[string]any{"rect_sp": rect(0, boundary, columnSpan, line), "color": "#23373b"})
	if got := segmentsOf(l, "c0-0"); len(got) != 1 || got[0]["color"] != "#23373b" {
		t.Errorf("inked rule: %v", got)
	}
	l = gapped(t, rowGap, map[string]any{"rect_sp": rect(0, boundary, columnSpan, line)})
	if got := segmentsOf(l, "c0-0"); len(got) != 1 || got[0]["color"] != nil {
		t.Errorf("plain rule: %v", got)
	}
	double := func(second string) []map[string]any {
		return segmentsOf(gapped(t, rowGap,
			map[string]any{"rect_sp": rect(0, boundary, columnSpan, line), "color": "#23373b"},
			map[string]any{"rect_sp": rect(0, boundary+float64(rowGap-line), columnSpan, line), "color": second}), "c0-0")
	}
	if got := double("#23373b"); len(got) != 1 || got[0]["style"] != "double" || got[0]["color"] != "#23373b" {
		t.Errorf("double rule of one ink: %v", got)
	}
	if got := double("#a61916"); len(got) != 1 || got[0]["color"] != nil {
		t.Errorf("double rule of two inks: %v", got)
	}
}

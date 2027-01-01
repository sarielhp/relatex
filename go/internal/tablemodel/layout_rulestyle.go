package tablemodel

import (
	"math"
	"sort"

	"github.com/sarielhp/relatex/internal/rubynum"
)

// The style of a rule. A rule segment is solid unless it says otherwise:
//
//   - dashed or dotted: the painted rule was drawn as dashes (arydshln's \hdashline, \cdashline and
//     ':' / ';' columns); style is "dashed" or "dotted" and dash_sp and gap_sp are the lengths of a
//     dash and of the gap after it. The segment spans the whole rule, as a solid one would.
//   - double: two parallel rules with nothing between them but the gap (hhline's '=', '||' columns,
//     \hline\hline) are one segment of the total width, from the outer edge of the first line to the
//     outer edge of the second, with style "double", line_sp the thickness of each line and gap_sp
//     the gap between them.

// doubleGapSP is the widest gap between two rules that are one double rule: 3 pt in sp. TeX's
// \doublerulesep is 2 pt.
const doubleGapSP = 3 * 65_536

// pairQuantum is the tolerance (sp) of two rules being the same rectangle in one dimension.
const pairQuantum = 2.0

// paintedRule is a native rule of a fragment as the layout reads it: its rectangle and the look
// the segment gets (empty for a solid black rule).
type paintedRule struct {
	rect     [4]any
	vertical bool
	look     RuleLook
	areaFill bool
}

// ruleSpan is a rule of the fragment that may be one line of a double rule.
type ruleSpan struct {
	index    int
	rect     [4]float64
	vertical bool
}

// paintedRules are the fragment's native rules with each double rule merged into one.
func paintedRules(fragment *NativeFragment) ([]paintedRule, error) {
	list := fragment.Rules
	pairs, err := doublePairs(fragment, list)
	if err != nil {
		return nil, err
	}
	result := []paintedRule{}
	merged := map[int]bool{}
	for _, second := range pairs {
		merged[second] = true
	}
	for index, rule := range list {
		drawn, err := drawnRule(rule)
		if err != nil {
			return nil, err
		}
		if !drawn || merged[index] {
			continue
		}
		if second, ok := pairs[index]; ok {
			painted := mergedRule(rule.RectSP, list[second].RectSP)
			if ink := sharedInk(rule, list[second]); ink != "" {
				painted.look.Color = ink
			}
			result = append(result, painted)
			continue
		}
		areaFill, err := AreaFillRule(rule)
		if err != nil {
			return nil, err
		}
		rect := rule.RectSP
		result = append(result, paintedRule{
			rect:     [4]any{rect[0], rect[1], rect[2], rect[3]},
			vertical: rubynum.Less(rect[2], rect[3]),
			look:     withInk(dashLook(rule), rule),
			areaFill: areaFill,
		})
	}
	return result, nil
}

// drawnRule reports whether the layout places the rule.
func drawnRule(rule *NativeRule) (bool, error) {
	if rule.Math {
		return false, nil
	}
	fill, err := CellFillRule(rule)
	return !fill, err
}

// dashLook is the look of a dashed or dotted rule: its style and its dash and gap.
func dashLook(rule *NativeRule) RuleLook {
	if rule.RuleStyle == "" {
		return RuleLook{}
	}
	return RuleLook{
		Style:     rule.RuleStyle,
		DashSP:    rule.DashSP,
		HasDashSP: rule.HasDashSP,
		GapSP:     rule.GapSP,
		HasGapSP:  rule.HasGapSP,
	}
}

// withInk adds the rule's own ink (its collector-recorded fill, #rrggbb; black is not recorded) to its look.
func withInk(look RuleLook, rule *NativeRule) RuleLook {
	if rule.Color != "" {
		look.Color = rule.Color
	}
	return look
}

// sharedInk is the ink two lines of a double rule share, "" where they differ or are black.
func sharedInk(first, second *NativeRule) string {
	if first.Color != second.Color {
		return ""
	}
	return first.Color
}

// mergedRule is the one rule of a double rule whose lines are the rectangles first and second.
func mergedRule(first, second []any) paintedRule {
	vertical := rubynum.Less(first[2], first[3])
	var rect [4]any
	var line, total any
	if vertical {
		total = rubynum.Sub(rubynum.Add(second[0], second[2]), first[0])
		rect, line = [4]any{first[0], first[1], total, first[3]}, first[2]
	} else {
		total = rubynum.Sub(rubynum.Add(second[1], second[3]), first[1])
		rect, line = [4]any{first[0], first[1], first[2], total}, first[3]
	}
	return paintedRule{
		rect:     rect,
		vertical: vertical,
		look: RuleLook{
			Style:     "double",
			LineSP:    line,
			HasLineSP: true,
			GapSP:     rubynum.Sub(total, rubynum.Mul(line, int64(2))),
			HasGapSP:  true,
		},
	}
}

// doublePairs maps the index of the first line of each double rule of the list to the index of its
// second line. A row whose height the print takes back lies between no two.
func doublePairs(fragment *NativeFragment, list []*NativeRule) (map[int]int, error) {
	spans := []ruleSpan{}
	for index, rule := range list {
		drawn, err := drawnRule(rule)
		if err != nil {
			return nil, err
		}
		if !drawn || rule.RuleStyle != "" || rule.InRow {
			continue
		}
		rect := rule.RectSP
		numbers := [4]float64{rubynum.Float(rect[0]), rubynum.Float(rect[1]), rubynum.Float(rect[2]), rubynum.Float(rect[3])}
		spans = append(spans, ruleSpan{index, numbers, numbers[2] < numbers[3]})
	}
	rows := [][2]float64{}
	for index, extent := range rowExtents(fragment) {
		if fragment.Rows[index].TakenSP == nil {
			rows = append(rows, extent)
		}
	}
	pairs := map[int]int{}
	for _, vertical := range []bool{false, true} {
		for _, group := range sameRectangles(spans, vertical) {
			pairGroup(group, rows, pairs)
		}
	}
	return pairs, nil
}

// rowExtents are the top and bottom of each native row of the fragment.
func rowExtents(fragment *NativeFragment) [][2]float64 {
	result := make([][2]float64, 0, len(fragment.Rows))
	for _, row := range fragment.Rows {
		top := rubynum.Float(row.OriginSP[len(row.OriginSP)-1])
		result = append(result, [2]float64{top, top + rubynum.Float(row.Height) + rubynum.Float(row.Depth)})
	}
	return result
}

// sameRectangles groups the rules of one orientation that have the same extent along the rule and
// the same thickness, each group sorted across the rule.
func sameRectangles(spans []ruleSpan, vertical bool) [][]ruleSpan {
	groups := map[[3]int64][]ruleSpan{}
	keys := [][3]int64{}
	for _, span := range spans {
		if span.vertical != vertical {
			continue
		}
		start, length, thickness := span.rect[1], span.rect[3], span.rect[2]
		if !vertical {
			start, length, thickness = span.rect[0], span.rect[2], span.rect[3]
		}
		key := [3]int64{quantum(start), quantum(length), quantum(thickness)}
		if _, seen := groups[key]; !seen {
			keys = append(keys, key)
		}
		groups[key] = append(groups[key], span)
	}
	result := make([][]ruleSpan, 0, len(keys))
	for _, key := range keys {
		group := groups[key]
		sort.SliceStable(group, func(a, b int) bool { return position(group[a], vertical) < position(group[b], vertical) })
		result = append(result, group)
	}
	return result
}

func quantum(value float64) int64 { return int64(math.Round(value / pairQuantum)) }

// position is where the rule lies across its length: its left for a vertical rule, its top for a
// horizontal one.
func position(span ruleSpan, vertical bool) float64 {
	if vertical {
		return span.rect[0]
	}
	return span.rect[1]
}

// pairGroup pairs consecutive rules of a group that are one double rule: closer than doubleGapSP
// and, for horizontal rules, with no row of the table between them.
func pairGroup(group []ruleSpan, rows [][2]float64, pairs map[int]int) {
	for at := 0; at+1 < len(group); at++ {
		first, second := group[at], group[at+1]
		vertical := first.vertical
		thickness := first.rect[3]
		if vertical {
			thickness = first.rect[2]
		}
		gap := position(second, vertical) - (position(first, vertical) + thickness)
		if gap < -pairQuantum || gap > doubleGapSP || (!vertical && rowBetween(rows, position(first, false)+thickness, position(second, false))) {
			continue
		}
		pairs[first.index] = second.index
		at++
	}
}

// rowBetween: some row of the fragment lies between the heights from and to.
func rowBetween(rows [][2]float64, from, to float64) bool {
	for _, row := range rows {
		if row[0] < to-pairQuantum && row[1] > from+pairQuantum {
			return true
		}
	}
	return false
}

package tablemodel

import "testing"

// A rule shorter than a browser layout unit is no rule of the layout (spite: a \cline of 4.6e-07 of its
// cell failed the export with "rule paint/identity (visible false)"); a real one stays.
func TestAppendRuleDropsAHairline(t *testing.T) {
	l := &Layout{ColumnWidths: []any{int64(20_000_000)}, RowHeights: []any{int64(500_000)}, segments: map[string][]RuleSegment{}}
	cell := &Cell{ID: "c", Row: 0, Column: 0, Rowspan: 1, Colspan: 1}
	l.appendRule(cell, RuleSegment{Axis: "horizontal", Side: "bottom", Start: 0.0, End: 4.61e-07, ThicknessSP: int64(26214), OffsetSP: int64(13107)})
	if got := len(l.RulesFor(cell)); got != 0 {
		t.Errorf("hairline kept: %d rules", got)
	}
	l.appendRule(cell, RuleSegment{Axis: "horizontal", Side: "bottom", Start: 0.0, End: 0.5, ThicknessSP: int64(26214), OffsetSP: int64(13107)})
	if got := len(l.RulesFor(cell)); got != 1 {
		t.Errorf("a half-cell rule: %d rules, want 1", got)
	}
}

// A row that the next one is drawn over has a height of 1 sp: a rule beside it is thousands of times as long as the row, and
// a browser paints nothing of it.
func TestAppendRuleDropsARuleBesideAFlatRow(t *testing.T) {
	l := &Layout{ColumnWidths: []any{int64(20_000_000)}, RowHeights: []any{int64(1), int64(786_432)}, segments: map[string][]RuleSegment{}}
	for row, want := range []int{0, 1} {
		cell := &Cell{ID: []string{"flat", "full"}[row], Row: int64(row), Column: 0, Rowspan: 1, Colspan: 1}
		l.appendRule(cell, RuleSegment{Axis: "vertical", Side: "left", Start: 0.0, End: float64(786_432) / float64(1+row*786_431), ThicknessSP: int64(26214), OffsetSP: int64(0)})
		if got := len(l.RulesFor(cell)); got != want {
			t.Errorf("row %d: %d rules, want %d", row, got, want)
		}
	}
}

package typsttables

import (
	"math"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

func nativeCell(id int, points float64) map[string]any {
	return map[string]any{"cell": int64(id), "width": points * 65536}
}

func plainCell(row, column, source int) *paperdoc.Cell {
	return paperdoc.CellFromMap(map[string]any{"row": int64(row), "column": int64(column), "rowspan": int64(1), "colspan": int64(1),
		"source_cell": int64(source)})
}

// A line above a row and one below the row before it are measured from one edge; the first line of a page is not.
func TestLinesBetweenTwoRowsAreMeasuredFromOneEdge(t *testing.T) {
	grid := nativeGrid(map[string]any{"rows": []any{nativeRow(0, 0, 10), nativeRow(1, 11.2, 10)}},
		map[string]any{"rows": []any{nativeRow(2, 0, 10)}})
	rules := onUpperRow([]tableRule{
		{axis: "horizontal", y: 1, side: "bottom", offset: 0.2},
		{axis: "horizontal", y: 1, side: "top", offset: -0.4},
		{axis: "horizontal", y: 2, side: "top", offset: -0.4},
	}, rowGaps(grid))
	for index, want := range []tableRule{{side: "bottom", offset: 0.2}, {side: "bottom", offset: 0.8}, {side: "top", offset: -0.4}} {
		if rules[index].side != want.side || rules[index].offset != want.offset {
			t.Errorf("rule %d at %s %v, want %s %v", index, rules[index].side, rules[index].offset, want.side, want.offset)
		}
	}
}

// The line after a narrow column of a tabular* stands before the space that stretches the column; one at the left edge stays.
func TestALineAfterANarrowColumnOfAStretchedTable(t *testing.T) {
	row := nativeRow(0, 0, 10)
	row["cells"] = []any{nativeCell(1, 39), nativeCell(2, 28)}
	layout := &tablemodel.Layout{ColumnWidths: []any{int64(90 * 65536), int64(28 * 65536)}}
	cells := []*paperdoc.Cell{plainCell(0, 0, 1), plainCell(0, 1, 2)}
	for offset, want := range map[float64]tableRule{
		38.8: {y: 1, side: "right", offset: -51.2},
		0.2:  {y: 0, side: "left", offset: 0.2},
	} {
		got := afterCells([]tableRule{{axis: "vertical", side: "left", end: 1, offset: offset}}, nativeGrid(map[string]any{"rows": []any{row}}), cells, layout)[0]
		if got.y != want.y || got.side != want.side || math.Abs(got.offset-want.offset) > 0.01 {
			t.Errorf("line at %v: boundary %d %s %v, want %+v", offset, got.y, got.side, got.offset, want)
		}
	}
}

// arydshln paints half a dash as a solid rule before and after its dashes; a rule elsewhere is none of its ends.
func TestADashedLineHasItsEnds(t *testing.T) {
	part := func(start, end float64, style string) tablemodel.RuleSegment {
		return tablemodel.RuleSegment{Axis: "horizontal", Side: "bottom", Start: start, End: end, ThicknessSP: int64(26214), OffsetSP: int64(0),
			Look: tablemodel.RuleLook{Style: style, GapSP: int64(2 * 65536), HasGapSP: style != ""}}
	}
	layout := &tablemodel.Layout{ColumnWidths: []any{int64(100 * 65536)}}
	whole := wholeDashes(plainCell(0, 0, 1), []tablemodel.RuleSegment{part(0, 0.02, ""), part(0.04, 0.96, "dashed"), part(0.98, 1, "")}, layout)
	if len(whole) != 1 || whole[0].Start != 0.0 || whole[0].End != 1.0 {
		t.Errorf("segments %+v, want one dashed line from 0 to 1", whole)
	}
	if apart := wholeDashes(plainCell(0, 0, 1), []tablemodel.RuleSegment{part(0, 0.02, ""), part(0.2, 0.96, "dashed")}, layout); len(apart) != 2 {
		t.Errorf("segments %+v, want both", apart)
	}
}

// A line of some columns below the wider one of its boundary stands as far below it as in the PDF.
func TestALineBelowAWiderOneKeepsItsDistance(t *testing.T) {
	wide := tableRule{axis: "horizontal", end: 5, thickness: 0.4, offset: -0.6, side: "top"}
	part := tableRule{axis: "horizontal", end: 2, thickness: 0.4, offset: -0.2, side: "top"}
	body := typstTableBody([]tableRule{wide, part}, 5, 2, nil, false, false, nil)
	if stack := body.hFake[0]; len(stack) != 2 || stack[0] != 0.4 || stack[1] != 0 || len(body.rowLines[1]) != 1 {
		t.Errorf("inserted rows %v, pieces %v, want a space of 0.4 and one piece in the row after it", stack, body.rowLines)
	}
	part.y = 1
	if body = typstTableBody([]tableRule{wide, part}, 5, 2, nil, false, false, nil); len(body.hFake) != 0 {
		t.Errorf("inserted rows %v for a line below none", body.hFake)
	}
}

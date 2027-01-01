package typsttables

import (
	"reflect"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// pagedGrid is a longtable on two pages: a caption, a head, two rows, the foot "continued"; the caption and the head of the
// later pages, the last row. The first row's cell spans the page break.
func pagedGrid() *paperdoc.Grid {
	cell := func(row, span int64) any {
		return map[string]any{"id": "c" + string(rune('0'+row)), "row": row, "column": int64(0), "rowspan": span, "colspan": int64(1)}
	}
	line := func(part string, top float64) any {
		return map[string]any{"rect_sp": []any{0.0, top * pointSP, 50 * pointSP, 0.4 * pointSP}, "part": part, "in_row": part == ""}
	}
	page := func(rules []any, numbers ...int64) any {
		rows := []any{}
		for at, number := range numbers {
			rows = append(rows, map[string]any{"row": number, "origin_sp": []any{0.0, float64(at*10) * pointSP}, "height": 7 * pointSP, "depth": 3 * pointSP})
		}
		return map[string]any{"rows": rows, "rules": rules}
	}
	return paperdoc.GridFromMap(map[string]any{
		"row_count": int64(7), "column_count": int64(1), "header_rows": []any{int64(1), int64(5)}, "footer_rows": []any{int64(3)},
		"cells": []any{cell(0, 1), cell(1, 1), cell(2, 5), cell(3, 1), cell(4, 1), cell(5, 1), cell(6, 1)},
		"sections": map[string]any{"caption": []any{int64(0), int64(4)}, "first_head": []any{int64(1)}, "body": []any{int64(2), int64(6)},
			"repeat_foot": []any{int64(3)}, "repeat_head": []any{int64(5)}},
		"native_fragments": []any{
			page([]any{line("first_head", 10), line("repeat_foot", 30), line("", 25), line("", 35)}, 0, 1, 2, 3),
			page([]any{line("repeat_head", 10), line("last_foot", 30), line("", 5)}, 4, 5, 6),
		},
	})
}

// The head, the caption and the foot that only LaTeX's page breaks print are no rows of the table, nor are their lines its own
// (papers/0161); the document's own grid stays as it was.
func TestRowsOfThePageBreaksAreLeftOut(t *testing.T) {
	grid := pagedGrid()
	sections, _ := grid.Extra["sections"].(map[string]any)
	flowing := rowPlaces{0: 0, 1: 1, 2: 2, 6: 3}.grid(grid, sections)
	places := [][2]int{}
	for _, cell := range flowing.Cells {
		places = append(places, [2]int{ReqInt(cell.Row, "row"), ReqInt(cell.Rowspan, "rowspan")})
	}
	if want := [][2]int{{0, 1}, {1, 1}, {2, 2}, {3, 1}}; !reflect.DeepEqual(places, want) || *flowing.RowCount != 4 {
		t.Errorf("rows and spans %v of %d, want %v", places, *flowing.RowCount, want)
	}
	want := map[string]any{"caption": []any{int64(0)}, "first_head": []any{int64(1)}, "body": []any{int64(2), int64(3)}}
	if got := flowing.Extra["sections"]; !reflect.DeepEqual(got, want) || !reflect.DeepEqual(flowing.HeaderRows, []int64{1}) {
		t.Errorf("sections %v, head %v", got, flowing.HeaderRows)
	}
	left := [][2]int{}
	for _, raw := range flowing.Extra["native_fragments"].([]any) {
		page := raw.(map[string]any)
		left = append(left, [2]int{len(rowsOf(page["rows"])), len(rowsOf(page["rules"]))})
	}
	if want := [][2]int{{3, 2}, {1, 1}}; !reflect.DeepEqual(left, want) {
		t.Errorf("rows and lines of the pages %v, want %v", left, want)
	}
	if *grid.RowCount != 7 || !reflect.DeepEqual(grid, pagedGrid()) {
		t.Error("the document's grid was changed")
	}
}

// Every row of the body must stay, and a grid whose rows all stay is no other grid.
func TestRowPlaces(t *testing.T) {
	rows := rowPlaces{0: 0, 1: 1}
	if !rows.holdAll([]any{int64(1)}) || rows.holdAll([]any{int64(1), int64(2)}) {
		t.Error("a row that goes is counted as one that stays")
	}
	if !rows.unchanged(2) || rows.unchanged(3) || (rowPlaces{0: 1, 1: 0}).unchanged(2) {
		t.Error("rows left out or moved are no change")
	}
}

// The lines over the head are repeated with it, those of a double one and the row between them too (papers6/1382).
func TestTheLinesOverTheHeadAreRepeatedWithIt(t *testing.T) {
	cells := pagedGrid().Cells[:4]
	double := tableRule{axis: "horizontal", start: 0, end: 1, y: 1, thickness: 2, line: 0.4, gap: 1.6, style: "double", side: "top"}
	single := tableRule{axis: "horizontal", start: 0, end: 1, y: 1, thickness: 0.4, side: "top"}
	for name, rule := range map[string]tableRule{"double": double, "single": single} {
		body := typstTableBody(markOverHead([]tableRule{rule}, 1), 1, 4, cells, false, true, nil)
		runs := finalHeaderRuns([]int{1}, body)
		if len(runs) != 1 || runs[0][0] != 1 || len(body.before[1]) != 1 {
			t.Errorf("%s: head %v, lines %v", name, runs, body.before)
		}
		under := typstTableBody([]tableRule{rule}, 1, 4, cells, false, true, nil)
		if len(under.before[1]) != 0 {
			t.Errorf("%s: a line over no repeated head is not the row's above: %v", name, under.before)
		}
	}
}

// Both lines under the head go with it, and the row between them, when they are the head's own; a line of the body under the
// head's is printed once (papers2/0447).
func TestADoubleLineUnderTheHead(t *testing.T) {
	under := func(part string) *paperdoc.Grid {
		line := func(part string, top float64) any {
			return map[string]any{"rect_sp": []any{0.0, top * pointSP, 50 * pointSP, 0.4 * pointSP}, "part": part, "in_row": false}
		}
		row := func(row int64, top float64) any {
			return map[string]any{"row": row, "origin_sp": []any{0.0, top * pointSP}}
		}
		return paperdoc.GridFromMap(map[string]any{"native_fragments": []any{map[string]any{
			"rows": []any{row(0, 10), row(1, 22.4)}, "rules": []any{line("first_head", 9), line("first_head", 20), line(part, 22)}}}})
	}
	if !doubleUnderHead(under("first_head"), 0) || doubleUnderHead(under(""), 0) || doubleUnderHead(under("first_head"), 7) {
		t.Error("the lines under the head are not told from the body's")
	}
	double := tableRule{axis: "horizontal", start: 0, end: 1, y: 2, thickness: 2, line: 0.4, gap: 1.6, style: "double", side: "top"}
	for ends, want := range map[bool][2]int{true: {1, 2}, false: {1, 1}} {
		body := typstTableBody([]tableRule{double}, 1, 4, pagedGrid().Cells[:4], false, true, nil)
		body.headEndsDouble = ends
		if runs := finalHeaderRuns([]int{1}, body); len(runs) != 1 || runs[0] != want {
			t.Errorf("a head that ends with a double line %v: rows %v, want %v", ends, runs, want)
		}
	}
}

// The caption over a repeated head is a header of its own, printed once: no page ends between them (papers6/0622).
func TestTheCaptionStaysWithTheHead(t *testing.T) {
	pieces := []rowPiece{{0, []string{"[caption],"}}, {1, []string{"[head],"}}, {2, []string{"[body],"}}}
	want := []string{"table.header(repeat: false,\n    [caption],\n  ),", "table.header(repeat: true, level: 2,\n    [head],\n  ),", "[body],"}
	if got := assembleRowPieces(pieces, [][2]int{{1, 1}}); !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := assembleRowPieces(pieces, nil); !reflect.DeepEqual(got, []string{"[caption],", "[head],", "[body],"}) {
		t.Errorf("without a repeated head: %q", got)
	}
}

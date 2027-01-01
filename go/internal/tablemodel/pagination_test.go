package tablemodel

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/rubynum"
)

// displayed reads "page:role:row" words into a display; a row's later prints are its copies. A role with + is of a row with two
// written cells, the names of columns.
func displayed(text string) []DisplayRow {
	rows, seen := []DisplayRow{}, map[int]int{}
	for _, word := range strings.Fields(text) {
		page, row := int64(0), 0
		var role string
		if _, err := fmt.Sscanf(strings.ReplaceAll(word, ":", " "), "%d %s %d", &page, &role, &row); err != nil {
			panic(err)
		}
		role, named := strings.CutSuffix(role, "+")
		written := &Cell{Content: []InlineSpan{{Type: "text", Text: "word"}}}
		cells := []*Cell{written}
		if named {
			cells = append(cells, written)
		}
		rows = append(rows, DisplayRow{Row: row, Page: page, Occurrence: seen[row], Role: role, Cells: cells})
		seen[row]++
	}
	return rows
}

func TestAFlowingPageShowsEachHeadAndFootOnce(t *testing.T) {
	for name, item := range map[string]struct{ display, rows string }{
		"a first head, a head and a caption of the later pages": {
			"1:caption:0 1:first_head:1 1:body:2 2:caption:3 2:repeat_head:4 2:body:5 3:caption:3 3:repeat_head:4 3:body:6", "0 1 2 5 6"},
		"one head on every page":                 {"1:repeat_head:0 1:body:1 2:repeat_head:0 2:body:2", "0 1 2"},
		"a foot of all pages but the last":       {"1:body:0 1:repeat_foot:1 2:body:2 2:last_foot:3", "0 2 3"},
		"a last foot of rules alone":             {"1:body:0 1:repeat_foot:1 2:body:2", "0 2"},
		"a foot of every page stands at the end": {"1:body:0 1:repeat_foot:1 2:body:2 2:repeat_foot:1", "0 2 1"},
		"a remark over the later pages alone":    {"1:body:0 2:repeat_head:1 2:body:2 3:repeat_head:1 3:body:3", "0 2 3"},
		"names over the later pages alone":       {"1:caption:0 1:body:1 2:repeat_head+:2 2:body:3 3:repeat_head+:2 3:body:4", "0 2 1 3 4"},
		"a caption under the table":              {"1:caption:0 1:body:1 2:body:2 2:caption:3", "0 1 2 3"},
		"two captions over the table":            {"1:caption:0 1:caption:1 1:body:2 2:caption:3 2:repeat_head:4 2:body:5", "0 1 2 5"},
		"a caption of the later pages alone":     {"1:caption:0 1:body:1 2:caption:2 2:body:3 3:caption:2 3:body:4", "0 1 3 4"},
		"a caption in the body begins a page":    {"1:caption:0 1:repeat_head+:1 1:body:2 2:repeat_head+:1 2:caption:3 2:body:4", "0 1 2 3 4"},
		"a caption in the body, no head":         {"1:caption:0 1:body:1 2:caption:2 2:body:3", "0 1 2 3"},
		"only the later head names the columns":  {"1:caption:0 1:first_head:1 1:body:2 2:repeat_head:3 2:repeat_head+:4 2:body:5 3:repeat_head:3 3:repeat_head+:4 3:body:6", "0 1 4 2 5 6"},
		"both heads name the columns":            {"1:first_head+:0 1:body:1 2:repeat_head+:2 2:body:3", "0 1 3"},
		"a row of the body printed twice":        {"1:body:0 2:body:0", "0 0"},
	} {
		rows := []string{}
		for _, entry := range (RowPrint{}).Rows(displayed(item.display)) {
			rows = append(rows, fmt.Sprint(entry.Row))
		}
		if got := strings.Join(rows, " "); got != item.rows {
			t.Errorf("%s: rows %s, want %s", name, got, item.rows)
		}
	}
}

// Each line goes with the part of the table it was set in: the foot's of page one and the head's of page two with the copies
// there, those of the body and of the shown head and foot with the rows shown (decision 239).
func TestLinesAtAPageBreakGoWithTheirPart(t *testing.T) {
	row := func(row, top int64) *NativeRow {
		return &NativeRow{Row: row, OriginSP: []any{int64(0), top}, Height: int64(8), Depth: int64(2)}
	}
	line := func(top int64, part string) *NativeRule {
		return &NativeRule{RectSP: []any{int64(0), top, int64(100), int64(1)}, RectValid: true, Part: part}
	}
	cell := func(row int64, role string) []*Cell {
		return []*Cell{{ID: fmt.Sprint(row), Row: row, Rowspan: 1, Colspan: 1, Role: role, HasRole: true}}
	}
	pages := []*NativeFragment{
		{Page: int64(1), Rows: []*NativeRow{row(0, 0), row(1, 20), row(2, 40)}, Rules: []*NativeRule{line(12, roleRepeatHead), line(31, ""), line(34, roleRepeatFoot)}},
		{Page: int64(2), Rows: []*NativeRow{row(0, 0), row(3, 20), row(2, 40)}, Rules: []*NativeRule{line(12, roleRepeatHead), line(31, ""), line(34, roleRepeatFoot)}},
	}
	table := &Table{Data: &Grid{NativeFragments: pages}, Rows: [][]*Cell{cell(0, roleRepeatHead), cell(1, roleBody), cell(2, roleRepeatFoot), cell(3, roleBody)}}
	got := []string{}
	for _, piece := range (&Layout{Model: table}).fragmentsFlowing() {
		text := fmt.Sprint(piece.Page, ":")
		for _, native := range piece.Rows {
			text += fmt.Sprint(" ", native.Row)
		}
		for _, rule := range piece.Rules {
			text += fmt.Sprint(" |", rule.RectSP[1])
		}
		got = append(got, text)
	}
	if want := "1: 0 1 |12 |31; 1: 2 |34; 2: 3 2 |31 |34"; strings.Join(got, "; ") != want {
		t.Errorf("pieces %s, want %s", strings.Join(got, "; "), want)
	}
}

// A last page without a row of the body ends the table: its line stands under the last row, as far below it as below the head's
// copy over it. A foot of lines alone on a page between leaves nothing behind.
func TestALastPageOfLinesAloneEndsTheTable(t *testing.T) {
	row := func(row, left, top int64) *NativeRow {
		return &NativeRow{Row: row, OriginSP: []any{left, top}, Height: int64(8), Depth: int64(2)}
	}
	line := func(left, top int64, part string) *NativeRule {
		return &NativeRule{RectSP: []any{left, top, int64(100), int64(1)}, RectValid: true, Part: part}
	}
	pages := []*NativeFragment{
		{Page: int64(1), Rows: []*NativeRow{row(0, 0, 0), row(1, 0, 20)}, Rules: []*NativeRule{line(0, 33, roleRepeatFoot)}},
		{Page: int64(2), Rows: []*NativeRow{row(0, 5, 0), row(2, 5, 20)}, Rules: []*NativeRule{line(5, 12, roleRepeatHead), line(5, 33, roleRepeatFoot)}},
		{Page: int64(3), Rows: []*NativeRow{row(0, 0, 100)}, Rules: []*NativeRule{line(0, 112, roleRepeatHead), line(0, 113, "last_foot")}},
	}
	cell := func(row int64, role string) []*Cell {
		return []*Cell{{ID: fmt.Sprint(row), Row: row, Rowspan: 1, Colspan: 1, Role: role, HasRole: true}}
	}
	table := &Table{Data: &Grid{NativeFragments: pages}, Rows: [][]*Cell{cell(0, roleRepeatHead), cell(1, roleBody), cell(2, roleBody)}}
	got := []string{}
	for _, piece := range (&Layout{Model: table}).fragmentsFlowing() {
		text := fmt.Sprint("row ", piece.Rows[len(piece.Rows)-1].Row)
		for _, rule := range piece.Rules {
			text += fmt.Sprint(" |", rubynum.Float(rule.RectSP[0]), " ", rubynum.Float(rule.RectSP[1]))
		}
		got = append(got, text)
	}
	if want := "row 1; row 2; row 2 |5 33"; strings.Join(got, "; ") != want {
		t.Errorf("pieces %s, want %s", strings.Join(got, "; "), want)
	}
}

// An \hline that falls on a page break is printed at the end of a page and again on the next: one line of the table.
func TestALineOnAPageBreakIsShownOnce(t *testing.T) {
	row := func(row, top int64) *NativeRow {
		return &NativeRow{Row: row, OriginSP: []any{int64(0), top}, Height: int64(8), Depth: int64(2)}
	}
	line := func(top, width int64) *NativeRule {
		return &NativeRule{RectSP: []any{int64(0), top, width, int64(1)}, RectValid: true}
	}
	cell := func(row int64, role string) []*Cell {
		return []*Cell{{ID: fmt.Sprint(row), Row: row, Rowspan: 1, Colspan: 1, Role: role, HasRole: true}}
	}
	for name, example := range map[string]struct {
		next *NativeRule
		want int
	}{"the same line": {line(-1, 100), 1}, "another line": {line(-1, 50), 2}, "a line below the row": {line(11, 100), 2}} {
		pages := []*NativeFragment{
			{Page: int64(1), Rows: []*NativeRow{row(0, 0), row(1, 20)}, Rules: []*NativeRule{line(30, 100)}},
			{Page: int64(2), Rows: []*NativeRow{row(0, -20), row(2, 0)}, Rules: []*NativeRule{example.next}},
		}
		table := &Table{Data: &Grid{NativeFragments: pages}, Rows: [][]*Cell{cell(0, roleRepeatHead), cell(1, roleBody), cell(2, roleBody)}}
		got := 0
		for _, piece := range (&Layout{Model: table}).fragmentsFlowing() {
			got += len(piece.Rules)
		}
		if got != example.want {
			t.Errorf("%s: %d lines, want %d", name, got, example.want)
		}
	}
}

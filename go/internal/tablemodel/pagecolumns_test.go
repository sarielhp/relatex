package tablemodel

import (
	"slices"
	"testing"
)

// The right column begins higher on the page than the rows before it (papers6/1382).
func TestATableGoesOnInTheNextColumnOfThePage(t *testing.T) {
	row := func(number int64, left, top any) *NativeRow {
		return &NativeRow{Row: number, OriginSP: []any{left, top}, Width: int64(40), Height: int64(8), Depth: int64(2)}
	}
	line := func(left, top int64) *NativeRule { return &NativeRule{RectSP: []any{left, top, int64(40), int64(1)}} }
	page := &NativeFragment{Page: int64(6), Rows: []*NativeRow{row(0, int64(0), int64(50)), row(1, int64(0), int64(60)), row(2, int64(60), int64(10)), row(3, int64(60), int64(20))},
		Rules: []*NativeRule{line(60, 9), line(0, 49), line(-5, 70)}}
	table := &Table{Rows: make([][]*Cell, 4)}
	parts := table.parts(page)
	if len(parts) != 2 || len(parts[0].Rows) != 2 || len(parts[0].Rules) != 2 || len(parts[1].Rows) != 2 || len(parts[1].Rules) != 1 {
		t.Fatalf("parts of the page: %+v", parts)
	}
	for name, test := range map[string]struct {
		rows []Placed
		want []int
	}{
		"one column":         {[]Placed{{0, 40, 10, ""}, {0, 40, 20, ""}}, []int{0, 0}},
		"side by side":       {[]Placed{{0, 40, 10, ""}, {60, 90, 10, ""}}, []int{0, 0}},
		"lower on the right": {[]Placed{{0, 40, 10, ""}, {60, 90, 30, ""}}, []int{0, 0}},
		"evened out": {[]Placed{{0, 40, 10, roleCaption}, {0, 40, 20, roleFirstHead}, {0, 40, 30, roleBody}, {60, 90, 10, roleBody},
			{60, 90, 20, roleCaption}, {60, 90, 30, roleRepeatHead}, {60, 90, 40, roleBody}}, []int{0, 0, 0, 1, 2, 2, 2}},
		"a caption of the body": {[]Placed{{0, 40, 10, roleRepeatHead}, {0, 40, 20, roleBody}, {0, 40, 30, roleCaption}, {0, 40, 40, roleBody}}, []int{0, 0, 0, 0}},
	} {
		if got, _ := PartsOf(test.rows); !slices.Equal(got, test.want) {
			t.Errorf("%s: %v", name, got)
		}
	}
	display := []DisplayRow{}
	for index, role := range []string{roleCaption, roleFirstHead, roleBody, roleCaption, roleRepeatHead, roleBody} {
		display = append(display, DisplayRow{Row: index, Page: int64(6), Part: index / 3, Role: role})
	}
	shown := []int{}
	for _, entry := range WithoutPagination(display) {
		shown = append(shown, entry.Row)
	}
	if !slices.Equal(shown, []int{0, 1, 2, 5}) {
		t.Errorf("shown rows: %v", shown)
	}
}

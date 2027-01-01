package tablemodel

import "testing"

func TestAGridOfPicturesWithOneTextIsALayout(t *testing.T) {
	text := func(value string) []InlineSpan { return []InlineSpan{{Type: "text", Text: value}} }
	picture := func(silent bool) []InlineSpan { return []InlineSpan{{Type: "image", Grouped: silent}} }
	grid := func(contents ...[]InlineSpan) *Grid {
		result := &Grid{RowCount: 2, ColumnCount: 3, HasRowCount: true, HasColumnCount: true}
		for index, content := range contents {
			result.Cells = append(result.Cells, &Cell{Row: int64(index / 3), Column: int64(index % 3), Content: content})
		}
		return result
	}
	for name, test := range map[string]struct {
		grid *Grid
		want bool
	}{
		"heads over silent pictures": {grid(text("Input"), text("Ours"), nil, picture(false), picture(true), picture(true)), true},
		"each picture has its text":  {grid(text("Input"), text("Ours"), nil, picture(false), picture(false), picture(false)), false},
		"mostly words":               {grid(text("a"), text("b"), text("c"), text("d"), picture(false), picture(true)), false},
	} {
		if got := describedTogether(test.grid); got != test.want {
			t.Errorf("%s: %v", name, got)
		}
		if got := PresumedLayout(test.grid); got != test.want {
			t.Errorf("%s: layout %v", name, got)
		}
	}
	if Grouped("text", "group") || Grouped("image", "author") || !Grouped("image", "group") {
		t.Error("only a picture with the origin group is grouped")
	}
}

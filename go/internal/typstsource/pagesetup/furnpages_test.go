package pagesetup

import "testing"

// A first part of front matter only is followed by the first pages of the main matter, each at its own place (books/0003).
func TestTheHeadsAreReadFromTheMainMatter(t *testing.T) {
	page := func(width float64) LayoutPage { return LayoutPage{Width: width} }
	front, main := []LayoutPage{page(1), page(2), page(3), page(4)}, []LayoutPage{page(7), page(8), page(9)}
	widths := func(pages []LayoutPage) []float64 {
		out := []float64{}
		for _, one := range pages {
			out = append(out, one.Width)
		}
		return out
	}
	for name, test := range map[string]struct {
		first, main []LayoutPage
		start       int
		recorded    bool
		want        []float64
	}{
		"front matter only":           {front, main, 7, true, []float64{1, 2, 3, 4, 0, 0, 7, 8, 9}},
		"front matter without record": {front, main, 7, false, []float64{0, 0, 0, 0, 0, 0, 7, 8, 9}},
		"the main matter from page 1": {front, main, 1, true, []float64{1, 2, 3, 4}},
		"the whole of a short paper":  {front, front[2:], 3, true, []float64{1, 2, 3, 4}},
		"one page of front matter":    {front[:1], main, 2, true, []float64{1, 7, 8, 9}},
		"two of four are main matter": {front, []LayoutPage{page(3), page(4), page(5)}, 3, true, []float64{1, 2, 3, 4, 5}},
	} {
		got := widths(furniturePages(test.first, test.main, test.start, test.recorded))
		same := len(got) == len(test.want)
		for index := range test.want {
			same = same && got[index] == test.want[index]
		}
		if !same {
			t.Errorf("%s: %v, want %v", name, got, test.want)
		}
	}
}

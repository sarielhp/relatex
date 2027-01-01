package front

import (
	"testing"

	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
)

// Which opening paragraphs stand above two columns whose gutter is at 306.
func TestSpanningCount(t *testing.T) {
	page := pagesetup.PageSetup{Width: 612, Left: 54, Right: 54, Columns: 2, Gutter: 20}
	title := placedBlock{y: 100, left: 100, right: 500, crosses: true, first: true}
	column := func(y float64) placedBlock { return placedBlock{y: y, left: 54, right: 290} }
	tests := map[string]struct {
		places []placedBlock
		want   int
	}{
		"title over a column":        {[]placedBlock{title, column(200), column(300)}, 1},
		"venue over the title":       {[]placedBlock{{y: 80, left: 480, right: 524}, title, column(200)}, 2},
		"affiliation over abstract":  {[]placedBlock{title, column(150), {y: 200, left: 60, right: 540, crosses: true, first: true}, column(300)}, 3},
		"authors in a row":           {[]placedBlock{title, column(150), column(165), {y: 150, left: 280, right: 340, crosses: true, first: true}, column(300)}, 4},
		"wide line far in the text":  {[]placedBlock{title, column(200), {y: 300, left: 54, right: 290, crosses: true}}, 1},
		"nothing crosses the gutter": {[]placedBlock{column(100), column(200)}, 0},
	}
	for name, test := range tests {
		if got := spanningCount(page, test.places); got != test.want {
			t.Errorf("%s: %d paragraphs, want %d", name, got, test.want)
		}
	}
}

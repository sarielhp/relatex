package front

import (
	"testing"

	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
)

// The lines that reach over both columns, on a page whose guessed margins put the middle at 295.4 where it is at 306.
func TestCrossesGutter(t *testing.T) {
	page := pagesetup.PageSetup{Width: 612, Left: 43.48, Right: 64.64, Columns: 2, Gutter: 9.96}
	tests := map[string]struct {
		words [][2]float64
		want  bool
	}{
		"line of the first column":  {[][2]float64{{49, 180}, {183, 285}, {287, 301}}, false},
		"last word over the middle": {[][2]float64{{49, 270}, {285, 301}}, false},
		"title":                     {[][2]float64{{180, 260}, {263, 430}}, true},
		"word in the middle":        {[][2]float64{{290, 303}}, true},
		"both columns":              {[][2]float64{{49, 280}, {312, 560}}, false},
	}
	for name, test := range tests {
		words := []pagesetup.LayoutWord{}
		for _, word := range test.words {
			words = append(words, pagesetup.LayoutWord{Boxes: [][]float64{{word[0], 100, word[1], 110}}})
		}
		if got := crossesGutter(page, words); got != test.want {
			t.Errorf("%s: %v, want %v", name, got, test.want)
		}
	}
}

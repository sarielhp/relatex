package html

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// sizedText is text of a size in pt; 0 is a formula, a negative one a raised mark.
func sizedText(points int64) *paperdoc.Span {
	if points == 0 {
		return &paperdoc.Span{Type: "math"}
	}
	word, size := "x", max(points, -points)*65536
	span := &paperdoc.Span{Type: "text", Text: &word, Style: &paperdoc.Style{SizeSP: &size}}
	if points < 0 {
		raised := "super"
		span.Script = &raised
	}
	return span
}

func TestAFormulaTakesTheSizeOfTheTextBesideIt(t *testing.T) {
	for _, test := range []struct {
		name  string
		sizes []int64
		want  int64
	}{
		{"after text", []int64{7, 0}, 7}, {"before text", []int64{0, 9}, 9}, {"after a formula", []int64{8, 0, 0}, 8},
		{"small letters of drawn small capitals", []int64{10, 7, 0, 10}, 10}, {"a raised mark", []int64{10, -5, 0}, 10}, {"alone", []int64{0}, 0},
	} {
		content, last := []*paperdoc.Span{}, 0
		for index, size := range test.sizes {
			content = append(content, sizedText(size))
			if size == 0 {
				last = index
			}
		}
		if got := sizeBeside(content, last); got != test.want*65536 {
			t.Errorf("%s: %d pt, want %d", test.name, got/65536, test.want)
		}
	}
}

func TestACellOfAFormulaTakesTheSizeOfItsTable(t *testing.T) {
	cells := func(sizes ...int64) *paperdoc.Grid {
		grid := &paperdoc.Grid{}
		for _, size := range sizes {
			grid.Cells = append(grid.Cells, &paperdoc.Cell{Content: []*paperdoc.Span{sizedText(size)}})
		}
		return grid
	}
	if got := gridTextSize(cells(10, 7, 0, 7)); got != 7*65536 {
		t.Errorf("the table's text is %d sp", got)
	}
	paper := testPaper(nil, nil)
	paper.base, paper.gridSize = 10*65536, 7*65536
	if got := paper.withFormulaSize(`<span data-kind="math">`, sizedText(0), "color:red"); !strings.Contains(got, `style="font-size:0.700000rem;color:red"`) {
		t.Errorf("a formula of the table: %s", got)
	}
	paper.sizeBeside = 10 * 65536
	if got := paper.withFormulaSize(`<span data-kind="math">`, sizedText(0), ""); strings.Contains(got, "font-size") {
		t.Errorf("a formula of the page's size: %s", got)
	}
}

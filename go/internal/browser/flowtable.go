package browser

import (
	"regexp"

	"github.com/sarielhp/relatex/internal/contrast"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

// One kind of table takes the width of the page and breaks its lines (decision 46 of plans/status/run-12h-2026-12-24): lines of text in
// one column, such as the authors' names of a paper, printed wider than the web page. This is the check's own reading of the grid.

const (
	// pagePixels is the width of the page's text, 50 rem.
	pagePixels = 800.0
	// leastListWords is how many words make the text of such a table.
	leastListWords = 6
)

var listWord = regexp.MustCompile(`\p{L}{2,}`)

// flowingList is whether the table shown is such a list.
func (r *richCheck) flowingList(shown []tablemodel.DisplayRow, presentational bool) bool {
	if !presentational || len(r.layout.ColumnWidths) != 1 || r.printedWidth() <= pagePixels {
		return false
	}
	words, seen := 0, map[string]bool{}
	for _, entry := range shown {
		for _, placed := range entry.Cells {
			count, plain := listWords(r.records.CellRecord(placed.ID))
			if !plain || len(r.layout.RulesFor(placed)) > 0 {
				return false
			}
			if !seen[placed.ID] {
				words += count
			}
			seen[placed.ID] = true
		}
	}
	return words >= leastListWords
}

// listWords counts the words of a cell, and says whether it holds text and formulas alone, on no fill.
func listWords(cell map[string]any) (words int, plain bool) {
	children, _ := cell["children"].([]any)
	if len(children) > 0 || contrast.CellFill(cell) != "" {
		return 0, false
	}
	content, _ := cell["content"].([]any)
	for _, value := range content {
		span := asMap(value)
		switch span["type"] {
		case "image", "table_grid":
			return 0, false
		case "text":
			text, _ := span["text"].(string)
			words += len(listWord.FindAllString(text, -1))
		}
	}
	return words, true
}

// shownWidth is the width in pixels that a printed width of the table has on the page.
func (r *richCheck) shownWidth(printed any) float64 {
	if r.listWidth > 0 {
		return r.listWidth
	}
	return r.scale.pixels(printed)
}

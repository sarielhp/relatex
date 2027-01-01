package html

import (
	"regexp"
	"slices"

	"github.com/sarielhp/relatex/internal/contrast"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/rubynum"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

// Classes set the names of the authors in a table of one column, as wide as the printed page. Where that is wider than the web page,
// names stood out of sight until the reader scrolled, and more of them under zoom. Such a table is text and no table: it takes
// the width of the page and its lines break (decision 46 of plans/status/run-12h-2026-12-24).

const (
	// pageWidth is the width of the page's text in rem (body's max-width).
	pageWidth = 50.0
	// leastWords is how many words make the text of such a table.
	leastWords = 6
)

var plainWord = regexp.MustCompile(`\p{L}{2,}`)

// flowingTable is whether a grid is lines of text in one column, wider than the page, without rules, fills, pictures or tables in it.
func (p *Paper) flowingTable(grid *paperdoc.Grid, layout *tablemodel.Layout, shown []tablemodel.DisplayRow, nodes map[string]any) bool {
	if p.pixelTables || len(layout.ColumnWidths) != 1 || p.tableScale().Coordinate(rubynum.Sum(layout.ColumnWidths)) <= pageWidth ||
		!tablemodel.PresentationalRecord(p.root, grid.Map(), nodes) {
		return false
	}
	for _, entry := range shown {
		if slices.ContainsFunc(entry.Cells, func(placed *tablemodel.Cell) bool { return len(layout.RulesFor(placed)) > 0 }) {
			return false
		}
	}
	words := 0
	for _, cell := range grid.Cells {
		if cell == nil || len(cell.Children) > 0 || contrast.CellFillOf(cell) != "" {
			return false
		}
		for _, span := range cell.Content {
			switch span.Type {
			case "image", "table_grid":
				return false
			case "text":
				if span.Text != nil {
					words += len(plainWord.FindAllString(*span.Text, -1))
				}
			}
		}
	}
	return words >= leastWords
}

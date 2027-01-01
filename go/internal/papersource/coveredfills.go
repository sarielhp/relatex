package papersource

import (
	"fmt"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// A \rowcolor on a row under a \multirow paints a strip of the merged cell, which has one fill: the strip is not
// shown and is declared (table.covered_fill), in the form the tables check reads (TableCellFills, lib/relatex).

const (
	runningDimensionSP = -1073741824
	rowSlackSP         = 65536
)

// declareCoveredFills declares, once per cell and colour, the strips the grids' merged cells do not show.
func (s *Source) declareCoveredFills(document *paperdoc.Document) {
	declared := map[string]bool{}
	for _, id := range document.BlockOrder {
		node := document.Nodes[id]
		if node == nil {
			continue
		}
		for _, span := range node.Content {
			if span == nil || span.Grid == nil {
				continue
			}
			for _, message := range coveredFills(span.Grid) {
				if !declared[message] {
					declared[message] = true
					s.diagnostics.Add("table.covered_fill", message, nil)
				}
			}
		}
	}
}

// mergedCell is a spanned cell's first row entry: its columns and where its own row ends, and where its span does.
type mergedCell struct {
	source                        any
	fill                          string
	left, right, firstEnd, bottom float64
}

func coveredFills(grid *paperdoc.Grid) []string {
	var found []string
	for _, fragment := range objects(grid.Extra["native_fragments"]) {
		rows := objects(fragment["rows"])
		for _, cell := range grid.Cells {
			merged, ok := mergedIn(rows, cell)
			if !ok {
				continue
			}
			for _, rule := range objects(fragment["rules"]) {
				if colour := merged.strip(rule); colour != "" {
					found = append(found, fmt.Sprintf("the fill %s of a row under the merged cell %v of table %v is not shown: "+
						"a merged cell has one fill", colour, merged.source, grid.Extra["native_table"]))
				}
			}
		}
	}
	return found
}

func mergedIn(rows []map[string]any, cell *paperdoc.Cell) (mergedCell, bool) {
	merged := mergedCell{source: cell.Extra["source_cell"]}
	merged.fill, _ = cell.Extra["fill"].(string)
	if cell.Rowspan == nil || *cell.Rowspan < 2 || cell.Row == nil {
		return merged, false
	}
	found := false
	for _, row := range rows {
		index := int64(numberOf(row["row"]))
		if index < *cell.Row || index >= *cell.Row+*cell.Rowspan {
			continue
		}
		origin, _ := row["origin_sp"].([]any)
		if len(origin) != 2 {
			continue
		}
		end := numberOf(origin[1]) + numberOf(row["height"]) + numberOf(row["depth"])
		merged.bottom = max(merged.bottom, end)
		for _, entry := range objects(row["cells"]) {
			if index == *cell.Row && fmt.Sprint(entry["cell"]) == fmt.Sprint(merged.source) {
				merged.left = numberOf(origin[0]) + numberOf(entry["left"])
				merged.right, merged.firstEnd, found = merged.left+numberOf(entry["width"]), end, true
			}
		}
	}
	return merged, found
}

// strip is the colour of a colortbl fill leader painting only a covered row of the cell, "" for any other rule.
func (m mergedCell) strip(rule map[string]any) string {
	colour, _ := rule["color"].(string)
	rect, _ := rule["rect_sp"].([]any)
	if colour == "" || colour == m.fill || len(rect) != 4 || rule["native_leader"] != true ||
		numberOf(rule["height"]) != runningDimensionSP || numberOf(rule["depth"]) != runningDimensionSP {
		return ""
	}
	x := numberOf(rect[0]) + float64(numberOf(rect[2])/2)
	top, y := numberOf(rect[1]), numberOf(rect[1])+float64(numberOf(rect[3])/2)
	if x < m.left || x > m.right || top < m.firstEnd-rowSlackSP || y > m.bottom {
		return ""
	}
	return colour
}

func objects(value any) []map[string]any {
	list, _ := value.([]any)
	found := make([]map[string]any, 0, len(list))
	for _, item := range list {
		if object, ok := item.(map[string]any); ok {
			found = append(found, object)
		}
	}
	return found
}

func numberOf(value any) float64 {
	number, _ := canonjson.AsNumber(value)
	return number
}

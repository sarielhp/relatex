package typsttables

import (
	"maps"
	"math"
	"slices"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/rubynum"
	"github.com/sarielhp/relatex/internal/tablemodel"
	"github.com/sarielhp/relatex/internal/typstsource/core"
)

// What only LaTeX's page breaks print of a longtable: the head of the pages after the first, the caption over it and the foot
// "continued on next page". Typst breaks the table elsewhere and repeats its head itself, so they are left out, as the web page
// leaves them out (decision 088, amendment 7; tablemodel.WithoutPagination). Written as rows they stood at the table's end
// or, numbered as they were printed, in the middle of its body (papers/0161, papers6/1382).

// rowLists are the lists of row numbers a grid keeps beside its cells.
var rowLists = []string{"body_rows", "footer_rows", "declared_header_rows", tablemodel.AuthorHeaderRows}

// withoutPagination is the grid without the rows, and their lines, that a flowing page leaves out; the others are numbered
// in the page's order. A grid without such rows is returned as it is.
func withoutPagination(ctx *core.Ctx, grid *paperdoc.Grid) *paperdoc.Grid {
	sections, _ := grid.Extra["sections"].(map[string]any)
	if len(rowsOf(sections["repeat_head"])) == 0 && len(rowsOf(sections["repeat_foot"])) == 0 {
		return grid
	}
	layout := tableLayout(ctx, grid)
	if layout == nil {
		return grid
	}
	display, err := layout.DisplayRows()
	if err != nil {
		return grid
	}
	rows := rowPlaces{}
	for _, entry := range tablemodel.WithoutPagination(display) {
		if _, seen := rows[int64(entry.Row)]; !seen {
			rows[int64(entry.Row)] = int64(len(rows))
		}
	}
	if !rows.holdAll(rowsOf(sections["body"])) || rows.unchanged(gridRowCount(grid, grid.Cells)) {
		return grid
	}
	return rows.grid(grid, sections)
}

// rowPlaces are the new numbers of the rows that stay, by their old ones.
type rowPlaces map[int64]int64

// holdAll reports whether every one of the rows stays.
func (rows rowPlaces) holdAll(wanted []any) bool {
	return !slices.ContainsFunc(wanted, func(row any) bool {
		_, stays := rows[int64(rubynum.Float(row))]
		return !stays
	})
}

func (rows rowPlaces) unchanged(count int) bool {
	for old, place := range rows {
		if old != place {
			return false
		}
	}
	return len(rows) == count
}

// grid is a copy of the grid with the rows that stay; nothing of the document's is changed.
func (rows rowPlaces) grid(grid *paperdoc.Grid, sections map[string]any) *paperdoc.Grid {
	flowing := *grid
	count := int64(len(rows))
	flowing.RowCount, flowing.Cells, flowing.HeaderRows = &count, rows.cells(grid.Cells), nil
	for _, row := range grid.HeaderRows {
		if place, stays := rows[row]; stays {
			flowing.HeaderRows = append(flowing.HeaderRows, place)
		}
	}
	slices.Sort(flowing.HeaderRows)
	flowing.Extra = maps.Clone(grid.Extra)
	for _, name := range rowLists {
		if grid.Extra[name] != nil {
			flowing.Extra[name] = rows.list(rowsOf(grid.Extra[name]))
		}
	}
	kept, gone := map[string]any{}, map[string]bool{}
	for role, list := range sections {
		if places := rows.list(rowsOf(list)); len(places) > 0 {
			kept[role] = places
		} else if len(rowsOf(list)) > 0 {
			gone[role] = true // a head or foot of lines alone has no rows to leave out: tablemodel shows its lines once
		}
	}
	flowing.Extra["sections"] = kept
	flowing.Extra["native_fragments"] = rows.fragments(grid.Extra["native_fragments"], gone)
	return &flowing
}

func (rows rowPlaces) cells(cells []*paperdoc.Cell) []*paperdoc.Cell {
	kept := []*paperdoc.Cell{}
	for _, cell := range cells {
		first := int64(ReqInt(cell.Row, "row"))
		place, stays := rows[first]
		if !stays {
			continue
		}
		copied := *cell
		span := int64(1)
		for row := first + 1; row < first+int64(ReqInt(cell.Rowspan, "rowspan")); row++ {
			if _, stays := rows[row]; stays {
				span++
			}
		}
		copied.Row, copied.Rowspan = &place, &span
		kept = append(kept, &copied)
	}
	return kept
}

func (rows rowPlaces) list(old []any) []any {
	places := []int64{}
	for _, row := range old {
		if place, stays := rows[int64(rubynum.Float(row))]; stays {
			places = append(places, place)
		}
	}
	slices.Sort(places)
	sorted := make([]any, len(places))
	for index, place := range places {
		sorted[index] = place
	}
	return sorted
}

// fragments are the printed pages without the rows that go, their lines and the pages left empty; parts are the roles that go whole.
func (rows rowPlaces) fragments(raw any, parts map[string]bool) []any {
	pages, _ := raw.([]any)
	kept := []any{}
	for _, item := range pages {
		fragment, _ := item.(map[string]any)
		page := maps.Clone(fragment)
		stay, gone := []any{}, []nativeBox{}
		for _, raw := range rowsOf(fragment["rows"]) {
			row, _ := raw.(map[string]any)
			if place, stays := rows[int64(rubynum.Float(row["row"]))]; stays {
				numbered := maps.Clone(row)
				numbered["row"] = place
				stay = append(stay, numbered)
			} else if origin := rowsOf(row["origin_sp"]); len(origin) > 1 {
				gone = append(gone, nativeBox{top: spNumber(origin[1]), bottom: spNumber(origin[1]) + spNumber(row["height"]) + spNumber(row["depth"])})
			}
		}
		if len(stay) == 0 {
			continue
		}
		page["rows"] = stay
		page["rules"] = slices.DeleteFunc(slices.Clone(rowsOf(fragment["rules"])), func(raw any) bool {
			fields, _ := raw.(map[string]any)
			return ofLeftOutRow(tablemodel.DecodeNativeRule(fields), gone, parts)
		})
		kept = append(kept, page)
	}
	return kept
}

// ofLeftOutRow reports whether a line belongs to a part of the table that is left out: a line between rows says its part, one
// inside a row stands in it.
func ofLeftOutRow(rule *tablemodel.NativeRule, gone []nativeBox, parts map[string]bool) bool {
	if parts[rule.Part] {
		return true
	}
	if !rule.InRow || len(rule.RectSP) < 4 {
		return false
	}
	line := ruleBox(rule)
	middle := (line.top + line.bottom) / 2
	return slices.ContainsFunc(gone, func(row nativeBox) bool { return middle >= row.top && middle <= row.bottom })
}

// markOverHead marks the lines over the repeated head, whose first row is head. Drawn under the row above it, a caption, such a
// line is not repeated with the head.
func markOverHead(rules []tableRule, head int) []tableRule {
	marked := slices.Clone(rules)
	for at := range marked {
		marked[at].overHead = marked[at].axis == "horizontal" && marked[at].y == head
	}
	return marked
}

func rowsOf(list any) []any {
	rows, _ := list.([]any)
	return rows
}

// doubleUnderHead reports whether two lines of the head itself stand under its last row. A line of the body under the head's own
// one makes a double line too, which only the first page prints (papers2/0447).
func doubleUnderHead(grid *paperdoc.Grid, last int) bool {
	for _, raw := range rowsOf(grid.Extra["native_fragments"]) {
		fragment, _ := raw.(map[string]any)
		under := math.Inf(1)
		for _, raw := range rowsOf(fragment["rows"]) {
			row, _ := raw.(map[string]any)
			if origin := rowsOf(row["origin_sp"]); row["row"] != nil && int(rubynum.Float(row["row"])) == last && len(origin) > 1 {
				under = spNumber(origin[1])
			}
		}
		heights := map[float64]bool{}
		for _, raw := range rowsOf(fragment["rules"]) {
			fields, _ := raw.(map[string]any)
			rule := tablemodel.DecodeNativeRule(fields)
			if (rule.Part == "first_head" || rule.Part == "repeat_head") && !rule.InRow && len(rule.RectSP) > 3 && ruleBox(rule).top > under {
				heights[ruleBox(rule).top] = true
			}
		}
		if !math.IsInf(under, 1) {
			return len(heights) > 1
		}
	}
	return false
}

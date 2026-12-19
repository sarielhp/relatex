package tablemodel

import (
	"fmt"
	"sort"
	"strings"

	"github.com/sarielhp/relatex/internal/rubynum"
)

// ClassicProjection builds the compatibility view for a classic or classic-shaped native grid.
func ClassicProjection(grid *Grid) (result *ClassicGrid, err error) {
	if grid.SchemaVersion != Version {
		return grid.Classic, nil
	}
	defer recoverModelError(&err)
	if !classicCandidate(grid) {
		return nil, nil
	}
	fragment := grid.NativeFragments[0]
	ordered := make([]*NativeRow, len(fragment.Rows))
	copy(ordered, fragment.Rows)
	sort.SliceStable(ordered, func(a, b int) bool { return ordered[a].Row < ordered[b].Row })
	for index, row := range ordered {
		if row.Noalign || row.Row != int64(index) {
			return nil, nil
		}
	}
	if int64(len(ordered)) != grid.RowCount {
		return nil, nil
	}
	return classicGrid(grid, fragment, ordered)
}

func classicCandidate(grid *Grid) bool {
	truthyCount := 0
	for _, fragment := range grid.NativeFragments {
		if fragment != nil && !fragment.NilPlaceholder {
			truthyCount++
		}
	}
	if truthyCount != 1 || len(grid.NativeFragments) != 1 || !grid.HasSections || len(grid.Sections) != 1 {
		return false
	}
	if _, hasBody := grid.RawSections["body"]; !hasBody {
		if _, hasTypedBody := grid.Sections["body"]; !hasTypedBody {
			return false
		}
	}
	if !ClassicPreamble.MatchString(grid.NativePreamble) {
		return false
	}
	for _, cell := range grid.Cells {
		if !classicCell(cell) {
			return false
		}
	}
	return true
}

func classicCell(cell *Cell) bool {
	if !cell.HasSourceCell {
		return false
	}
	role := "body"
	if cell.HasRole {
		role = cell.Role
	}
	if cell.Rowspan != 1 || cell.Colspan != 1 || role != "body" {
		return false
	}
	for _, item := range cell.Content {
		if item.Type != "text" || item.ExtraKeys {
			return false
		}
	}
	return true
}

func classicGrid(grid *Grid, fragment *NativeFragment, ordered []*NativeRow) (*ClassicGrid, error) {
	cells := map[string]*Cell{}
	for _, cell := range grid.Cells {
		cells[key(cell.SourceCell)] = cell
	}
	rows := make([][]*ClassicCell, 0, len(ordered))
	ruleCount := 0
	for _, row := range ordered {
		line, err := nativeRow(row, cells)
		if err != nil {
			return nil, err
		}
		for _, cell := range line {
			ruleCount += len(cell.Borders)
		}
		rows = append(rows, line)
	}
	horizontal := []HorizontalBorder{}
	for _, rule := range fragment.Rules {
		if !rule.InRow {
			border, err := horizontalBorder(rule, ordered)
			if err != nil {
				return nil, err
			}
			horizontal = append(horizontal, border)
		}
	}
	if len(fragment.Rules) != len(horizontal)+ruleCount {
		return nil, modelError("Classic table projection lost native rules")
	}
	result := &ClassicGrid{
		Preamble:          grid.NativePreamble,
		WidthSP:           ordered[0].Width,
		Rows:              rows,
		HorizontalBorders: horizontal,
	}
	if err := validateClassicGrid(result); err != nil {
		return nil, err
	}
	return result, nil
}

func nativeRow(row *NativeRow, cells map[string]*Cell) ([]*ClassicCell, error) {
	result := make([]*ClassicCell, 0, len(row.Cells))
	for _, entry := range row.Cells {
		cell, ok := cells[key(entry.Cell)]
		if !ok {
			return nil, ModelError{Message: "key not found: " + fmt.Sprint(entry.Cell), Lookup: true}
		}
		runs := make([]ClassicRun, 0, len(cell.Content))
		for _, item := range cell.Content {
			runs = append(runs, ClassicRun{Text: item.Text, Style: item.Style, HasStyle: item.HasStyle})
		}
		runs = trimRuns(runs)
		var text strings.Builder
		styled := false
		for _, run := range runs {
			text.WriteString(run.Text)
			styled = styled || run.HasStyle
		}
		native := &ClassicCell{
			Text:       text.String(),
			WidthSP:    entry.Width,
			HeightSP:   entry.Height,
			DepthSP:    entry.Depth,
			FontSizeSP: entry.FontSize,
			Borders:    entry.Borders,
			HasRuns:    styled,
		}
		if styled {
			native.Runs = runs
		}
		result = append(result, native)
	}
	return result, nil
}

// trimRuns is TextStyle.trim_runs!.
func trimRuns(runs []ClassicRun) []ClassicRun {
	items := make([]ClassicRun, len(runs))
	copy(items, runs)
	for len(items) > 0 && stripSpace(items[0].Text) == "" {
		items = items[1:]
	}
	for len(items) > 0 && stripSpace(items[len(items)-1].Text) == "" {
		items = items[:len(items)-1]
	}
	if len(items) == 0 {
		return items
	}
	items[0].Text = lstripSpace(items[0].Text)
	items[len(items)-1].Text = rstripSpace(items[len(items)-1].Text)
	return items
}

func horizontalBorder(rule *NativeRule, rows []*NativeRow) (HorizontalBorder, error) {
	if rule.Math {
		return HorizontalBorder{}, modelError("Classic table projection encountered cell math")
	}
	if !valuesEqual(rule.Depth, int64(0)) || !rubynum.Positive(rule.Height) {
		return HorizontalBorder{}, modelError("Classic table projection encountered non-horizontal rule")
	}
	rect := rule.RectSP
	x, y, width, height := rect[0], rect[1], rect[2], rect[3]
	first := rows[0]
	if !valuesEqual(width, first.Width) || rubynum.Less(int64(1), rubynum.Abs(rubynum.Sub(x, first.OriginSP[0]))) {
		return HorizontalBorder{}, modelError("Classic table projection encountered a partial rule")
	}
	center := rubynum.Add(y, rubynum.Fdiv(height, 2.0))
	after := int64(0)
	for _, row := range rows {
		top := row.OriginSP[len(row.OriginSP)-1]
		if !rubynum.Less(center, rubynum.Add(rubynum.Add(top, row.Height), row.Depth)) {
			after++
		}
	}
	return HorizontalBorder{AfterRow: after, Width: rule.Width, Height: rule.Height, Depth: rule.Depth}, nil
}

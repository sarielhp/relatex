package tablemodel

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/stylemodel"
)

var columnLetter = regexp.MustCompile(`[lcr]`)

func normalizeClassicGrid(grid *Grid) (*Grid, error) {
	if err := validateClassicGrid(grid.Classic); err != nil {
		return nil, err
	}
	alignment := columnLetter.FindAllString(grid.Classic.Preamble, -1)
	cells := make([]*Cell, 0)
	for y, row := range grid.Classic.Rows {
		for x, cell := range row {
			cells = append(cells, &Cell{
				ID:               fmt.Sprintf("r%dc%d", y, x),
				Row:              int64(y),
				Column:           int64(x),
				Rowspan:          1,
				Colspan:          1,
				RowValid:         true,
				ColumnValid:      true,
				RowspanValid:     true,
				ColspanValid:     true,
				Alignment:        alignment[x],
				HasAlignment:     true,
				VerticalAlign:    "top",
				HasVerticalAlign: true,
				WidthSP:          cell.WidthSP,
				HasWidthSP:       cell.WidthSP != nil,
				HeightSP:         cell.HeightSP,
				HasHeightSP:      cell.HeightSP != nil,
				DepthSP:          cell.DepthSP,
				HasDepthSP:       cell.DepthSP != nil,
				Content:          classicCellContent(cell),
				ContentValid:     true,
				Borders:          cell.Borders,
			})
		}
	}
	return &Grid{
		SchemaVersion:        Version,
		SourceVersion:        "legacy-grid",
		RowCount:             int64(len(grid.Classic.Rows)),
		HasRowCount:          true,
		ColumnCount:          int64(len(alignment)),
		HasColumnCount:       true,
		WidthSP:              grid.WidthSP,
		HasWidthSP:           grid.HasWidthSP,
		Cells:                cells,
		HorizontalBorders:    grid.HorizontalBorders,
		HasHorizontalBorders: grid.HasHorizontalBorders,
	}, nil
}

// ValidateGrid checks a typed classic or rich grid without document node checks.
func ValidateGrid(grid *Grid) error {
	if grid.SchemaVersion == Version {
		_, err := NewTable(grid, nil)
		return err
	}
	return validateClassicGrid(grid.Classic)
}

func validateClassicGrid(grid *ClassicGrid) (err error) {
	defer recoverModelError(&err)
	if grid == nil {
		return modelError("Unsupported published grid preamble")
	}
	preamble, widthSP, rows := grid.Preamble, grid.WidthSP, grid.Rows
	if !ClassicPreamble.MatchString(preamble) {
		return modelError("Unsupported published grid preamble")
	}
	columns := strings.Count(preamble, "l") + strings.Count(preamble, "c") + strings.Count(preamble, "r")
	if columns < 1 || columns > 16 || len(rows) < 1 || len(rows) > 64 {
		return modelError("Invalid published grid size")
	}
	first := rows[0]
	widths := make([]any, len(first))
	for index, cell := range first {
		widths[index] = cell.WidthSP
	}
	if len(widths) != columns || !valuesEqual(Sum(widths), widthSP) {
		return modelError("Published grid width mismatch")
	}
	separate := len(first[0].Borders) > 0 && isZero(first[0].Borders[0].X)
	for _, row := range rows {
		if err := validateShapeRow(row, widths, separate); err != nil {
			return err
		}
	}
	return validateHorizontal(grid.HorizontalBorders, int64(len(rows)), widthSP)
}

func validateShapeRow(row []*ClassicCell, widths []any, separate bool) error {
	rowWidths := make([]any, len(row))
	extents := [][2]any{}
	for index, cell := range row {
		rowWidths[index] = cell.WidthSP
		extent := [2]any{cell.HeightSP, cell.DepthSP}
		if !slices.ContainsFunc(extents, func(seen [2]any) bool {
			return valuesEqual(seen[0], extent[0]) && valuesEqual(seen[1], extent[1])
		}) {
			extents = append(extents, extent)
		}
	}
	if !valuesEqual(rowWidths, widths) {
		return modelError("Published grid column mismatch")
	}
	if len(extents) != 1 {
		return modelError("Published grid row extent mismatch")
	}
	for column, cell := range row {
		if err := validateShapeCell(cell, column, separate); err != nil {
			return err
		}
	}
	return nil
}

func validateShapeCell(cell *ClassicCell, column int, separate bool) error {
	if cell.HasRuns {
		if err := validateTextRuns(cell); err != nil {
			return err
		}
	}
	expectedBorders := 1
	if column == 0 {
		expectedBorders = 2
	}
	if len(cell.Borders) != expectedBorders {
		return modelError("Published cell border mismatch")
	}
	for index, border := range cell.Borders {
		x := borderXValue(cell.WidthSP, column, index, border.Width, separate)
		if !positive(border.Width) {
			return modelError("Published cell border geometry mismatch")
		}
		even, err := evenValue(border.Width)
		if err != nil {
			return err
		}
		if !even || !valuesEqual(border.X, x) ||
			!valuesEqual(border.Height, cell.HeightSP) || !valuesEqual(border.Depth, cell.DepthSP) {
			return modelError("Published cell border geometry mismatch")
		}
	}
	return nil
}

func validateTextRuns(cell *ClassicCell) error {
	var text strings.Builder
	for _, run := range cell.Runs {
		text.WriteString(run.Text)
	}
	if text.String() != cell.Text {
		return modelError("Styled cell text mismatch")
	}
	for _, run := range cell.Runs {
		if run.HasStyle {
			stylemodel.Validate(run.Style)
		}
	}
	return nil
}

func validateHorizontal(borders []HorizontalBorder, rows int64, widthSP any) error {
	boundaries := make([]any, len(borders))
	for index, border := range borders {
		boundaries[index] = border.AfterRow
	}
	valid := valuesEqual(boundaries, uniqueValues(SortValues(boundaries)))
	for _, boundary := range boundaries {
		valid = valid && number(boundary) >= 0 && number(boundary) <= float64(rows)
	}
	if !valid {
		return modelError("Published grid row boundary mismatch")
	}
	for _, border := range borders {
		if !valuesEqual(border.Width, widthSP) || !positive(border.Height) || !isZero(border.Depth) {
			return modelError("Published horizontal border mismatch")
		}
	}
	return nil
}

// ClassicPreamble is the preamble of a classic (published) grid: TableGridShape::PREAMBLE.
var ClassicPreamble = regexp.MustCompile(`\A\|[lcr](?:\|[lcr])*\|\z`)

// evenValue is Integer#even?; a Float has no even? (NoMethodError), reported as a type failure.
func evenValue(value any) (bool, error) {
	integer, ok := value.(int64)
	if !ok {
		return false, modelError("undefined method 'even?' for %s", Inspect(value))
	}
	return integer%2 == 0, nil
}

// borderXValue is where a cell's border starts: TableGrid#border_x and TableGridShape.border_x.
func borderXValue(cellWidth any, column, borderIndex int, width any, separate bool) any {
	if column == 0 && borderIndex == 0 {
		if separate {
			return int64(0)
		}
		return half(negate(width))
	}
	if separate {
		return sub(cellWidth, width)
	}
	return sub(cellWidth, half(width))
}

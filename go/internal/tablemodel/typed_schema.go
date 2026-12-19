package tablemodel

import "slices"

const maxSchemaInt = int64(1_073_741_823)

var (
	validAlignments     = []string{"l", "c", "r", "d", "left", "center", "right"}
	validVerticalAligns = []string{"top", "middle", "bottom"}
)

// validateTypedRichSchema checks the rich-table.schema.json field constraints
// directly on a typed *Grid without converting through untyped JSON maps.
func validateTypedRichSchema(grid *Grid) error {
	if grid == nil || grid.SchemaVersion != Version {
		return nil
	}
	if grid.RowCount < 1 || grid.RowCount > maxSchemaInt || grid.ColumnCount < 1 || grid.ColumnCount > maxSchemaInt {
		return modelError("Invalid table dimensions")
	}
	if grid.HasWidthSP && !isSchemaInt(grid.WidthSP, 1, maxSchemaInt) {
		return modelError("Invalid rich table width_sp")
	}
	if grid.InvalidColumnWidths {
		return modelError("Invalid rich table column_widths_sp")
	}
	if grid.HasColumnWidthsSP {
		for _, width := range grid.ColumnWidthsSP {
			if !isSchemaInt(width, 1, maxSchemaInt) {
				return modelError("Invalid rich table column_widths_sp")
			}
		}
	}
	for _, fragment := range grid.NativeFragments {
		if fragment == nil || fragment.NilPlaceholder {
			return modelError("Invalid native table fragment")
		}
	}
	if err := validateTypedIndexListSchema(grid); err != nil {
		return err
	}
	for _, cell := range grid.Cells {
		if err := validateTypedCellSchema(cell); err != nil {
			return err
		}
	}
	return nil
}

func validateTypedIndexListSchema(grid *Grid) error {
	pairs := []struct {
		name string
		raw  []any
		ints []int64
	}{
		{"header_rows", grid.RawHeaderRows, grid.HeaderRows},
		{"footer_rows", grid.RawFooterRows, grid.FooterRows},
		{"declared_header_rows", grid.RawDeclaredHeaderRows, grid.DeclaredHeaderRows},
		{AuthorHeaderRows, grid.RawAuthorHeaderRows, grid.AuthorHeaderRows},
		{AuthorHeaderColumns, grid.RawAuthorHeaderColumns, grid.AuthorHeaderColumns},
	}
	for _, item := range pairs {
		if item.raw != nil {
			for _, value := range item.raw {
				n, ok := value.(int64)
				if !ok || n < 0 {
					return modelError("Invalid rich table %s", item.name)
				}
			}
			continue
		}
		for _, n := range item.ints {
			if n < 0 {
				return modelError("Invalid rich table %s", item.name)
			}
		}
	}
	return nil
}

func validateTypedCellSchema(cell *Cell) error {
	if cell == nil {
		return modelError("Invalid table cell")
	}
	if cell.HasAlignment && !slices.Contains(validAlignments, cell.Alignment) {
		return modelError("Invalid table cell alignment: %s", cell.Alignment)
	}
	if cell.HasVerticalAlign && !slices.Contains(validVerticalAligns, cell.VerticalAlign) {
		return modelError("Invalid table cell vertical_align: %s", cell.VerticalAlign)
	}
	if cell.HasWidthSP && !isSchemaInt(cell.WidthSP, 1, maxSchemaInt) {
		return modelError("Invalid table cell width_sp: %s", cell.ID)
	}
	if cell.HasHeightSP && !isAnyInt64(cell.HeightSP) {
		return modelError("Invalid table cell height_sp: %s", cell.ID)
	}
	if cell.HasDepthSP && !isAnyInt64(cell.DepthSP) {
		return modelError("Invalid table cell depth_sp: %s", cell.ID)
	}
	if cell.HasFill && (!cell.FillValid || !isHexColor(cell.Fill)) {
		return modelError("Invalid table cell fill: %s", cell.ID)
	}
	return nil
}

func isSchemaInt(value any, minVal, maxVal int64) bool {
	n, ok := value.(int64)
	return ok && n >= minVal && n <= maxVal
}

func isAnyInt64(value any) bool {
	_, ok := value.(int64)
	return ok
}

func isHexColor(text string) bool {
	if len(text) != 7 || text[0] != '#' {
		return false
	}
	for i := 1; i < 7; i++ {
		c := text[i]
		isDigit := c >= '0' && c <= '9'
		isHex := c >= 'a' && c <= 'f'
		if !isDigit && !isHex {
			return false
		}
	}
	return true
}

package tablemodel

import (
	"math"
	"slices"

	"github.com/sarielhp/relatex/internal/stylemodel"
)

// Version is RichTable::VERSION.
const Version = "table-2"

// inlineTypes: a rendered_graphic (a TikZ picture in a cell) becomes an image once the
// figures are rendered from the PDF.
var inlineTypes = []string{"text", "math", "reference", "note_reference", "symbol", "image", "rendered_graphic"}

// SectionRoles is TableSections::ROLES (and RichTableEvidence::ROLES), in table order.
var SectionRoles = []string{"caption", "first_head", "repeat_head", "body", "repeat_foot", "last_foot"}

// NewTable validates a grid and builds its rows and occupancy.
func NewTable(grid *Grid, nodes map[string]string) (*Table, error) {
	return newTableChecked(grid, nodes, nil)
}

type gridValidator struct {
	*Table
	nodes       map[string]string
	schemaCheck func(*Grid) error
}

func newTableChecked(grid *Grid, nodes map[string]string, schemaCheck func(*Grid) error) (*Table, error) {
	if grid == nil {
		return nil, modelError("expected a table grid")
	}
	if grid.SchemaVersion != Version {
		if schemaCheck != nil {
			if err := schemaCheck(grid); err != nil {
				return nil, err
			}
		}
		normalized, err := normalizeClassicGrid(grid)
		if err != nil {
			return nil, err
		}
		grid = normalized
	}
	t := &gridValidator{Table: &Table{Data: grid}, nodes: nodes, schemaCheck: schemaCheck}
	if err := t.validate(); err != nil {
		return nil, err
	}
	t.Rows = gridRows(grid)
	return t.Table, nil
}

// gridRows lists the cells in column order for each row.
func gridRows(grid *Grid) [][]*Cell {
	count := int(grid.RowCount)
	rows := map[int64][]*Cell{}
	order := []int64{}
	for _, cell := range grid.Cells {
		if _, ok := rows[cell.Row]; !ok {
			order = append(order, cell.Row)
		}
		rows[cell.Row] = append(rows[cell.Row], cell)
	}
	for row := range int64(count) {
		if _, ok := rows[row]; !ok {
			order = append(order, row)
			rows[row] = []*Cell{}
		}
	}
	slices.Sort(order)
	result := make([][]*Cell, len(order))
	for index, row := range order {
		cells := slices.Clone(rows[row])
		slices.SortStableFunc(cells, func(a, b *Cell) int { return compareNumbers(a.Column, b.Column) })
		result[index] = cells
	}
	return result
}

func (t *gridValidator) validate() (err error) {
	defer recoverModelError(&err)
	if t.schemaCheck != nil {
		if err := t.schemaCheck(t.Data); err != nil {
			return err
		}
	}
	if t.Data.SchemaVersion != Version {
		return modelError("Unknown table schema")
	}
	rows, columns := t.Data.RowCount, t.Data.ColumnCount
	if !t.Data.HasRowCount || !t.Data.HasColumnCount || rows < 1 || rows > 4096 || columns < 1 || columns > 64 {
		return modelError("Invalid table dimensions")
	}
	if rows*columns > 65_536 {
		return modelError("Table dimensions exceed occupancy limit")
	}
	t.Occupancy = make([][]string, rows)
	for row := range t.Occupancy {
		t.Occupancy[row] = make([]string, columns)
	}
	ids := map[string]bool{}
	for _, cell := range t.Data.Cells {
		if cell.ID == "" {
			return modelError("Invalid table cell identity")
		}
		if ids[cell.ID] {
			return modelError("Duplicate table cell identity")
		}
		ids[cell.ID] = true
		if err := t.occupy(cell, rows, columns); err != nil {
			return err
		}
		if err := t.validateContent(cell); err != nil {
			return err
		}
	}
	for _, row := range t.Occupancy {
		if slices.Contains(row, "") {
			return modelError("Table occupancy contains undeclared empty cells")
		}
	}
	if err := t.validateGeometry(); err != nil {
		return err
	}
	return t.validateSections()
}

func (t *gridValidator) occupy(cell *Cell, rows, columns int64) error {
	if !cell.RowValid || !cell.ColumnValid || !cell.RowspanValid || !cell.ColspanValid ||
		cell.Row < 0 || cell.Column < 0 || cell.Rowspan < 1 || cell.Colspan < 1 ||
		cell.Row+cell.Rowspan > rows || cell.Column+cell.Colspan > columns {
		return modelError("Invalid table span: %s", cell.ID)
	}
	for y := cell.Row; y < cell.Row+cell.Rowspan; y++ {
		for x := cell.Column; x < cell.Column+cell.Colspan; x++ {
			if prior := t.Occupancy[y][x]; prior != "" {
				return modelError("Overlapping table cells %s and %s at %d,%d", prior, cell.ID, y, x)
			}
			t.Occupancy[y][x] = cell.ID
		}
	}
	return nil
}

func (t *gridValidator) validateContent(cell *Cell) error {
	if !cell.ContentValid {
		return modelError("Rich cell content must be an array")
	}
	for _, span := range cell.Content {
		if span.Type == "table_grid" {
			if err := t.validateNested(span); err != nil {
				return err
			}
			continue
		}
		if !span.TypeValid || !slices.Contains(inlineTypes, span.Type) {
			return modelError("Unsupported rich cell inline type")
		}
		if span.Type == "text" && !span.TextValid {
			return modelError("Cell text is not a string")
		}
		if span.HasStyle {
			validateSpanStyle(span)
		}
		if span.Type == "math" && t.nodes != nil {
			if err := t.validateMath(cell, span); err != nil {
				return err
			}
		}
	}
	return nil
}

func (t *gridValidator) validateMath(cell *Cell, span InlineSpan) error {
	nodeType, ok := t.nodes[span.Node]
	if !ok {
		return modelError("Dangling math node in cell %s", cell.ID)
	}
	if nodeType != "math" {
		return modelError("Cell math reference names a non-math node")
	}
	return nil
}

func (t *gridValidator) validateNested(span InlineSpan) error {
	if span.GridNonObject {
		return modelError("%T does not have #dig method", span.GridNonObjVal)
	}
	if !span.HasGrid || span.Grid == nil || span.Grid.SchemaVersion != Version {
		return modelError("Nested table must be a rich table")
	}
	_, err := newTableChecked(span.Grid, t.nodes, t.schemaCheck)
	return err
}

func (t *gridValidator) validateGeometry() error {
	if err := t.validateColumnWidths(); err != nil {
		return err
	}
	if err := t.validateIndexLists(); err != nil {
		return err
	}
	rowCount := t.Data.RowCount
	for _, fragment := range t.Data.NativeFragments {
		if err := validateFragment(fragment, rowCount); err != nil {
			return err
		}
	}
	return nil
}

func (t *gridValidator) validateColumnWidths() error {
	if t.Data.InvalidColumnWidths {
		return modelError("undefined method 'size' for %s", Inspect(t.Data.InvalidColumnWidthsVal))
	}
	if !t.Data.HasColumnWidthsSP {
		return nil
	}
	widths := t.Data.ColumnWidthsSP
	if int64(len(widths)) != t.Data.ColumnCount || !valuesEqual(Sum(widths), t.Data.WidthSP) {
		return modelError("Rich table column geometry differs from width")
	}
	for _, cell := range t.Data.Cells {
		column, colspan := cell.Column, cell.Colspan
		spanned := Sum(widths[column:min(column+colspan, int64(len(widths)))])
		if abs(number(sub(cell.WidthSP, spanned))) > 4 {
			return modelError("Rich table cell width differs from its spanned columns")
		}
	}
	return nil
}

func validateSpanStyle(span InlineSpan) {
	if span.HasTypedStyle {
		if err := stylemodel.ValidateStyle(span.TypedStyle); err != nil {
			failModel("%s", err.Error())
		}
		return
	}
	if span.TypedStyleInvalid {
		failModel("Invalid observed text font")
	}
	stylemodel.Validate(span.Style)
}

func rawOrInt64s(raw []any, ints []int64) []any {
	if raw != nil {
		return raw
	}
	if ints == nil {
		return nil
	}
	return headerIndexRecord(ints)
}

func sectionsForValidation(grid *Grid) map[string][]any {
	if grid.RawSections != nil {
		return grid.RawSections
	}
	out := make(map[string][]any, len(grid.Sections))
	for name, indices := range grid.Sections {
		out[name] = headerIndexRecord(indices)
	}
	return out
}

func (t *gridValidator) validateIndexLists() error {
	rowCount, columnCount := t.Data.RowCount, t.Data.ColumnCount
	headerRows := rawOrInt64s(t.Data.RawHeaderRows, t.Data.HeaderRows)
	footerRows := rawOrInt64s(t.Data.RawFooterRows, t.Data.FooterRows)
	lists := []struct {
		values []any
		limit  int64
	}{
		{headerRows, rowCount},
		{footerRows, rowCount},
		{rawOrInt64s(t.Data.RawDeclaredHeaderRows, t.Data.DeclaredHeaderRows), rowCount},
		{rawOrInt64s(t.Data.RawAuthorHeaderRows, t.Data.AuthorHeaderRows), rowCount},
		{rawOrInt64s(t.Data.RawAuthorHeaderColumns, t.Data.AuthorHeaderColumns), columnCount},
	}
	for _, item := range lists {
		if len(item.values) == 0 {
			continue
		}
		valid := valuesEqual(item.values, uniqueValues(SortValues(item.values)))
		for _, index := range item.values {
			valid = valid && number(index) >= 0 && number(index) <= float64(item.limit-1)
		}
		if !valid {
			return modelError("Invalid rich table header/footer rows")
		}
	}
	for _, index := range footerRows {
		if containsEql(headerRows, index) {
			return modelError("Rich table header and footer rows overlap")
		}
	}
	return nil
}

func validateFragment(fragment *NativeFragment, rowCount int64) error {
	if fragment == nil || !positiveInt(fragment.Page) {
		return modelError("Invalid native table page")
	}
	for _, row := range fragment.Rows {
		if !row.RowValid || row.Row < 0 || row.Row > rowCount-1 {
			return modelError("Native table row has no logical owner")
		}
		if _, err := geometryNumbers(row.OriginSP, row.OriginValid, 2); err != nil {
			return err
		}
	}
	for _, rule := range fragment.Rules {
		rect, err := geometryNumbers(rule.RectSP, rule.RectValid, 4)
		if err != nil {
			return err
		}
		if !(rect[2] > 0) || !(rect[3] > 0) {
			return modelError("Invalid native table rule extent")
		}
	}
	return nil
}

// geometryNumbers validates a fixed-length finite numeric vector.
func geometryNumbers(values []any, valid bool, count int) ([]float64, error) {
	if !valid || len(values) != count {
		return nil, modelError("Invalid geometry vector")
	}
	result := make([]float64, count)
	for index, value := range values {
		num, ok := asNumber(value)
		if !ok || math.IsNaN(num) || math.IsInf(num, 0) {
			return nil, modelError("Nonfinite geometry coordinate")
		}
		result[index] = num
	}
	return result, nil
}

func (t *gridValidator) validateSections() error {
	if !t.Data.HasSections {
		return nil
	}
	sections := sectionsForValidation(t.Data)
	all := []any{}
	for name, indices := range sections {
		if !slices.Contains(SectionRoles, name) {
			return modelError("Unknown rich table section")
		}
		all = append(all, indices...)
	}
	expected := make([]any, t.Data.RowCount)
	for index := range expected {
		expected[index] = int64(index)
	}
	if !valuesEqual(SortValues(all), expected) {
		return modelError("Rich table sections overlap or omit rows")
	}
	for _, indices := range sections {
		if !valuesEqual(uniqueValues(SortValues(indices)), indices) {
			return modelError("Unordered rich table section rows")
		}
	}
	body := sections["body"]
	if body == nil {
		body = []any{}
	}
	if !t.Data.HasBodyRows || !valuesEqual(rawOrInt64s(t.Data.RawBodyRows, t.Data.BodyRows), body) {
		return modelError("Rich table body index differs")
	}
	if len(t.Data.NativeFragments) == 0 {
		return nil
	}
	counts := map[string]int{}
	for _, fragment := range t.Data.NativeFragments {
		for _, row := range fragment.Rows {
			counts[key(row.Row)]++
		}
	}
	for _, row := range body {
		if counts[key(row)] != 1 {
			return modelError("Native table body rows are missing or repeated")
		}
	}
	return nil
}

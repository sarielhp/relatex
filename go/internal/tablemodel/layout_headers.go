package tablemodel

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/rubynum"
)

// Column header rows (decision 088): longtable's head or rows above the first full-width rule.
const (
	// headerCoverage is the share of the table's width a full-width rule covers.
	headerCoverage = 0.98
	// lineQuantum (0.25 pt) merges rule centres into one line of a double rule.
	lineQuantum = 16_384.0
	// strongerRule is how much thicker a rule must be to set its rows apart.
	strongerRule = 1.2
)

var headerTextTypes = []string{"text", "math", "reference", "note_reference", "symbol"}

// boundaryRule is a horizontal rule segment at a row boundary: its extent across the table,
// its line (the side and centre it was placed by) and its thickness.
type boundaryRule struct {
	from, to  float64
	side      string
	centre    float64
	thickness float64
}

// How a table's header rows are known (HeaderSource), ordered in rowReaders.
const (
	HeaderAuthor    = "author"
	HeaderTagging   = "tagging"
	HeaderLongtable = "longtable"
	HeaderBooktabs  = "booktabs"
	HeaderRule      = "rule"
	HeaderSpan      = "span"
	HeaderBold      = "bold"
)

// The author's header rows and columns (decision 131): the grid keys tablehints writes from
// relatex/hints.json or a %% relatex tables: comment. A key present is the author's word, even an
// empty list (no headers); typesetting is then not read for that direction.
const (
	AuthorHeaderRows    = "author_header_rows"
	AuthorHeaderColumns = "author_header_columns"
)

// rowReader is one way to know the header rows, tried in order until one finds rows.
type rowReader struct {
	source string
	read   func(*Layout) []int
}

var rowReaders = []rowReader{
	{HeaderTagging, (*Layout).taggedHeaderRows},
	{HeaderLongtable, (*Layout).declaredHeaderRows},
	{HeaderBooktabs, (*Layout).booktabsHeaderRows},
	{HeaderRule, (*Layout).ruledHeaderRows},
	{HeaderSpan, (*Layout).spanHeaderRows},
	{HeaderBold, (*Layout).boldHeaderRows},
	{HeaderCorner, (*Layout).cornerHeaderRows},
	{HeaderNumeric, (*Layout).numericHeaderRows},
	{HeaderInferred, (*Layout).inferredHeaderRows},
}

// inferredRows are the first rows a reader in rowReaders finds, with its source; a head a rule ends is
// extended to its label row (withLabelRow).
func (l *Layout) inferredRows() ([]int, string) {
	if describedTogether(l.Model.Data) {
		return nil, ""
	}
	for _, reader := range rowReaders {
		rows := reader.read(l)
		if len(rows) == 0 {
			continue
		}
		if reader.source == HeaderBooktabs || reader.source == HeaderRule {
			rows = l.withLabelRow(rows)
		}
		if reader.source != HeaderTagging && reader.source != HeaderLongtable {
			rows = l.withRepeats(rows)
		}
		return rows, reader.source
	}
	return nil, ""
}

// HeaderRows are the table's column header rows in order, or none.
func (l *Layout) HeaderRows() []int {
	if l.headers != nil {
		return *l.headers
	}
	rows, source := authorRowIndices(l.Model.Data)
	if rows == nil {
		rows, source = l.inferredRows()
	}
	if !l.textualRows(rows, source) {
		rows, source, l.heads = []int{}, "", nil
	}
	l.headers, l.headerSource = &rows, source
	return rows
}

func authorRowIndices(grid *Grid) ([]int, string) {
	if !grid.HasAuthorHeaderRows {
		return nil, ""
	}
	return intsFromInt64(grid.AuthorHeaderRows), HeaderAuthor
}

func authorColumnIndices(grid *Grid) ([]int, string) {
	if !grid.HasAuthorHeaderColumns {
		return nil, ""
	}
	return intsFromInt64(grid.AuthorHeaderColumns), HeaderAuthor
}

func intsFromInt64(values []int64) []int {
	result := make([]int, len(values))
	for index, value := range values {
		result[index] = int(value)
	}
	return result
}

// HeaderSource is how header rows are known, or "" when none.
func (l *Layout) HeaderSource() string {
	l.HeaderRows()
	return l.headerSource
}

// HeaderSourceOf returns how a validated table's header cells are known.
func HeaderSourceOf(table *Table) (source string) {
	defer func() {
		if recover() != nil {
			source = ""
		}
	}()
	layout, err := NewLayout(table)
	if err != nil {
		return ""
	}
	row := ""
	for _, cell := range layout.Model.Data.Cells {
		switch layout.CellScope(cell) {
		case ScopeColumn:
			return layout.HeaderSource()
		case ScopeRow:
			row = layout.HeaderColumnSource()
		}
	}
	return row
}

// HeaderScopes returns the scopes of a validated table's header cells by cell ID.
func HeaderScopes(table *Table) (scopes map[string]string) {
	defer func() {
		if recover() != nil {
			scopes = nil
		}
	}()
	layout, err := NewLayout(table)
	if err != nil {
		return nil
	}
	scopes = map[string]string{}
	for _, cell := range layout.Model.Data.Cells {
		if scope := layout.CellScope(cell); scope != "" {
			scopes[cell.ID] = scope
		}
	}
	return scopes
}

// PresumedLayout reports whether the grid has <2 rows/cols, arranges figures, or holds the pictures of a figure with one text.
func PresumedLayout(grid *Grid) bool {
	if grid == nil {
		return false
	}
	return grid.HasRowCount && grid.HasColumnCount && (grid.RowCount < 2 || grid.ColumnCount < 2 || panelGrid(grid, int(grid.RowCount)) || describedTogether(grid))
}

// PanelReason says why a typed grid that holds pictures is read as a table, not as an arrangement of
// figures (panelGrid): the first row that breaks the rule.
func PanelReason(grid *Grid) string {
	if grid == nil {
		return ""
	}
	kinds := panelRowKinds(grid, int(grid.RowCount))
	if !slices.Contains(kinds, panelPictures) && !slices.Contains(kinds, panelMixed) {
		return ""
	}
	previous := panelEmpty
	for index, kind := range kinds {
		switch {
		case kind == panelPictures:
		case kind == panelEmpty:
			continue
		case kind == panelText && previous == panelPictures:
		case kind == panelMixed:
			return fmt.Sprintf("row %d mixes pictures with text that is neither a short label, a panel letter or a formula alone beside them nor a connector between them", index+1)
		default:
			return fmt.Sprintf("row %d is text that does not sit directly under a row of pictures", index+1)
		}
		previous = kind
	}
	return ""
}

// The kinds of a grid row for panelGrid, from its cells': no content, pictures, text, or both.
const (
	panelEmpty = iota
	panelPictures
	panelText
	panelMixed
)

// panelGrid: the grid arranges figures (decision 167 point 6, the export's side of the lint's judgement).
func panelGrid(grid *Grid, rows int) bool {
	pictures, previous := false, panelEmpty
	for _, kind := range panelRowKinds(grid, rows) {
		switch {
		case kind == panelPictures:
			pictures = true
		case kind == panelEmpty:
			continue
		case kind == panelText && previous == panelPictures:
		default:
			return false
		}
		previous = kind
	}
	return pictures
}

// panelPart is one cell with content in a grid row: its column, its kind (panelCell), and whether it reads
// as a connector (an arrow or operator between panels), a short label, a panel letter, or a formula alone.
type panelPart struct {
	column                            int
	kind                              int
	connector, label, letter, formula bool
}

// labelRunes is the longest text that names a panel as a row label ("(a)", "Input", "Ours").
const labelRunes = 24

// panelRowKinds are the kinds of the grid's rows (panelRowKind).
func panelRowKinds(grid *Grid, rows int) []int {
	if rows <= 0 {
		return nil
	}
	parts := make([][]panelPart, rows)
	for _, cell := range grid.Cells {
		index, kind := int(cell.Row), panelCell(cell.Content)
		if index < 0 || index >= rows || kind == panelEmpty {
			continue
		}
		parts[index] = append(parts[index], panelPart{
			column:    int(cell.Column),
			kind:      kind,
			connector: connectorCell(cell.Content),
			label:     labelCell(cell.Content),
			letter:    panelLetter(cell.Content),
			formula:   formulaSpans(cell.Content),
		})
	}
	kinds := make([]int, rows)
	for index, row := range parts {
		kinds[index] = panelRowKind(row)
	}
	return kinds
}

// panelRowKind is a row's kind: empty without content, text when it holds no picture, mixed when a cell
// holds both or a picture sits beside text that is neither a connector, panel letter, short label nor formula alone.
func panelRowKind(row []panelPart) int {
	if len(row) == 0 {
		return panelEmpty
	}
	first, last, pictures := math.MaxInt, -1, 0
	for _, part := range row {
		if part.kind == panelPictures {
			first, last, pictures = min(first, part.column), max(last, part.column), pictures+1
		}
	}
	for _, part := range row {
		switch {
		case pictures == 0 && part.kind == panelMixed:
			return panelMixed
		case pictures == 0 || part.kind == panelPictures:
		case part.kind != panelText:
			return panelMixed
		case part.column > first && part.column < last:
			if !part.connector {
				return panelMixed
			}
		case !panelBeside(part, pictures):
			return panelMixed
		}
	}
	if pictures == 0 {
		return panelText
	}
	return panelPictures
}

// panelBeside: a cell outside the row's pictures keeps the row a row of pictures when it names a panel (a
// letter, "(A)"), or is a formula alone or a short label beside a row of at least two pictures.
func panelBeside(part panelPart, pictures int) bool {
	switch {
	case part.letter:
		return true
	case part.formula || part.label:
		return pictures >= 2
	}
	return false
}

// connectorCell: the cell's content is one formula alone, or text of at most three arrow or operator glyphs
// and no letter or digit.
func connectorCell(content []InlineSpan) bool {
	written, symbols := 0, true
	for _, span := range content {
		switch span.Type {
		case "math":
			written++
		case "text":
			text := strings.TrimSpace(span.Text)
			if text == "" {
				continue
			}
			written++
			symbols = symbols && utf8.RuneCountInString(text) <= 3 && !strings.ContainsFunc(text, notGlyph)
		default:
			return false
		}
	}
	return written == 1 && symbols
}

// formulaSpans: the cell's content is one formula alone (a panel of the arrangement, or a connector).
func formulaSpans(content []InlineSpan) bool {
	written := 0
	for _, span := range content {
		switch span.Type {
		case "math":
			written++
		case "text":
			if strings.TrimSpace(span.Text) == "" {
				continue
			}
			return false
		default:
			return false
		}
	}
	return written == 1
}

// panelLetter: the cell's text names a panel by one letter in parentheses ("(A)", "(a)").
func panelLetter(content []InlineSpan) bool {
	var builder strings.Builder
	for _, span := range content {
		switch span.Type {
		case "image", "table_grid":
		case "text":
			builder.WriteString(span.Text)
		default:
			return false
		}
	}
	trimmed := strings.TrimSpace(builder.String())
	if len(trimmed) != 3 || trimmed[0] != '(' || trimmed[2] != ')' {
		return false
	}
	ch := trimmed[1]
	return 'a' <= ch && ch <= 'z' || 'A' <= ch && ch <= 'Z'
}

// notGlyph: the rune is no symbol (math or other), so no arrow or operator.
func notGlyph(r rune) bool { return !unicode.IsOneOf([]*unicode.RangeTable{unicode.Sm, unicode.So}, r) }

// labelCell: the cell's content is text only, at most labelRunes long, with a letter or digit.
func labelCell(content []InlineSpan) bool {
	var builder strings.Builder
	for _, span := range content {
		if span.Type != "text" {
			return false
		}
		builder.WriteString(span.Text)
	}
	text := strings.TrimSpace(builder.String())
	return utf8.RuneCountInString(text) <= labelRunes && strings.ContainsFunc(text, func(r rune) bool {
		return unicode.IsLetter(r) || unicode.IsDigit(r)
	})
}

// dataTableSpan: a nested table of two or more rows and columns: a table set in a cell is a panel of an arrangement,
// also under a line that names it (papers4/1086), where a stacked label has one column.
func dataTableSpan(span InlineSpan) bool {
	return span.Type == "table_grid" && span.Grid != nil && span.Grid.RowCount > 1 && span.Grid.ColumnCount > 1
}

// panelCell is a cell's kind: blank text only is empty, images and nested tables (with blank text or a panel
// letter) are pictures, anything else text, both mixed.
func panelCell(content []InlineSpan) int {
	pictures, text := false, false
	for _, span := range content {
		switch span.Type {
		case "image", "table_grid":
			pictures = true
		case "text":
			text = text || strings.TrimSpace(span.Text) != ""
		default:
			text = true
		}
	}
	switch {
	case pictures && text && (panelLetter(content) || slices.ContainsFunc(content, dataTableSpan)):
		return panelPictures
	case pictures && text:
		return panelMixed
	case pictures:
		return panelPictures
	case text:
		return panelText
	}
	return panelEmpty
}

// HTML and PDF scope values for header cells.
const (
	ScopeColumn   = "col"
	ScopeRow      = "row"
	ScopeColgroup = "colgroup"
)

// CellScope is a cell's header scope, "" for a data cell.
func (l *Layout) CellScope(cell *Cell) string {
	if !textCell(cell) && !FormulaCell(cell) && !stackedCell(cell) && !slices.ContainsFunc(cell.Content, imageLabel) {
		return ""
	}
	if withinBounds(l.HeaderRows(), int(cell.Row), int(cell.Rowspan)) {
		return ScopeColumn
	}
	if withinBounds(l.HeaderColumns(), int(cell.Column), int(cell.Colspan)) {
		return ScopeRow
	}
	return ""
}

// HeaderCell tells whether a cell renders as <th>: a column or a row header (CellScope).
func (l *Layout) HeaderCell(cell *Cell) bool {
	return l.CellScope(cell) != ""
}

// HTMLCellScope keeps row headers local. A rowspan can cover only part of
// the shared tbody. Explicit headers identify its rows in that case.
func (l *Layout) HTMLCellScope(cell *Cell) string {
	scope := l.CellScope(cell)
	if scope == ScopeColumn && cell.Colspan > 1 {
		return ScopeColgroup
	}
	return scope
}

// withinBounds: the cell's first and last row (or column) are both among indices.
func withinBounds(indices []int, first, extent int) bool {
	last := first + extent - 1
	return slices.Contains(indices, first) && slices.Contains(indices, last)
}

// taggedHeaderRows are the rows \tagpdfsetup{table/header-rows={…}} names for the table.
func (l *Layout) taggedHeaderRows() []int {
	return intsFromInt64(l.Model.Data.DeclaredHeaderRows)
}

// declaredHeaderRows are longtable's \endfirsthead rows, or its \endhead rows without a first head.
func (l *Layout) declaredHeaderRows() []int {
	for _, role := range []string{"first_head", "repeat_head"} {
		rows := []int{}
		for row, cells := range l.Model.Rows {
			if rowRoleTyped(cells) == role {
				rows = append(rows, row)
			}
		}
		if len(rows) > 0 {
			return rows
		}
	}
	return nil
}

// ruledHeaderRows: the rows above the first full rule after one or two written rows of the table (decision
// 088), or three that double rules set off (doubleRuledHead), when that rule sets them apart from the body. The rows are counted below the table's leading caption rows
// (a longtable's \caption is a row of the grid, never its head), and a blank row (a spacer such as \\[-0.2cm]) is
// no row of the head's count: a rule under a spacer alone ends no head, and a spacer between the head's rows or
// under them does not push the rule past the head. The header rows run from the first row below the captions.
func (l *Layout) ruledHeaderRows() []int {
	count := int(l.Model.Data.RowCount)
	if count < 2 || l.Model.Data.ColumnCount < 2 || l.pairs() {
		return nil
	}
	boundaries := l.boundaryRules()
	top := l.captionRows()
	written := 0
	for head := top + 1; head < count; head++ {
		written += boolCount(l.writtenRow(head - 1))
		if written > maxDoubleRuledHead {
			return nil
		}
		if written == 0 || !l.fullRule(boundaries[head]) {
			continue
		}
		if written > maxRuledHead && !l.doubleRuledHead(boundaries, top, head) {
			return nil
		}
		if l.setApart(boundaries, head, count) {
			return leading(head)[top:]
		}
		if written > 1 || !l.titleRow(top, head) {
			return nil
		}
	}
	return nil
}

// maxRuledHead is how many written rows a ruled head holds at most (decision 088: a rule after row 1 or 2);
// three that double rules set off are maxDoubleRuledHead (layout_rowrules.go).
const maxRuledHead = 2

// captionRows is how many rows at the top of the grid are caption rows (a longtable's \caption row).
func (l *Layout) captionRows() int {
	rows := 0
	for rows < len(l.Model.Rows) && rowRoleTyped(l.Model.Rows[rows]) == "caption" {
		rows++
	}
	return rows
}

// writtenRow: a cell starting in the row is not blank.
func (l *Layout) writtenRow(row int) bool {
	return slices.ContainsFunc(l.rowCells(row), func(cell *Cell) bool { return !blankCell(cell) })
}

// setApart: fewer than half of the body's row boundaries are ruled, or the head's rule is stronger than each of theirs; a
// single body row needs a head rule thinner than the top rule or drawing another number of lines (088 amendment 3).
func (l *Layout) setApart(boundaries map[int][]boundaryRule, head, count int) bool {
	if head+1 >= count {
		top, under := boundaries[0], boundaries[head]
		return l.fullRule(top) && (ruleThickness(under) < ruleThickness(top) || ruleLines(under) != ruleLines(top))
	}
	others, ruled, weaker := 0, 0, 0
	for boundary := head + 1; boundary < count; boundary++ {
		others++
		if !l.fullRule(boundaries[boundary]) {
			continue
		}
		ruled++
		if stronger(boundaries[head], boundaries[boundary]) {
			weaker++
		}
	}
	return ruled*2 < others || weaker == ruled
}

func stronger(head, other []boundaryRule) bool {
	return ruleLines(head) > ruleLines(other) || ruleThickness(head) > ruleThickness(other)*strongerRule
}

// fullRule: the boundary's rule segments cover the table's width.
func (l *Layout) fullRule(rules []boundaryRule) bool {
	return covers(rules, 0, rubynum.Float(rubynum.Sum(l.ColumnWidths)))
}

// covers: the rule segments cover the stretch from low to high (headerCoverage of it).
func covers(rules []boundaryRule, low, high float64) bool {
	spans := make([][2]float64, len(rules))
	for index, rule := range rules {
		spans[index] = [2]float64{max(rule.from, low), min(rule.to, high)}
	}
	sort.Slice(spans, func(a, b int) bool {
		return spans[a][0] < spans[b][0] || spans[a][0] == spans[b][0] && spans[a][1] < spans[b][1]
	})
	covered, reach := 0.0, math.Inf(-1)
	for _, span := range spans {
		from := math.Max(span[0], reach)
		if span[1] > from {
			covered += span[1] - from
		}
		reach = math.Max(reach, span[1])
	}
	return high > low && covered >= headerCoverage*(high-low)
}

// ruleLines is how many lines the boundary's rules draw: centres within sameLine quanta of each other are one
// line, whichever cell owns them. A rule at a page break is painted twice, under the last row of one page and
// over the first row of the next (longtable's \hline), a quantum or two to either side of the boundary; that is
// one rule, not a double one (whose lines lie \doublerulesep apart, about nine quanta).
func ruleLines(rules []boundaryRule) int {
	centres := make([]float64, len(rules))
	for index, rule := range rules {
		centres[index] = rule.centre
	}
	sort.Float64s(centres)
	lines := 0
	for index, centre := range centres {
		if index == 0 || centre-centres[index-1] > sameLine {
			lines++
		}
	}
	return lines
}

// sameLine is how far apart, in line quanta, two rule centres at a boundary may lie and still draw one line.
const sameLine = 2

func ruleThickness(rules []boundaryRule) float64 {
	thickness := 0.0
	for _, rule := range rules {
		thickness = math.Max(thickness, rule.thickness)
	}
	return thickness
}

// boundaryRules are the horizontal rule segments at each row boundary.
func (l *Layout) boundaryRules() map[int][]boundaryRule {
	return l.axisRules(horizontalAxis)
}

// ruleAxis describes a rule's axis and cell boundary orientation.
type ruleAxis struct {
	name     string
	vertical bool
	near     string
}

var (
	horizontalAxis = ruleAxis{name: "horizontal", near: "top"}
	verticalAxis   = ruleAxis{name: "vertical", vertical: true, near: "left"}
)

// axisRules are the rule segments of one axis at each boundary between rows (or columns), with
// their extent along the table.
func (l *Layout) axisRules(axis ruleAxis) map[int][]boundaryRule {
	result := map[int][]boundaryRule{}
	for _, cell := range l.Model.Data.Cells {
		rect := l.CellRect(cell)
		start, end := rect.Left, rect.Right
		if axis.vertical {
			start, end = rect.Top, rect.Bottom
		}
		low, high := rubynum.Float(start), rubynum.Float(end)
		for _, rule := range l.RulesFor(cell) {
			if rule.Axis != axis.name {
				continue
			}
			boundary := axisBoundary(cell, axis, rule.Side)
			result[boundary] = append(result[boundary], boundaryLines(rule, low, high)...)
		}
	}
	return result
}

func axisBoundary(cell *Cell, axis ruleAxis, side string) int {
	start, extent := int(cell.Row), int(cell.Rowspan)
	if axis.vertical {
		start, extent = int(cell.Column), int(cell.Colspan)
	}
	if side != axis.near {
		return start + extent
	}
	return start
}

// boundaryLines are the lines a rule segment draws across [low, high]: one, or the two of a double
// rule (style "double", one segment of the total width), each as thick as a line of it.
func boundaryLines(rule RuleSegment, low, high float64) []boundaryRule {
	line := boundaryRule{
		from:      low + float64(rubynum.Float(rule.Start)*(high-low)),
		to:        low + float64(rubynum.Float(rule.End)*(high-low)),
		side:      rule.Side,
		centre:    math.Round(rubynum.Float(rule.OffsetSP) / lineQuantum),
		thickness: rubynum.Float(rule.ThicknessSP),
	}
	if rule.Look.Style != "double" {
		return []boundaryRule{line}
	}
	thickness := rubynum.Float(rule.Look.LineSP)
	pitch := thickness + rubynum.Float(rule.Look.GapSP)
	offset := rubynum.Float(rule.OffsetSP)
	first, second := line, line
	first.thickness, second.thickness = thickness, thickness
	first.centre = math.Round((offset - float64(pitch/2)) / lineQuantum)
	second.centre, second.side = math.Round((offset+float64(pitch/2))/lineQuantum), "double"
	return []boundaryRule{first, second}
}

// A source or accepted alternative can name a declared header. A caption
// fallback, inferred label or pending model draft cannot.
func namedImage(alt, provenance string) bool {
	switch provenance {
	case "source", "source_macro", "author", "reviewed", "sampled":
		return strings.TrimSpace(alt) != ""
	}
	return false
}

func imageLabel(span InlineSpan) bool {
	return span.Type == "image" && span.ImageLabel
}

func (l *Layout) textualRows(rows []int, source string) bool {
	return len(rows) > 0 && l.textual(source, func(cell *Cell) bool { return slices.Contains(rows, int(cell.Row)) })
}

// Only declared headers can include a named image. Keep a picture from
// turning a layout grid into a data table on the strength of a rule or font.
func (l *Layout) textual(source string, member func(*Cell) bool) bool {
	declared := source == HeaderAuthor || source == HeaderTagging || source == HeaderLongtable
	written := false
	for _, cell := range l.Model.Data.Cells {
		if !member(cell) {
			continue
		}
		for _, span := range cell.Content {
			if !slices.Contains(headerTextTypes, span.Type) && !stackedSpan(span) && !(declared && imageLabel(span)) {
				return false
			}
		}
		written = written || !blankCell(cell)
	}
	return written
}

// cellSpans: whether the cell holds a text span with more than white space (written), and whether
// it holds any span that is not text (other).
func cellSpans(cell *Cell) (written, other bool) {
	for _, span := range cell.Content {
		if span.Type != "text" {
			other = true
			continue
		}
		if strings.TrimFunc(span.Text, unicode.IsSpace) != "" {
			written = true
		}
	}
	return written, other
}

// FormulaCell tells whether the cell holds a formula and nothing else but white space.
func FormulaCell(cell *Cell) bool {
	formula := false
	for _, span := range cell.Content {
		switch span.Type {
		case "math":
			formula = true
		case "text":
			if strings.TrimFunc(span.Text, unicode.IsSpace) != "" {
				return false
			}
		default:
			return false
		}
	}
	return formula
}

// stackedSpan: a nested table_grid whose cells hold text or formulas only, some of it written: a label set on
// several lines (\makecell, \shortstack, a one-column tabular), which reads as the text it stacks. A grid
// holding an image or another grid is no label.
func stackedSpan(span InlineSpan) bool {
	if span.Type != "table_grid" || span.Grid == nil {
		return false
	}
	written := false
	for _, cell := range span.Grid.Cells {
		for _, inner := range cell.Content {
			if !slices.Contains(headerTextTypes, inner.Type) {
				return false
			}
		}
		written = written || !blankCell(cell)
	}
	return written
}

// stackedCell: the cell holds stacked labels (stackedSpan) and nothing else but white space.
func stackedCell(cell *Cell) bool {
	stacked := false
	for _, span := range cell.Content {
		switch {
		case stackedSpan(span):
			stacked = true
		case span.Type == "text" && strings.TrimFunc(span.Text, unicode.IsSpace) == "":
		default:
			return false
		}
	}
	return stacked
}

// textCell: the cell holds a text span with more than white space.
func textCell(cell *Cell) bool {
	written, _ := cellSpans(cell)
	return written
}

// blankCell: the cell holds no text but white space.
func blankCell(cell *Cell) bool {
	written, other := cellSpans(cell)
	return !written && !other
}

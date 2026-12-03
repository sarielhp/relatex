// Package tablefixture builds small rich table grids for tests: cells of text, regular or bold,
// with spans, and native rules placed where TeX would draw them (\toprule, \midrule, \hline, a
// vertical rule of the preamble). The grids pass the rich table contract and read through
// tablemodel as a converted table does, so header rules can be tested on tables made for them.
package tablefixture

import (
	"cmp"
	"fmt"
)

// Cell is one cell as a row lists it: its text (none for an empty cell), whether it is bold, and
// its column and row spans (0 means 1).
type Cell struct {
	Text string
	Math bool // the cell holds a formula (a math span), not Text
	// Stacked: the cell holds a nested one-column table of these lines (a \makecell), not Text.
	Stacked []string
	Bold    bool
	Colspan int
	Rowspan int
	// Role is the cell's section role ("caption" for a longtable caption row); empty means body.
	Role string
}

// Rule is a native rule. A horizontal rule lies at row boundary At (0 above the first row) across
// the table; a vertical one at column boundary At (0 left of the first column) down the rows
// From … To-1 (To 0 means to the last row). Below shifts a horizontal rule down by that many sp (the second line of
// \hline\hline lies \doublerulesep under the first).
type Rule struct {
	Vertical  bool
	At        int
	Thickness int64
	From, To  int
	Below     int64
}

// FixtureGrid is the typed rich table grid produced by BuildGrid.
type FixtureGrid struct {
	SchemaVersion   string
	RowCount        int64
	ColumnCount     int64
	ColumnWidthsSP  []int64
	WidthSP         int64
	Cells           []FixtureCell
	NativeFragments []FixtureFragment
}

// FixtureCell is one typed cell of a FixtureGrid.
type FixtureCell struct {
	ID            string
	Row           int64
	Column        int64
	Rowspan       int64
	Colspan       int64
	Content       []FixtureSpan
	Role          string
	Alignment     string
	VerticalAlign string
	PaddingSP     int64
	Wrap          bool
	SourceCell    int64
	WidthSP       int64
	HeightSP      int64
	DepthSP       int64
}

// FixtureSpan is one inline span inside a FixtureCell.
type FixtureSpan struct {
	Type  string
	Text  string
	Node  string
	Style *FixtureStyle
	Grid  *FixtureGrid // the nested grid of a table_grid span
}

// FixtureStyle is the Computer Modern font style attached to a text span.
type FixtureStyle struct {
	Source   string
	FontID   int64
	FontName string
	SizeSP   int64
	Encoding string
	Family   string
	Series   string
	Shape    string
	Generic  string
}

// FixtureFragment is one printed page fragment of a FixtureGrid.
type FixtureFragment struct {
	Page  int64
	Rows  []FixtureRow
	Rules []FixtureRule
}

// FixtureRow is one printed row of a FixtureFragment.
type FixtureRow struct {
	Row      int64
	OriginSP [2]float64
	Height   int64
	Depth    int64
	Cells    []FixtureCellEntry
}

// FixtureCellEntry is one printed cell entry inside a FixtureRow.
type FixtureCellEntry struct {
	Cell int64
	Left int64
}

// FixtureRule is one painted rule rectangle inside a FixtureFragment.
type FixtureRule struct {
	RectX  float64
	RectY  float64
	Width  int64
	Height int64
	Math   bool
	InRow  bool
}

// Rule thicknesses in sp: booktabs' heavy (\toprule, \bottomrule, 0.08em) and light (\midrule,
// 0.05em) rules and \arrayrulewidth (0.4pt).
const (
	Heavy int64 = 52_429
	Light int64 = 32_768
	Array int64 = 26_214
)

// Geometry of every fixture: column width, row height and depth, the table's origin on the page.
const (
	columnWidth int64 = 2_000_000
	rowHeight   int64 = 500_000
	rowDepth    int64 = 200_000
	originX     int64 = 1_000_000
	originY     int64 = 10_000_000
)

// BuildGrid builds a typed rich grid of rows of cells (a cell under a row span above is left out
// of its row, as in LaTeX) with the rules given. It panics on a malformed layout.
func BuildGrid(rows [][]Cell, rules []Rule) *FixtureGrid {
	columns := width(rows)
	occupied := make([][]bool, len(rows))
	for index := range occupied {
		occupied[index] = make([]bool, columns)
	}
	cells := []FixtureCell{}
	natives := make([]FixtureRow, 0, len(rows))
	for row, list := range rows {
		column := 0
		entries := []FixtureCellEntry{}
		for _, spec := range list {
			for column < columns && occupied[row][column] {
				column++
			}
			cell := gridCell(spec, row, column, len(cells)+1)
			occupy(occupied, cell)
			cells = append(cells, cell)
			entries = append(entries, FixtureCellEntry{Cell: cell.SourceCell, Left: int64(column) * columnWidth})
			column += int(cell.Colspan)
		}
		natives = append(natives, FixtureRow{
			Row:      int64(row),
			OriginSP: [2]float64{float64(originX), float64(top(row))},
			Height:   rowHeight,
			Depth:    rowDepth,
			Cells:    entries,
		})
	}
	widths := make([]int64, columns)
	for index := range widths {
		widths[index] = columnWidth
	}
	return &FixtureGrid{
		SchemaVersion:  "table-2",
		RowCount:       int64(len(rows)),
		ColumnCount:    int64(columns),
		ColumnWidthsSP: widths,
		WidthSP:        int64(columns) * columnWidth,
		Cells:          cells,
		NativeFragments: []FixtureFragment{{
			Page:  1,
			Rows:  natives,
			Rules: nativeRules(rules, len(rows), columns),
		}},
	}
}

func width(rows [][]Cell) int {
	covered := map[int]int{}
	columns := 0
	for row, list := range rows {
		count := covered[row]
		for _, spec := range list {
			span := max(spec.Colspan, 1)
			count += span
			for below := row + 1; below < row+max(spec.Rowspan, 1); below++ {
				covered[below] += span
			}
		}
		columns = max(columns, count)
	}
	return columns
}

func occupy(occupied [][]bool, cell FixtureCell) {
	row, column := int(cell.Row), int(cell.Column)
	for y := row; y < row+int(cell.Rowspan); y++ {
		for x := column; x < column+int(cell.Colspan); x++ {
			if y >= len(occupied) || x >= len(occupied[y]) || occupied[y][x] {
				panic(fmt.Sprintf("tablefixture: cell at %d,%d overlaps or leaves the table", y, x))
			}
			occupied[y][x] = true
		}
	}
}

func gridCell(spec Cell, row, column, source int) FixtureCell {
	colspan, rowspan := int64(max(spec.Colspan, 1)), int64(max(spec.Rowspan, 1))
	content := []FixtureSpan{}
	switch {
	case len(spec.Stacked) > 0:
		lines := make([][]Cell, len(spec.Stacked))
		for index, line := range spec.Stacked {
			lines[index] = []Cell{{Text: line}}
		}
		content = append(content, FixtureSpan{Type: "table_grid", Node: fmt.Sprintf("n-stack-%d-%d", row, column), Grid: BuildGrid(lines, nil)})
	case spec.Math:
		content = append(content, FixtureSpan{Type: "math", Node: fmt.Sprintf("n-fixture-%d-%d", row, column)})
	case spec.Text != "":
		st := style(spec.Bold)
		content = append(content, FixtureSpan{Type: "text", Text: spec.Text, Style: &st})
	}
	return FixtureCell{
		ID:            fmt.Sprintf("c%d-%d", row, column),
		Row:           int64(row),
		Column:        int64(column),
		Rowspan:       rowspan,
		Colspan:       colspan,
		Content:       content,
		Role:          cmp.Or(spec.Role, "body"),
		Alignment:     "l",
		VerticalAlign: "top",
		PaddingSP:     0,
		Wrap:          false,
		SourceCell:    int64(source),
		WidthSP:       colspan * columnWidth,
		HeightSP:      rowHeight,
		DepthSP:       rowDepth,
	}
}

// style is Computer Modern's roman, medium or bold extended.
func style(bold bool) FixtureStyle {
	font, series := "cmr10", "m"
	if bold {
		font, series = "cmbx10", "bx"
	}
	return FixtureStyle{
		Source:   "nfss-font-id",
		FontID:   1,
		FontName: font,
		SizeSP:   655_360,
		Encoding: "OT1",
		Family:   "cmr",
		Series:   series,
		Shape:    "n",
		Generic:  "serif",
	}
}

func top(row int) int64 { return originY + int64(row)*(rowHeight+rowDepth) }

func nativeRules(rules []Rule, rows, columns int) []FixtureRule {
	result := make([]FixtureRule, 0, len(rules))
	for _, rule := range rules {
		if rule.Vertical {
			last := rule.To
			if last == 0 {
				last = rows
			}
			x := originX + int64(rule.At)*columnWidth - rule.Thickness/2
			result = append(result, FixtureRule{
				RectX:  float64(x),
				RectY:  float64(top(rule.From)),
				Width:  rule.Thickness,
				Height: top(last) - top(rule.From),
			})
			continue
		}
		y := top(rule.At) - rule.Thickness/2 + rule.Below
		result = append(result, FixtureRule{
			RectX:  float64(originX),
			RectY:  float64(y),
			Width:  int64(columns) * columnWidth,
			Height: rule.Thickness,
		})
	}
	return result
}

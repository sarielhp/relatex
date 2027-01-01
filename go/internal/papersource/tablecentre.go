package papersource

import (
	"math"
	"slices"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
	"github.com/sarielhp/relatex/internal/rubynum"
)

// The words of a table with p columns do not show its edges: the last column can end in much empty room, so the words stand off the
// middle of a table that is in it (papers6/1039). TeX's own record tells: the line the table stands in is centred (the skips on its
// last glyph), and the table's width, set in the middle of the column, holds all of its words.

// tableEdge is how far words may stand out of the box of their table, in bp.
const tableEdge = 1.5

// centredByWidth is whether a paragraph of nothing but one table is centred by TeX, its words in the box its width takes in the
// middle of a column, or of the page's columns together.
func centredByWidth(node *paperdoc.Node, words reading.Extent, columns []reading.Extent, skips []int) bool {
	if !boxAlone(node) || len(skips) == 0 || skips[len(skips)-1] != reading.SkipCentre {
		return false
	}
	width := gridWidth(node)
	if width <= 0 {
		return false
	}
	places := columns
	if len(columns) > 1 {
		places = append(slices.Clone(columns), reading.Hull(columns))
	}
	return slices.ContainsFunc(places, func(column reading.Extent) bool {
		middle := float64((column.Left + column.Right) / 2)
		return width <= column.Right-column.Left+2*tableEdge &&
			words.Left >= middle-float64(width/2)-tableEdge && words.Right <= middle+float64(width/2)+tableEdge
	})
}

// centredInRow is whether a paragraph is nothing but one table whose rows TeX made as wide as the text, the cells in their middle: a
// longtable, which no paragraph's skips centre.
func centredInRow(node *paperdoc.Node) bool {
	if !boxAlone(node) {
		return false
	}
	var cells reading.Extent
	width := 0.0
	for _, span := range node.Content {
		if span.Type != "table_grid" || span.Grid == nil {
			continue
		}
		for _, fragment := range objects(span.Grid.Extra["native_fragments"]) {
			for _, row := range objects(fragment["rows"]) {
				width = max(width, numberOf(row["width"]))
				for _, cell := range objects(row["cells"]) {
					left := numberOf(cell["left"])
					place := reading.Extent{Left: left, Right: left + numberOf(cell["width"])}
					if cells == (reading.Extent{}) {
						cells = place
					}
					cells = reading.Hull([]reading.Extent{cells, place})
				}
			}
		}
	}
	left, right := bigPoints(int64(cells.Left)), bigPoints(int64(width-cells.Right))
	return left > reading.TableRoom && math.Abs(left-right) <= tableEdge
}

// gridWidth is the width TeX gave the paragraph's table, in bp; 0 when it is not recorded.
func gridWidth(node *paperdoc.Node) float64 {
	for _, span := range node.Content {
		if span.Type == "table_grid" && span.Grid != nil && span.Grid.Extra["width_sp"] != nil {
			return bigPoints(int64(rubynum.Float(span.Grid.Extra["width_sp"])))
		}
	}
	return 0
}

// tableInks is the ink of the signs of the tables that stand alone in their paragraphs, in bp of the page. The words of a paragraph in a cell are a
// block of their own in the glyph map: the cells' printed runs name the table they belong to.
type tableInks struct {
	owners map[int64]*paperdoc.Node
	ink    map[*paperdoc.Node]reading.Extent
}

func newTableInks(document *paperdoc.Document) *tableInks {
	inks := &tableInks{map[int64]*paperdoc.Node{}, map[*paperdoc.Node]reading.Extent{}}
	for _, node := range document.Nodes {
		if !boxAlone(node) {
			continue
		}
		for _, row := range tableRows(node) {
			for _, cell := range objects(row["cells"]) {
				for _, run := range objects(cell["runs"]) {
					inks.owners[int64(numberOf(run["owner"]))] = node
				}
			}
		}
	}
	return inks
}

func (t *tableInks) add(owner int64, sign reading.Extent) {
	if t == nil || t.owners[owner] == nil {
		return
	}
	node := t.owners[owner]
	if ink, known := t.ink[node]; known {
		sign = reading.Hull([]reading.Extent{ink, sign})
	}
	t.ink[node] = sign
}

// centre centres the tables whose boxes stand in the middle of a column and which nothing else placed.
func (t *tableInks) centre(columns []reading.Extent) {
	for node, ink := range t.ink {
		if node.Align == nil && centredByBox(node, ink, columns) {
			node.Align = new(reading.Centred)
		}
	}
}

// tableRows are the printed rows of a paragraph's tables.
func tableRows(node *paperdoc.Node) []map[string]any {
	var rows []map[string]any
	for _, span := range node.Content {
		if span.Type != "table_grid" || span.Grid == nil {
			continue
		}
		for _, fragment := range objects(span.Grid.Extra["native_fragments"]) {
			rows = append(rows, objects(fragment["rows"])...)
		}
	}
	return rows
}

// centredByBox is whether the box of a paragraph's one table stands in the middle of a column with room at both sides. Its place is told by the
// words: TeX's record has them and the box in one frame.
func centredByBox(node *paperdoc.Node, words reading.Extent, columns []reading.Extent) bool {
	if !boxAlone(node) {
		return false
	}
	box, ink, known := printedBox(node)
	if !known || math.Abs((words.Right-words.Left)-(ink.Right-ink.Left)) > tableEdge {
		return false
	}
	moved := words.Left - ink.Left
	box = reading.Extent{Left: box.Left + moved, Right: box.Right + moved}
	return slices.ContainsFunc(columns, func(column reading.Extent) bool {
		return math.Abs(middle(box)-middle(column)) <= tableEdge && box.Left-column.Left > reading.TableRoom
	})
}

// printedBox is the box of the rows of a paragraph's table and the ink of its signs, in bp, as TeX first printed them.
func printedBox(node *paperdoc.Node) (box, ink reading.Extent, known bool) {
	var boxes, inks []reading.Extent
	for _, span := range node.Content {
		if span.Type != "table_grid" || span.Grid == nil {
			continue
		}
		fragments := objects(span.Grid.Extra["native_fragments"])
		if len(fragments) != 1 {
			return box, ink, false
		}
		for _, row := range objects(fragments[0]["rows"]) {
			if origin, _ := row["origin_sp"].([]any); len(origin) == 2 {
				left := numberOf(origin[0])
				boxes = append(boxes, bigPointExtent(left, left+numberOf(row["width"])))
			}
		}
		for _, glyph := range objects(fragments[0]["glyphs"]) {
			if at, _ := glyph["baseline_sp"].([]any); len(at) == 2 {
				left := numberOf(at[0])
				inks = append(inks, bigPointExtent(left, left+numberOf(glyph["width_sp"])))
			}
		}
	}
	if len(boxes) == 0 || len(inks) == 0 {
		return box, ink, false
	}
	return reading.Hull(boxes), reading.Hull(inks), true
}

func bigPointExtent(left, right float64) reading.Extent {
	return reading.Extent{Left: bigPoints(int64(left)), Right: bigPoints(int64(right))}
}

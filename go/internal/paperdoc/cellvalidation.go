package paperdoc

import (
	"slices"
	"strings"
)

// cellsOf returns the cells of the rich grids a block's content holds, nested tables' too.
func cellsOf(content []*Span) []*Cell {
	result := []*Cell{}
	for _, span := range deepSpans(content) {
		if span.Type != "table_grid" || !span.Grid.Rich() {
			continue
		}
		result = append(result, span.Grid.Cells...)
	}
	return result
}

// cellChildren returns the ids of the blocks the cells of a document block hold (their top blocks; each owns its own).
func (v *validation) cellChildren(node *Node) []string {
	result := []string{}
	for _, cell := range cellsOf(node.Content) {
		if cell.ID != nil && v.nodes[*cell.ID] != nil {
			if v.nodes[*cell.ID].Type != "table_cell" || len(v.nodes[*cell.ID].Children) != 0 {
				fail("Invalid table cell destination")
			}
			result = append(result, *cell.ID)
		}
		result = append(result, cell.Children...)
	}
	return result
}

// validateCellBlocks checks the blocks a block's cells hold (decision 198): the top ones are paragraphs, nested tables and
// lists, a list's children are its items, and every range lies in the cell's content, in order, disjoint, inside its
// owner's range; a nested table covers exactly one table_grid span.
func (v *validation) validateCellBlocks(node *Node) {
	for _, cell := range cellsOf(node.Content) {
		if cell.Children == nil {
			continue
		}
		v.validateBlockRanges(cell.Children, 0, len(cell.Content), cell.Content, false)
	}
}

func (v *validation) validateBlockRanges(children []string, low, high int, spans []*Span, items bool) {
	if len(children) == 0 {
		fail("A cell's blocks are empty")
	}
	position := low
	for _, id := range children {
		node := v.node(id)
		kind := node.Type
		start, end := cellRange(node)
		if start < position || end <= start || end > high {
			fail("A cell block lies outside its owner or overlaps the one before")
		}
		position = end
		own := node.Children
		switch {
		case items && kind != "cell_item", !items && kind == "cell_item":
			fail("A cell holds a block of the wrong kind")
		case kind == "cell_paragraph":
			requireNone(own)
		case kind == "cell_table":
			requireNone(own)
			if end-start != 1 || spans[start].Type != "table_grid" {
				fail("A cell table covers one table")
			}
		case kind == "cell_list":
			if node.List == nil || (*node.List != "ordered_list" && *node.List != "unordered_list" && *node.List != "description_list") {
				fail("A cell list has no kind")
			}
			v.validateBlockRanges(own, start, end, spans, true)
		case kind == "cell_item":
			if len(own) > 0 {
				v.validateBlockRanges(own, start, end, spans, false)
			}
		}
	}
}

// requireCaptionInCell: only a paragraph of a cell names the caption it is (papers3/0776).
func requireCaptionInCell(kind string, node *Node) {
	if (node.Caption != nil || hasExtraKey(node.Extra, "caption")) && kind != "cell_paragraph" {
		fail("Only a paragraph of a cell is a caption")
	}
}

// supportedNode: a structure, a block, a block of a cell, a formula or a formula's row.
func supportedNode(kind string) bool {
	return slices.Contains(structures, kind) || slices.Contains(blockTypes, kind) || slices.Contains(cellNodeTypes, kind) ||
		kind == "math" || kind == "math_row" || kind == "table_cell"
}

func requireNone(children []string) {
	if len(children) > 0 {
		fail("A cell paragraph or table owns children")
	}
}

// cellRange is the span range [start, end) a cell block node names.
func cellRange(node *Node) (start, end int) {
	if len(node.Range) != 2 || hasExtraKey(node.Extra, "range") {
		fail("A cell block has no range")
	}
	return int(node.Range[0]), int(node.Range[1])
}

func hasExtraKey(extra map[string]any, key string) bool {
	if extra == nil {
		return false
	}
	_, ok := extra[key]
	return ok
}

func (v *validation) validMathTextBox(span *Span) bool {
	if len(span.Extra) == 0 || len(span.Extra) == 1 && span.Extra["page"] == "true" {
		return true
	}
	text, ok := span.Extra["mtext"].(string)
	node := v.nodes[*span.Target]
	return ok && len(span.Extra) == 1 && node != nil && node.Type == "table_cell" && *span.Text != "" && strings.Count(text, *span.Text) == 1
}

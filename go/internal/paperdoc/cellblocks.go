package paperdoc

import (
	"strconv"

	"github.com/sarielhp/relatex/internal/tablemodel"
)

// Cell block nodes (decision 198): a table cell that TeX set blocks in names them as document nodes, each the span range
// [start, end) of the cell's content it covers. The nodes are owned by the cell, not by a block of the document: they
// are no part of the block order, and their text is the cell's own spans (nothing is copied).
var cellBlockTypes = map[string]string{tablemodel.BlockParagraph: "cell_paragraph", tablemodel.BlockTable: "cell_table",
	tablemodel.BlockList: "cell_list", tablemodel.BlockItem: "cell_item"}

// cellNodeTypes are the node types a cell's blocks have.
var cellNodeTypes = []string{"cell_paragraph", "cell_table", "cell_list", "cell_item"}

// cellBlockNodes stores the nodes of a cell's blocks and returns the ids of the top ones, in order. owner names the
// cell (its grid span's id and the cell's id).
func (b *builder) cellBlockNodes(owner []any, blocks []*cellBlockIn, path string) []string {
	ids := make([]string, 0, len(blocks))
	for index, block := range blocks {
		here := path + "." + strconv.Itoa(index)
		children := []string{}
		if block.children != nil {
			children = b.cellBlockNodes(owner, block.children, here)
		}
		id := b.uid("cell_block", append(append([]any{}, owner...), here))
		node := b.store(id, cellBlockTypes[block.kind], children, "cell")
		node.Range, node.List, node.Caption = blockRange(node, block.span), clonePtr(block.list), clonePtr(block.caption)
		ids = append(ids, id)
	}
	return ids
}

// blockRange is a cell block's range: integers typed, any other value (or none: null) kept as it is.
func blockRange(node *Node, value any) []int64 {
	list, ok := value.([]any)
	numbers := make([]int64, 0, len(list))
	for _, item := range list {
		number, isInt := item.(int64)
		if !isInt {
			ok = false
			break
		}
		numbers = append(numbers, number)
	}
	if !ok {
		node.keep("range", value)
		return nil
	}
	return numbers
}

func (b *builder) buildGrid(span *spanIn) *Span {
	grid := span.grid.shape.clone()
	if grid.Rich() {
		grid.Cells = make([]*Cell, 0, len(span.grid.cells))
		for _, cell := range span.grid.cells {
			content := []*Span{}
			for _, item := range cell.content {
				if !b.continues(item) {
					content = append(content, b.buildSpan(item))
				}
			}
			owner := []any{span.id, cell.id}
			built := cell.shape.clone()
			built.ID, built.Content = new(b.uid("table_cell", owner)), content
			if cell.hasBlocks {
				built.Children = b.cellBlockNodes(owner, cell.blocks, "")
			}
			grid.Cells = append(grid.Cells, built)
		}
	}
	return &Span{Type: "table_grid", ID: new(b.uid("table_grid", span.id)), Grid: grid}
}

// A cell's canonical ID already belongs to its grid. Publish a leaf node for
// a referenced cell so document labels and all reference spans resolve alike.
func (b *builder) indexCellTargets() {
	for _, target := range b.reading.targets {
		if target.cell == "" || target.grid == "" || target.block == nil {
			continue
		}
		if b.cellTargets == nil {
			b.cellTargets = map[string]*targetIn{}
		}
		b.cellTargets[target.label] = target
		id := b.uid("table_cell", []any{target.grid, target.cell})
		if b.nodes[id] == nil {
			b.store(id, "table_cell", []string{}, target.grid+"/"+target.cell)
		}
	}
}

func (b *builder) cellOrBlock(name, block string) string {
	if target := b.cellTargets[name]; target != nil && *target.block == block {
		return b.uid("table_cell", []any{target.grid, target.cell})
	}
	return b.uid("block", block)
}

func (b *builder) targetID(target *targetIn) string {
	if target.kind != nil && *target.kind == "document_page_total" {
		return b.uid("document_page_total", target.label)
	}
	if target.row != nil {
		return b.uid("row", *target.row)
	}
	return b.cellOrBlock(target.label, textOf(target.block))
}

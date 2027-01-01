package reading

import (
	"strings"

	"github.com/sarielhp/relatex/internal/area/tables"
	"github.com/sarielhp/relatex/internal/printtree"
)

// cellPlace names a collector cell, before table projection folds its reading
// blocks into the single block containing the grid.
type cellPlace struct{ table, cell int64 }

func (e *Evidence) targetCellPlaces() map[any]cellPlace {
	places := map[any]cellPlace{}
	if len(e.targets) == 0 || len(e.input.RichTablePresences) == 0 {
		return places
	}
	tree := printtree.Build(e.tree, nil, 0)
	blocks := map[any]*Block{}
	for _, block := range e.blocks {
		blocks[block.ID] = block
	}
	captionInCell := e.captionsInCells()
	for _, target := range e.targets {
		label := target.record
		if label == nil || target.HasRow {
			continue
		}
		if captionInCell[label.TargetEntity] {
			// A caption a float sets inside a table cell (a figure* holding a tabularx of
			// captioned minipages, papers3/0776): the label names the caption's cell block,
			// whose host block is the target — not the cell itself. Leaving the place unset
			// keeps the resolved block target, as it stands for every other cell block.
			continue
		}
		context, _ := label.TargetEntity.(int64)
		box := e.input.ContextBoxes[context]
		place := cellAround(tree, box)
		if place.cell == 0 && customCounterLabel(label) {
			place = e.countedCell(label)
		}
		if place.cell == 0 && (formulaLabel(label) || customCounterLabel(label)) {
			place = e.wholeCellBlock(blocks[target.Block])
		}
		if place.cell != 0 {
			places[target.Label] = place
		}
	}
	return places
}

// captionsInCells are the caption entities a float owns whose caption the collector recorded
// starting inside a table cell: a CaptionStart span origin in a cell of a caption_context with
// a float. Labels naming such a caption keep their block target (see targetCellPlaces).
func (e *Evidence) captionsInCells() map[any]bool {
	captions := map[any]bool{}
	if e.input == nil {
		return captions
	}
	for _, row := range e.input.Diagnostics {
		if row.Code == "caption_context" && positive(row.Float) {
			captions[row.Entity] = true
		}
	}
	inCell := map[any]bool{}
	for _, block := range e.blocks {
		for _, span := range block.Content {
			if orig := e.origins[span]; orig != nil && orig.HasCaptionStart && orig.HasCell && captions[orig.CaptionStart] {
				inCell[orig.CaptionStart] = true
			}
		}
	}
	return inCell
}

func cellAround(tree *printtree.Tree, box int64) cellPlace {
	for _, entity := range tree.Chain(box) {
		switch entity.Type {
		case "cell":
			return cellPlace{entity.InfoInt("table"), entity.InfoInt("cell")}
		case "row", "table", "note":
			return cellPlace{}
		}
	}
	return cellPlace{}
}

// A custom counter printed in a cell can have the same number as its
// table's caption. Require the printed marker in a unique block carrying
// the matching cell before using it in preference to a caption line.
func (e *Evidence) countedCellBlocks(label *LabelRecord) []*Block {
	if !customCounterLabel(label) || len(e.input.RichTablePresences) == 0 {
		return nil
	}
	place := e.countedCell(label)
	if place.cell == 0 {
		return nil
	}
	return one(e.blocksWhere(func(block *Block) bool {
		// Until projection, adjacent cells can share this block. Don't
		// borrow digits or a closing parenthesis from another cell.
		var run []*Span
		for _, span := range block.Content {
			origin := e.origins[span]
			if origin != nil && origin.HasTable && origin.HasCell && origin.Table == place.table && origin.Cell == place.cell {
				run = append(run, span)
			} else if len(run) != 0 {
				break
			}
		}
		return opensWithMarker(leadingTextOf(run), "("+label.Number+")")
	}))
}

// A counter stepped directly in a cell can share its paragraph context with
// the whole alignment. TeX closes that cell with an align_set candidate whose
// printed marker and item-level cell ownership identify the destination.
func (e *Evidence) countedCell(label *LabelRecord) cellPlace {
	for _, row := range e.input.FlowCandidates {
		if !less(label.Seq, row.Seq) || row.Entity != label.Entity {
			continue
		}
		if row.Group != "align_set" || !opensWithMarker(leadingItemText(row), "("+label.Number+")") {
			return cellPlace{}
		}
		return flowCell(row.Items)
	}
	return cellPlace{}
}

func flowCell(items []*FlowItem) cellPlace {
	var result cellPlace
	for _, item := range items {
		table, ok := item.Table.(int64)
		cell, present := item.TableCell.(int64)
		next := cellPlace{table, cell}
		if !ok || !present || cell <= 0 || table <= 0 || (result.cell != 0 && next != result) {
			return cellPlace{}
		}
		result = next
	}
	return result
}

// A target with no context box can still name a block printed wholly in one cell.
func (e *Evidence) wholeCellBlock(block *Block) cellPlace {
	var place cellPlace
	if block == nil {
		return place
	}
	for _, span := range block.Content {
		o := e.origins[span]
		if o == nil || !o.HasTable || !o.HasCell {
			return cellPlace{}
		}
		next := cellPlace{asInt(o.Table), asInt(o.Cell)}
		if place.cell != 0 && next != place {
			return cellPlace{}
		}
		place = next
	}
	return place
}

// Only published cells of the resolved target's grid can become destinations.
// A table that degraded to text keeps its original block target.
func (e *Evidence) bindProjectedCells(blocks []*tables.Block, places map[any]cellPlace) {
	if len(places) == 0 {
		return
	}
	byBlock := map[string]map[cellPlace]cellFragment{}
	for _, block := range blocks {
		cells := map[cellPlace]cellFragment{}
		indexCellFragments(cells, block.Content)
		byBlock[block.ID] = cells
	}
	for _, target := range e.targets {
		block, _ := target.Block.(string)
		dest := byBlock[block][places[target.Label]]
		target.GridID, target.CellID = dest.grid, dest.cell
	}
	e.bindCellMathText()
}

type cellFragment struct{ grid, cell string }

func indexCellFragments(ids map[cellPlace]cellFragment, spans []*tables.Span) {
	for _, span := range spans {
		grid := span.Grid
		if grid == nil {
			continue
		}
		table, _ := grid.NativeTable.(int64)
		for _, cell := range grid.Cells {
			id, _ := cell.SourceCell.(int64)
			if table > 0 && id > 0 && cell.HasSourceCell {
				place := cellPlace{table, id}
				dest := cellFragment{span.ID, cell.ID}
				if old, ok := ids[place]; ok && old != dest {
					dest = cellFragment{}
				}
				ids[place] = dest
			}
			indexCellFragments(ids, cell.Content)
		}
	}
}

// Bind a reference inside math to its actual TeX text box. The numbered
// substring must be unique in that box and the marked glyphs must spell it.
func (e *Evidence) bindCellMathText() {
	uses := e.cellMathUses()
	if len(uses) == 0 {
		return
	}
	for ref, box := range e.cellMathBoxes(uses) {
		for _, span := range uses[ref] {
			span.MathTextBox = box
		}
	}
}

// cellMathUses: the math-reference spans naming a cell target, by reference.
func (e *Evidence) cellMathUses() map[any][]*Span {
	cells := map[any]bool{}
	for _, target := range e.targets {
		if target.CellID != "" {
			cells[target.Label] = true
		}
	}
	uses := map[any][]*Span{}
	for _, entry := range e.mathReferences {
		if entry.math != nil && (entry.math.Link != nil || entry.math.HasExternalLink) {
			continue
		}
		for _, span := range entry.Content {
			if cells[span.Target] && !span.Page {
				uses[span.Reference] = append(uses[span.Reference], span)
			}
		}
	}
	return uses
}

// cellMathBoxes: the box text whose marked glyphs uniquely spell each used reference's number.
func (e *Evidence) cellMathBoxes(uses map[any][]*Span) map[any]string {
	boxes := map[any]string{}
	for _, owner := range e.input.FlowCandidates {
		if owner.Group != "hbox" {
			continue
		}
		ref, marked, text := markedTextBox(owner.Items)
		if len(uses[ref]) == 0 || marked != uses[ref][0].Text || marked == "" || strings.Count(text, marked) != 1 {
			continue
		}
		if prior, ok := boxes[ref]; ok && prior != text {
			text = ""
		}
		boxes[ref] = text
	}
	return boxes
}

func markedTextBox(items []*FlowItem) (ref any, marked, text string) {
	var all, linked strings.Builder
	var end int
	for _, item := range items {
		if item.Type != "text" {
			return nil, "", ""
		}
		all.WriteString(item.Space)
		start := all.Len()
		all.WriteString(item.Text)
		if item.Reference == nil {
			continue
		}
		if ref != nil && (ref != item.Reference || start != end) {
			return nil, "", ""
		}
		ref = item.Reference
		end = all.Len()
		linked.WriteString(item.Text)
	}
	return ref, linked.String(), strings.TrimSpace(all.String())
}

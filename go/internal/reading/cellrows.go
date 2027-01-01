package reading

import (
	"slices"

	"github.com/sarielhp/relatex/internal/mathml"
	"github.com/sarielhp/relatex/internal/printtree"
)

// cellRow is the row of a cell alignment (an IEEEeqnarray) being read: its display block and
// the occurrence of its first cell, whose joined MathML holds the row (paperdoc joins the
// continuing cells' payloads into it, as a multline's lines join into theirs).
type cellRow struct {
	block *Block
	lead  any
}

// cellRowBlock is the display block of a cell formula: an IEEEeqnarray sets each row as its
// cells' inline $\displaystyle...$ formulas under one display the print tree places (areas:
// place.Cells), in or out of a float alike. Its cells read into one display row: the first
// cell of a row (the flow's row fact opens it, rowlines.go) opens the block, the cells after
// it continue it while their payloads join into one eqnarray row (mathml.JoinEqnarrayCells);
// a cell whose payload does not join opens a row of its own. Any other inline formula reads
// as before (nil).
func (e *Evidence) cellRowBlock(item *FlowItem, owner *FlowCandidate, page, occurrence any) *Block {
	if e.formulaTree == nil {
		return nil
	}
	place, ok := e.formulaTree.Place(asInt(item.Formula))
	if !ok || !place.Cells || place.Display == 0 || e.intertext(owner, place.Display) {
		return nil
	}
	if e.cellRows == nil {
		e.cellRows = map[int64]*cellRow{}
	}
	if current := e.cellRows[place.Display]; current != nil && !e.opensCellRow(owner, item) {
		if e.joinsCellRow(current, item) {
			e.multline.add(current.lead, occurrence)
			e.multline.retired++
			current.block.Pages = union(current.block.Pages, page)
			return current.block
		}
	}
	block := e.newBlock("display_math", e.setIn(item.Formula, owner), page)
	e.cellRows[place.Display] = &cellRow{block: block, lead: occurrence}
	return block
}

// intertext: the owner is a paragraph TeX set directly in the display's math list (an \intertext),
// beside the cells: its formulas are the paragraph's inline ones, no cells.
func (e *Evidence) intertext(owner *FlowCandidate, display int64) bool {
	if owner.Group != "paragraph" || !owner.HasBox {
		return false
	}
	return slices.ContainsFunc(e.tree, func(entity printtree.Entity) bool {
		return entity.ID == owner.BoxEntity && entity.Type == "math" && entity.Parent == display
	})
}

// opensCellRow: the item opens a row of its box (a flow_row fact at its slot), as an
// IEEEeqnarray row's first cell does.
func (e *Evidence) opensCellRow(owner *FlowCandidate, item *FlowItem) bool {
	for index, candidate := range owner.Items {
		if candidate == item {
			_, ok := e.rowIndents[ruleKey{owner.Owner, int64(index) + 1}]
			return ok
		}
	}
	return false
}

// isCellRowDisplay: the block holds a cell formula (its print-tree place is a cell of a
// display set as several inline formulas, areas place.Cells), as an IEEEeqnarray row does.
func (e *Evidence) isCellRowDisplay(block *Block) bool {
	if e.formulaTree == nil {
		return false
	}
	for _, span := range block.Content {
		if span.Type != "math" {
			continue
		}
		if place, ok := e.formulaTree.Place(asInt(span.Formula)); ok && place.Cells {
			return true
		}
	}
	return false
}

// cellRowPrintingDisplays are the cell-row displays printing "(number)".
func (e *Evidence) cellRowPrintingDisplays(displays []*Block, number string) []*Block {
	printing := []*Block{}
	for _, display := range displays {
		if e.isCellRowDisplay(display) && e.printsTag(display, number) {
			printing = append(printing, display)
		}
	}
	return printing
}

// cellRowPrintsTag: a cell-row display of the entity prints "(number)".
func (e *Evidence) cellRowPrintsTag(entity any, number string) bool {
	return len(e.blocksWhere(func(block *Block) bool {
		return equalValues(block.Entity, entity) && e.isCellRowDisplay(block) && e.printsTag(block, number)
	})) > 0
}

// joinsCellRow: the cell's payload joins the row's cells into one eqnarray row.
func (e *Evidence) joinsCellRow(row *cellRow, item *FlowItem) bool {
	parts := []string{}
	for _, span := range mathSpans(row.block) {
		payload, err := e.formulaMathMLFor(span.Formula)
		if err != nil {
			return false
		}
		parts = append(parts, payload)
	}
	payload, err := e.formulaMathMLFor(item.Formula)
	if err != nil {
		return false
	}
	_, ok := mathml.JoinEqnarrayCells(append(parts, payload))
	return ok
}

package typsttables

import (
	"math"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/tablemodel"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/text"
)

// LaTeX's space beside the text of a cell is more than \tabcolsep: an author indents a row with \quad or \hspace, and sets two columns
// apart with @{\hspace{1em}}. Neither prints anything, and both were left out: rows indented under another one stood in line with it, and
// a number stood on the line behind it (books/0014). The printed places say how much it is (tablemodel.PrintedRoom).

// sideInset is the space left and right of the text of a cell, in points.
type sideInset struct{ left, right float64 }

// spaceSlackPT is a difference of two printed places that is no space.
const spaceSlackPT = 0.5

// sideCell is a cell of one line with its printed room.
type sideCell struct {
	cell        *paperdoc.Cell
	first, last int
	room        sideInset
}

// keepSides records the printed spaces of the cells, which the insets of the table follow.
func (geometry *tableGeometry) keepSides(ctx *core.Ctx, grid *paperdoc.Grid, cells []*paperdoc.Cell) {
	if geometry == nil || grid.Extra["native_fragments"] == nil {
		return
	}
	geometry.sides = geometry.printedSides(sideCells(ctx, grid))
	geometry.setInsetAndStrut(cells, geometry.nested)
}

// printedSides are the spaces of the cells for which the padding of the preamble alone is not the printed one.
func (geometry *tableGeometry) printedSides(cells []sideCell) map[string]sideInset {
	gaps := geometry.columnGaps(cells)
	sides := map[string]sideInset{}
	for _, own := range cells {
		padding := geometry.padding(own.cell)
		side := sideInset{padding.left + gaps[own.first].left, padding.right + gaps[own.last].right}
		switch text.PtrText(own.cell.Alignment) {
		case "l", "left":
			side.left += indentPT(own.room.left - side.left)
		case "r", "right":
			side.right += indentPT(own.room.right - side.right)
		case "c", "center":
			shift := (own.room.left - side.left) - (own.room.right - side.right)
			side.left += indentPT(shift)
			side.right += indentPT(-shift)
		}
		if side != padding {
			sides[text.PtrText(own.cell.ID)] = side
		}
	}
	return sides
}

// indentPT is a space that is more than the inaccuracy of a printed place, else none.
func indentPT(space float64) float64 {
	if space <= spaceSlackPT {
		return 0
	}
	return space
}

// sideCells are the cells of one line whose text is all they print. A formula that begins with a space has it in its own markup; the space one ends
// with is not written there.
func sideCells(ctx *core.Ctx, grid *paperdoc.Grid) []sideCell {
	raw := grid.Map()
	list, _ := raw["cells"].([]any)
	records := &tablemodel.TableRecords{Grid: raw}
	cells := []sideCell{}
	for index, cell := range grid.Cells {
		if cell.ID == nil || cell.Alignment == nil || cellBreaksLines(cell) || opensWithSpace(ctx, cell) {
			continue
		}
		record, _ := list[index].(map[string]any)
		left, right, ok := records.PrintedRoom(record)
		if !ok {
			continue
		}
		column := ReqInt(cell.Column, "column")
		cells = append(cells, sideCell{cell, column, column + ReqInt(cell.Colspan, "colspan") - 1, sideInset{spPoints(left), spPoints(right)}})
	}
	return cells
}

// opensWithSpace is whether the first thing in a cell is a formula that begins with a space.
func opensWithSpace(ctx *core.Ctx, cell *paperdoc.Cell) bool {
	if len(cell.Content) == 0 || cell.Content[0].Type != "math" || cell.Content[0].Node == nil {
		return false
	}
	node := ctx.Doc.Nodes[*cell.Content[0].Node]
	return node != nil && node.MathML != nil && tablemodel.SpaceBefore(*node.MathML)
}

// columnGaps are the spaces that an @{...} of the preamble sets on a side of a column instead of \tabcolsep: the least room there.
func (geometry *tableGeometry) columnGaps(cells []sideCell) map[int]sideInset {
	least := map[int]sideInset{}
	for _, own := range cells {
		if own.first != own.last {
			continue
		}
		known, again := least[own.first]
		if !again {
			known = own.room
		}
		least[own.first] = sideInset{math.Min(known.left, own.room.left), math.Min(known.right, own.room.right)}
	}
	gaps := map[int]sideInset{}
	for column, room := range least {
		gap := sideInset{}
		if column < len(geometry.suppressLeft) && geometry.suppressLeft[column] {
			gap.left = indentPT(room.left)
		}
		if column < len(geometry.suppressRight) && geometry.suppressRight[column] {
			gap.right = indentPT(room.right)
		}
		gaps[column] = gap
	}
	return gaps
}

package pdftag

import (
	"slices"

	"github.com/sarielhp/relatex/internal/tablemodel"
)

// layoutGrid: the page writes the grid role="presentation" (one row or one column, no head: a title page's authors, pictures side by side), so the
// PDF announces no table either (decision 111 (2)).
func (b *builder) layoutGrid(grid *tableGrid) bool {
	return len(grid.raw) > 0 && tablemodel.PresentationalJSON(b.root, grid.raw, func(id string) string { return b.doc.Nodes[id].Type })
}

// layoutGroup is a layout grid's cells in their order, paragraphs of one Div; a cell that holds a table is a Div, for a P holds none.
func layoutGroup(table *selem) *selem {
	group := &selem{role: "Div", artifacts: table.artifacts}
	for _, row := range table.kids {
		for _, cell := range row.kids {
			cell.role, cell.span, cell.scope = "P", [2]int{}, ""
			if slices.ContainsFunc(cell.kids, func(kid *selem) bool { return kid.role == "Table" || kid.role == "Div" }) {
				cell.role = "Div"
			}
			group.kids = append(group.kids, cell)
		}
	}
	return group
}

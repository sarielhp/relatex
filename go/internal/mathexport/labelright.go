package mathexport

import (
	"slices"
	"strings"
)

// labelsRight moves the equation numbers of a page's alignments to the right margin, where the
// PDF prints them. The collector writes a row's number as its first cell (reading order and the
// acceptance read it there); only the page's copy is reordered: the number moves to the end of
// its row with right alignment and the table spans the line, without inserting any empty spacer
// cell that would pollute screen-reader table navigation. The lines of a multline then reach from
// margin to margin as in print, the first at the left and the last at the right by their cells.
func labelsRight(node *Node) {
	if node.Name == "mtable" && (rightLabelled(node) || numberedMultline(node)) {
		moveLabels(node)
	}
	for _, child := range node.Elements() {
		labelsRight(child)
	}
}

func isMultline(table *Node) bool { return strings.TrimSuffix(table.Get("class"), "*") == "multline" }

// numberedMultline is whether a table is a multline of a cell for the number and one for the line in each row. The empty number
// cells of its other lines are no labels any more.
func numberedMultline(table *Node) bool {
	rows := table.Elements()
	return isMultline(table) && len(rows) > 0 && !slices.ContainsFunc(rows, func(row *Node) bool {
		cells := row.Elements()
		return row.Name != "mtr" || len(cells) != 2 ||
			cells[0].Get("intent") != ":equation-label" && strings.TrimSpace(strings.Join(textsOf(cells[0]), "")) != ""
	})
}

func rightLabelled(table *Node) bool {
	if isMultline(table) {
		return false
	}
	rows := table.Elements()
	for _, row := range rows {
		cells := row.Elements()
		if row.Name != "mtr" || len(cells) < 2 || cells[0].Get("intent") != ":equation-label" {
			return false
		}
	}
	return len(rows) > 0
}

func moveLabels(table *Node) {
	appendStyle(table, "width:100%")
	for _, row := range table.Elements() {
		cells := row.Elements()
		label := cells[0]
		appendStyle(label, "text-align:right;text-align:-webkit-right;white-space:nowrap")
		moved := make([]*Node, 0, len(cells))
		moved = append(moved, cells[1:]...)
		moved = append(moved, label)
		row.setElements(moved)
	}
}

// emptyLabelSpace is the width of a cell without content, which only its padding gives it in a browser: 0.4em a side.
const emptyLabelSpace = "margin-inline-start:0.8em"

// dropEmptyLabels removes the label cells of an alignment without a number. The collector gives every row one, and an empty
// one is heard as a column: "row 1; column 1; empty, column 2; over t" (papers5/1513). The table keeps the space the
// column took, so that its formula stays where it was. A multline keeps its cells, and so do an alignment that
// numbers some of its rows and a table with columns set by place, one value for each, as in the tagged PDF (embedLabels).
func dropEmptyLabels(table *Node) {
	rows := table.Elements()
	numbered := func(row *Node) bool {
		return strings.TrimSpace(strings.Join(textsOf(row.Elements()[0]), "")) != ""
	}
	if !rightLabelled(table) || placedColumns(table) || slices.ContainsFunc(rows, numbered) {
		return
	}
	for _, row := range rows {
		row.setElements(row.Elements()[1:])
	}
	appendStyle(table, emptyLabelSpace)
}

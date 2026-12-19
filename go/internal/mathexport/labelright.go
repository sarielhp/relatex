package mathexport

import "strings"

// labelsRight moves the equation numbers of a page's alignments to the right margin, where the
// PDF prints them. The collector writes a row's number as its first cell (reading order and the
// acceptance read it there); only the page's copy is reordered: the number moves to the end of
// its row with right alignment and the table spans the line, without inserting any empty spacer
// cell that would pollute screen-reader table navigation. Multline keeps its one-column lines,
// aligned by their cells.
func labelsRight(node *Node) {
	if node.Name == "mtable" && rightLabelled(node) {
		moveLabels(node)
	}
	for _, child := range node.Elements() {
		labelsRight(child)
	}
}

func rightLabelled(table *Node) bool {
	if strings.TrimSuffix(table.Get("class"), "*") == "multline" {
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

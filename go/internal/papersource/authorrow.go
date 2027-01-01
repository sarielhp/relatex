package papersource

import (
	"math"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

// A style can set the box of each author in an \hbox of its own (\And of AAAI and IJCAI), and each is a paragraph of the document. Boxes
// TeX printed side by side stand so on the page too, not under each other at its left edge (papers6/1039).

// linePlace is where the first line of a block stands: its page and its baseline, in bp down the page.
type linePlace struct {
	page int
	base float64
}

// sameRow is how far the first baselines of two boxes in one row may differ, in bp.
const sameRow = 6.0

// markBesideBoxes marks each paragraph of one table before the first section that is printed to the right of the one before it.
func markBesideBoxes(document *paperdoc.Document, lines map[string][]reading.Extent, tops map[string]linePlace) {
	root := document.Nodes[document.Root]
	if root == nil {
		return
	}
	before := ""
	for _, id := range root.Children {
		node := document.Nodes[id]
		if node != nil && node.Type == "section" {
			return
		}
		if !boxAlone(node) || len(lines[id]) == 0 {
			before = ""
			continue
		}
		if before != "" {
			left, right := reading.Hull(lines[before]), reading.Hull(lines[id])
			row := tops[before].page == tops[id].page && math.Abs(tops[before].base-tops[id].base) <= sameRow
			node.Beside = row && left.Right < right.Left
		}
		before = id
	}
}

// boxAlone is whether a block is a paragraph of nothing but one table.
func boxAlone(node *paperdoc.Node) bool {
	if node == nil || node.Type != "paragraph" {
		return false
	}
	tables := 0
	for _, span := range node.Content {
		switch {
		case span.Type == "table_grid":
			tables++
		case !paperdoc.BlankSpan(span):
			return false
		}
	}
	return tables == 1
}

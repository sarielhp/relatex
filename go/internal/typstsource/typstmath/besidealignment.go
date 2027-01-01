package typstmath

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/mathml"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
	"github.com/sarielhp/relatex/internal/xmltree"
)

// nodeAt writes one node of a sequence, an alignment by what stands beside it.
func (m *MathWriter) nodeAt(nodes []*xmltree.Node, index int) string {
	if text, ok := m.besideAlignment(nodes, index); ok {
		return text
	}
	if text, ok := barText(nodes, index); ok {
		return text
	}
	return m.node(nodes[index])
}

// besideAlignment writes an alignment (aligned, split) that has something beside it in its formula, x = \begin{aligned}
// or a second one: a matrix without fences whose rows keep their alignment points. Written plainly, its first and last
// rows would take in what stands beside it (papers5/1392). False for any other node, for an alignment by itself, and for an
// array with lines (r|l), which is a matrix.
func (m *MathWriter) besideAlignment(nodes []*xmltree.Node, index int) (string, bool) {
	table := tableBetweenSpaces(nodes[index])
	if table == nil || !isAlignmentClass(table.Attrs["class"]) && !isAlignedColumns(table.Attrs["columnalign"]) {
		return "", false
	}
	if lines := mathml.TableLinesOf(table.Attrs["rowlines"], table.Attrs["columnlines"], table.Attrs["frame"], 2, 2); lines.Any() {
		return "", false
	}
	if !slices.ContainsFunc(nodes[:index], prints) && !slices.ContainsFunc(nodes[index+1:], prints) {
		return "", false
	}
	rows := []string{}
	for _, row := range table.Elements() {
		cells := m.rowCellsBy(row, func(cell *xmltree.Node) string { return argument(m.part(cell.Elements())) })
		rows = append(rows, strings.Join(cells, " & "))
	}
	for len(rows) > 1 && strings.Trim(rows[len(rows)-1], ` &"`) == "" { // a \\ behind the last row
		rows = rows[:len(rows)-1]
	}
	return "mat(delim: #none, row-gap: #0.65em, " + strings.Join(rows, "; ") + ")", true
}

func prints(node *xmltree.Node) bool { return strtext.Strip(node.Content()) != "" }

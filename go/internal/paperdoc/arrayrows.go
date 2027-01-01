package paperdoc

import (
	"regexp"

	"github.com/sarielhp/relatex/internal/mathml"
)

// The rows of the arrays in formulas (mathml.ReadArrayRows). A math node keeps the collector's MathML, and the rooms of the rows
// beside it, by path, as it does its colours.

func (node *Node) readArrayRows(f *fields) {
	list, ok := f.rest["array_rows"].([]any)
	if !ok {
		return
	}
	rows := make([]mathml.ArrayRow, 0, len(list))
	for _, value := range list {
		g := newFields(asMap(value))
		row := mathml.ArrayRow{Path: g.str("path"), Height: g.str("height"), Depth: g.str("depth"), Close: g.rest["close"] == true}
		delete(g.rest, "close")
		if len(g.rest) != 0 {
			return
		}
		rows = append(rows, row)
	}
	node.ArrayRows = rows
	delete(f.rest, "array_rows")
}

func arrayRowList(rows []mathml.ArrayRow) []any {
	list := make([]any, len(rows))
	for index, row := range rows {
		own := map[string]any{"path": row.Path, "height": row.Height, "depth": row.Depth}
		if row.Close {
			own["close"] = true
		}
		list[index] = own
	}
	return list
}

var rowLength = regexp.MustCompile(`\A[0-9]+\.[0-9]{4}em\z`)

// checkArrayRows: each room is that of another row of the formula's arrays, in document order.
func checkArrayRows(node *Node, math *mathml.Node) {
	if node.ArrayRows == nil {
		return
	}
	next := 0
	for _, path := range mathml.RowPaths(math) {
		if next < len(node.ArrayRows) && node.ArrayRows[next].Path == path {
			if !rowLength.MatchString(node.ArrayRows[next].Height) || !rowLength.MatchString(node.ArrayRows[next].Depth) {
				fail("Invalid room of an array's row")
			}
			next++
		}
	}
	if next == 0 || next != len(node.ArrayRows) {
		fail("Invalid rows of a formula's arrays")
	}
}

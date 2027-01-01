package paperdoc

import (
	"fmt"

	"github.com/sarielhp/relatex/internal/mathml"
)

func (v *validation) checkMath(node *Node) {
	math := mathml.ParsePaper(textOf(node.MathML))
	v.checkMathColors(node, math)
	checkMathGrounds(node, math)
	checkArrayRows(node, math)
	checkFrameSizes(node, math)
	for index, id := range node.Children {
		row := v.node(id)
		path := fmt.Sprintf("/math/mtable/mtr[%d]", index+1)
		if row.Type != "math_row" || row.Index == nil || *row.Index != int64(index+1) || textOf(row.MathMLPath) != path {
			fail("Invalid mathematical row")
		}
		element := math.Row(index + 1)
		if element == nil {
			fail("Missing mathematical row")
		}
		cells := element.Elements()
		if len(cells) == 0 {
			fail("undefined method 'attributes' for nil")
		}
		var tag *string
		if cells[0].Attr("intent") == ":equation-label" {
			t := mathml.LabelText(cells[0])
			tag = &t
		}
		if (row.Tag == nil) != (tag == nil) || (row.Tag != nil && *row.Tag != *tag) {
			fail("Mathematical tag mismatch in row %d of %s: %q in the document, %q in the formula", index+1, node.ID, textOf(row.Tag), textOf(tag))
		}
	}
}

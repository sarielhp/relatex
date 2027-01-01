package typsttables

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
)

// stackWidth is the width of a formula that is one stack of placed parts (a proof tree of bussproofs), in points.
var stackWidth = regexp.MustCompile(`^<math[^>]*><mpadded [^>]*width="([0-9.]+)pt"><mpadded `)

// stackSlackPT is how much wider than its cell a line of stacks may be by rounding.
const stackSlackPT = 0.5

// keepStacks finds the cells that hold nothing but stacks that stand beside one another in the cell's width. Such a cell is one line though it
// is deeper than high, and a row of them has the height LaTeX gave it, with the room of \\[4ex] (the rules in the tables of papers/0229).
func (geometry *tableGeometry) keepStacks(ctx *core.Ctx, cells []*paperdoc.Cell) {
	if geometry == nil {
		return
	}
	geometry.stacks = map[*paperdoc.Cell]bool{}
	for _, cell := range cells {
		if cell == nil {
			continue
		}
		if width, ok := stacksWidth(ctx, cell); ok && width <= spPoints(cell.Extra["width_sp"])+stackSlackPT {
			geometry.stacks[cell] = true
		}
	}
}

// stacksWidth is how wide the stacks of a cell are together; false for a cell with anything else or none.
func stacksWidth(ctx *core.Ctx, cell *paperdoc.Cell) (width float64, ok bool) {
	for _, span := range cell.Content {
		switch {
		case span == nil || span.Type == "text" && (span.Text == nil || strings.TrimSpace(*span.Text) == ""):
			continue
		case span.Type != "math" || span.Node == nil:
			return 0, false
		}
		node := ctx.Doc.Nodes[*span.Node]
		if node == nil || node.MathML == nil {
			return 0, false
		}
		stack := stackWidth.FindStringSubmatch(*node.MathML)
		if stack == nil {
			return 0, false
		}
		own, err := strconv.ParseFloat(stack[1], 64)
		if err != nil {
			return 0, false
		}
		width, ok = width+own, true
	}
	return width, ok
}

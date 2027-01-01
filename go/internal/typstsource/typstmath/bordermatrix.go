package typstmath

import (
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/xmltree"
)

// Plain TeX's \bordermatrix sets the matrix with its labels as one stack, moved back so that its first column stands
// left of the opening fence and its first row above both (papers/0097). Typst's mat has no such labels.

// borderedRow is the height of a row of a bordered matrix, in em.
const borderedRow = 1.4

// startsOutside reports whether the stack at a position has entries left of the fence at open: a space between them,
// narrower than zero, moves the stack back by more than the margin its first entry stands at.
func startsOutside(nodes []*xmltree.Node, open, stack int) bool {
	back := 0.0
	for _, space := range nodes[open+1 : stack] {
		back -= Length(space.Attrs["width"])
	}
	return back > quad && slices.ContainsFunc(unwrapSingle(nodes[stack]).Elements(), func(chunk *xmltree.Node) bool {
		return firstPrinting(chunk) != nil && positionedChunk(chunk) && Length(chunk.Attrs["lspace"]) < back-columnTolerance
	})
}

// withBorder writes the matrix between fences as a Typst grid with its first row above them, its first column on their
// left, and its lines between them.
func (g placedGrid) withBorder(open, closing string) string {
	inside := len(g.cells) - 1
	height := float64(borderedRow * float64(inside))
	fence := func(column int, sign string) string {
		return "grid.cell(x: " + strconv.Itoa(column) + ", y: 1, rowspan: " + strconv.Itoa(inside) +
			", $stretch(\\" + sign + ", size: #" + formatPt(height) + "em)$)"
	}
	parts := []string{"columns: " + strconv.Itoa(g.columns+2), "rows: " + formatPt(borderedRow) + "em",
		"align: center + horizon", "inset: (x: 0.3em)", fence(1, open), fence(g.columns+1, closing)}
	for _, line := range g.across {
		parts = append(parts, "grid.hline(y: "+strconv.Itoa(line)+", start: 2, end: "+strconv.Itoa(g.columns+1)+", stroke: "+drawnLength(ruleStroke)+")")
	}
	for _, line := range g.down {
		parts = append(parts, "grid.vline(x: "+strconv.Itoa(line+1)+", start: 1, stroke: "+drawnLength(ruleStroke)+")")
	}
	for y, cells := range g.cells {
		for at, cell := range cells {
			x := at
			if at > 0 {
				x++
			}
			parts = append(parts, "grid.cell(x: "+strconv.Itoa(x)+", y: "+strconv.Itoa(y)+")[$"+cell+"$]")
		}
	}
	// The middle of the rows inside the fences stands on the height of a minus sign.
	return "#box(baseline: " + formatPt(float64(height/2)-0.25) + "em)[#set par(leading: 0pt);#grid(" + strings.Join(parts, ", ") + ")]\"\""
}

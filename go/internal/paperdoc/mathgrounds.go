package paperdoc

import (
	"slices"

	"github.com/sarielhp/relatex/internal/mathml"
)

// The grounds of the cells of formulas' arrays, kept beside the MathML by path as the colours of its letters are (mathcolors.go).

// readGrounds are the grounds of the cells of a formula's coloured form, one for each cell and "" for a plain one; nil without any.
func readGrounds(payload string) []string {
	grounds, painted := []string{}, false
	if payload == "" {
		return nil
	}
	for _, cell := range mathml.ParsePaper(payload).Cells() {
		color := cell.Attr("mathbackground")
		grounds, painted = append(grounds, color), painted || color != ""
	}
	if !painted {
		return nil
	}
	return grounds
}

// groundsOf are the grounds of the cells of a node's MathML; complete is false when its cells are not those of the collector's formula.
func (c formulaColors) groundsOf(source string, lines []int64) (grounds []mathml.Ink, complete bool) {
	if !slices.ContainsFunc(lines, func(formula int64) bool { return c.grounds[formula] != nil }) {
		return nil, true
	}
	root := mathml.ParsePaper(source)
	cells, painted := root.Cells(), map[*mathml.Node]string{}
	if len(lines) != 1 || len(cells) != len(c.grounds[lines[0]]) {
		return nil, false
	}
	for index, color := range c.grounds[lines[0]] {
		painted[cells[index]] = color
	}
	return mathml.WriteGrounds(root, painted), true
}

// checkMathGrounds: each ground is that of another cell of the formula, in document order.
func checkMathGrounds(node *Node, math *mathml.Node) {
	if node.MathGrounds == nil {
		return
	}
	grounds := mathml.WriteGrounds(math, mathml.ReadGrounds(math, node.MathGrounds))
	if len(grounds) == 0 || !slices.Equal(grounds, node.MathGrounds) ||
		slices.ContainsFunc(grounds, func(ground mathml.Ink) bool { return !inkPattern.MatchString(ground.Color) }) {
		fail("Invalid grounds of a formula's cells")
	}
}

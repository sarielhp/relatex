package typstmath

import (
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/xmltree"
)

// Typst sets the parts of a formula in the sizes of TeX, but it chooses them itself: a cell of a matrix and a part of a
// fraction are a size smaller than what is around them. Where the model says another size, the part is written in
// Typst's function for it, so that the limits of a \displaystyle sum in a fraction stand under and over it.

// mathSize is the size Typst sets a part of a formula in.
type mathSize int

const (
	displaySize mathSize = iota
	textSize
	scriptSize
	smallestSize
)

// sizeFunctions are the Typst functions that set their argument in a size.
var sizeFunctions = [...]string{displaySize: "display", textSize: "inline", scriptSize: "script", smallestSize: "sscript"}

// part is the size of a fraction's part or a matrix's cell in a formula of this size.
func (size mathSize) part() mathSize { return min(size+1, smallestSize) }

// script is the size of a script of a formula of this size.
func (size mathSize) script() mathSize { return min(max(size, textSize)+1, smallestSize) }

// matrixSize is the size a matrix is written in. TeX sets the cells in the size of running text wherever the matrix stands; Typst
// sets them a size smaller than what is around it, so that a matrix in running text is written in display size (papers4/0942,
// Table 2). One whose cells all say that they are small, a smallmatrix, stays as it is.
type matrixSize struct {
	mathSize
	raised bool // to display size, in running text
}

func (m *MathWriter) matrixSize(cells []*xmltree.Node) matrixSize {
	small := func(cell *xmltree.Node) bool {
		if parts := cell.Elements(); cell.Name == "mtd" && len(parts) == 1 {
			cell = parts[0]
		}
		inside := unwrapSingle(cell)
		size, stated := statedSize(inside)
		return stated && size >= scriptSize || len(inside.Elements()) == 0 && strings.TrimSpace(inside.Content()) == ""
	}
	if m.size != textSize || !slices.ContainsFunc(cells, func(cell *xmltree.Node) bool { return !small(cell) }) {
		return matrixSize{mathSize: m.size}
	}
	return matrixSize{displaySize, true}
}

// written is a written matrix or cases as it stands in its formula.
func (size matrixSize) written(text string) string {
	if size.raised {
		return sizeFunctions[displaySize] + "(" + text + ")"
	}
	return text
}

// tableCells are the cells of a table, row by row.
func tableCells(table *xmltree.Node) []*xmltree.Node {
	cells := []*xmltree.Node{}
	for _, row := range table.Elements() {
		cells = append(cells, row.Elements()...)
	}
	return cells
}

// sized is what write writes, for a place Typst sets in the given size.
func (m *MathWriter) sized(size mathSize, write func() string) string {
	around := m.size
	m.size = size
	text := write()
	m.size = around
	return text
}

// cell writes a cell of a matrix of this size.
func (m *MathWriter) cell(size matrixSize, nodes []*xmltree.Node) string {
	return m.sized(size.part(), func() string { return m.sequence(nodes) })
}

// part writes a part of a formula that Typst sets a size smaller.
func (m *MathWriter) part(nodes []*xmltree.Node) string {
	return m.sized(m.size.part(), func() string { return m.sequence(nodes) })
}

// script writes a script, a limit or the label of a brace.
func (m *MathWriter) script(node *xmltree.Node) string {
	return m.sized(m.size.script(), func() string { return m.node(node) })
}

// statedSize is the size an mstyle says; false for one that says none.
func statedSize(element *xmltree.Node) (mathSize, bool) {
	style, ok := element.Attrs["displaystyle"]
	if element.Name != "mstyle" || !ok {
		return 0, false
	}
	if style == "true" {
		return displaySize, true
	}
	switch element.Attrs["scriptlevel"] {
	case "1":
		return scriptSize, true
	case "2":
		return smallestSize, true
	}
	return textSize, true
}

// statedScale is how large an mstyle says its content is beside the formula (the name of a rule in \tiny), 1 for one that does not.
func statedScale(element *xmltree.Node) float64 {
	percent, ok := strings.CutSuffix(element.Attrs["mathsize"], "%")
	value, err := strconv.ParseFloat(percent, 64)
	if element.Name != "mstyle" || !ok || err != nil || value <= 0 {
		return 1
	}
	return value / 100
}

// sizeSwitch is the size of an mstyle without content, which is that of all that follows it, as a \scriptstyle is: the
// denominator of a \nicefrac (papers2/0252).
func sizeSwitch(element *xmltree.Node) (mathSize, bool) {
	size, ok := statedSize(element)
	return size, ok && len(element.Elements()) == 0
}

// style writes an mstyle: its content, in the size it says where Typst would set another.
func (m *MathWriter) style(element *xmltree.Node) string {
	size, ok := statedSize(element)
	if !ok {
		return m.sequence(element.Elements())
	}
	return m.inSize(size, element.Elements())
}

// inSize writes nodes in a size, with its function where Typst would set another. In a part Typst has made smaller the
// function is left out where they look the same without it.
func (m *MathWriter) inSize(size mathSize, nodes []*xmltree.Node) string {
	around := m.size
	text := m.sized(size, func() string { return m.sequence(nodes) })
	same := size == around ||
		around != m.whole && max(size, around) <= textSize && !slices.ContainsFunc(nodes, sizeShows)
	if same || strings.TrimSpace(text) == "" {
		return text
	}
	return sizeFunctions[size] + "(" + argument(text) + ")"
}

// alignedCell writes a cell of an alignment, which Typst sets in the size around it. TeX sets one that says no size, of
// an array or the middle column of an eqnarray, in text style.
func (m *MathWriter) alignedCell(cell *xmltree.Node) string {
	if m.size == displaySize && slices.ContainsFunc(cell.Elements(), sizeShows) {
		return m.inSize(textSize, cell.Elements())
	}
	return m.sequence(cell.Elements())
}

// soleCell is the cell of a table that has one only: a formula and no matrix; nil for any other.
func soleCell(table *xmltree.Node) *xmltree.Node {
	if rows := table.Elements(); len(rows) == 1 && len(rows[0].Elements()) == 1 {
		return rows[0].Elements()[0]
	}
	return nil
}

// largeOperators are the operators that are larger in a display than in a line of text.
const largeOperators = "∑∏∐∫∬∭∮∯⋃⋂⋀⋁⨀⨁⨂⨄⨅⨆"

// sizeShows reports whether a node prints otherwise in a display than in a line of text: a fraction, a large operator,
// limits that move (in Typst those of \lim\limits too, papers2/0338), a matrix or a stack that may be one. What says its own size does not count, and neither does a
// script, whose size is the same in both.
func sizeShows(node *xmltree.Node) bool {
	if _, stated := statedSize(node); stated {
		return false
	}
	parts := node.Elements()
	switch node.Name {
	case "mfrac", "mtable":
		return true
	case "mo", "mi":
		return strings.ContainsAny(node.Content(), largeOperators)
	case "mpadded":
		if positionedChunk(node) {
			return true
		}
	case "munder", "mover", "munderover":
		if len(parts) > 0 && (limitsMove(parts[0]) || typstLimits(parts[0])) {
			return true
		}
		parts = parts[:min(len(parts), 1)]
	case "msub", "msup", "msubsup", "mmultiscripts":
		parts = parts[:min(len(parts), 1)]
	}
	return slices.ContainsFunc(parts, sizeShows)
}

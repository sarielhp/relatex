package typstmath

import "github.com/sarielhp/relatex/internal/xmltree"

// linesFromTop writes the lines of a multlined[t], a table of one column whose first line, not its middle, stands on the line around
// it: Typst centres a mat there, which put the left side of the equation between its lines (papers6/1455 eq. (3.2)). They
// become lines of the alignment around them. Its last line, which TeX sets at the right, begins with the space that tells it from the
// other tables of one column; TeX's empty line between two lines is their distance.
func (m *MathWriter) linesFromTop(box *xmltree.Node) (string, bool) {
	table := unwrapSingle(box)
	if table.Name != "mtable" || Length(box.Attrs["voffset"]) >= 0 {
		return "", false
	}
	var cells []*xmltree.Node
	for _, row := range table.Elements() {
		if len(row.Elements()) != 1 {
			return "", false
		}
		if cell := row.Elements()[0]; firstPrinting(cell) != nil {
			cells = append(cells, cell)
		}
	}
	if len(cells) < 2 || !startsWithGap(cells[len(cells)-1]) {
		return "", false
	}
	lines := make([]string, len(cells))
	for at, cell := range cells {
		lines[at] = m.alignedCell(cell)
	}
	return JoinLines(lines), true
}

// startsWithGap reports whether the first thing in a cell is a space.
func startsWithGap(cell *xmltree.Node) bool {
	for node := cell; ; {
		parts := node.Elements()
		if len(parts) == 0 {
			return node.Name == "mspace"
		}
		node = parts[0]
	}
}

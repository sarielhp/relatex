package mathml

// The grounds of an array's cells (colortbl's \cellcolor, \rowcolor and \columncolor). The collector writes them as mathbackground on the
// cells of a formula's coloured form; the document keeps them beside the plain MathML, each at the path of its cell.

// Cells are the cells of a formula's tables, in document order.
func (n *Node) Cells() []*Node {
	cells := []*Node{}
	if n.Name == "mtd" {
		cells = append(cells, n)
	}
	for _, child := range n.Elements() {
		cells = append(cells, child.Cells()...)
	}
	return cells
}

// ReadGrounds are the grounds of the painted cells of a formula, by cell.
func ReadGrounds(root *Node, grounds []Ink) map[*Node]string {
	colors, painted := map[string]string{}, map[*Node]string{}
	for _, ground := range grounds {
		colors[ground.Path] = ground.Color
	}
	VisitPaths(root, func(element *Node) string { return element.Name }, func(element *Node, path string) {
		if color := colors[path]; color != "" && element.Name == "mtd" {
			painted[element] = color
		}
	})
	return painted
}

// WriteGrounds are the same grounds by path, in document order; nil without one.
func WriteGrounds(root *Node, painted map[*Node]string) []Ink {
	var grounds []Ink
	VisitPaths(root, func(element *Node) string { return element.Name }, func(element *Node, path string) {
		if color := painted[element]; color != "" {
			grounds = append(grounds, Ink{Path: path, Color: color})
		}
	})
	return grounds
}

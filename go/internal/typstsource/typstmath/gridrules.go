package typstmath

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/mathml"
	"github.com/sarielhp/relatex/internal/xmltree"
)

// The lines of a stack of placed entries: an array's | and \hline (a partitioned matrix, papers4/1059) and the
// frame of \boxed. LuaMML records each as a filled space at its place in the stack.

// stackRule is one filled rule of a stack: its left edge, its foot (a voffset) and its size.
type stackRule struct {
	x, foot, width, height, depth float64
}

func (r stackRule) upright() bool { return r.height > r.width }

// stackRules are the filled rules placed in a stack.
func stackRules(stack *xmltree.Node) []stackRule {
	rules := []stackRule{}
	for _, chunk := range unwrapSingle(stack).Elements() {
		content := unwrapSingle(chunk)
		if !positionedChunk(chunk) || content.Name != "mspace" || content.Attrs["mathbackground"] == "" {
			continue
		}
		depth := Length(content.Attrs["depth"])
		rule := stackRule{x: Length(chunk.Attrs["lspace"]), foot: Length(chunk.Attrs["voffset"]) - depth, depth: depth,
			width: Length(content.Attrs["width"]), height: Length(content.Attrs["height"]) + depth}
		if rule.width > 0 && rule.height > 0 {
			rules = append(rules, rule)
		}
	}
	return rules
}

// lineTolerance is how far, in points, a line may end from the edge it runs to.
const lineTolerance = 3.5

// gridLines are the lines of a stack of rows whose columns start at starts, as a placedGrid holds them: across and
// down. A line beside some of the rows or columns only is left out, and partial says so. Of the two lines of a ||
// or \hline\hline there is one.
func gridLines(stack *xmltree.Node, rows [][]gridEntry, starts []float64) (across, down []int, partial bool) {
	thick := 0.0
	pieces, tall := map[int]int{}, map[int]float64{}
	for _, rule := range stackRules(stack) {
		if rule.upright() {
			at, _ := slices.BinarySearch(starts, rule.x)
			pieces[at]++
			tall[at] += rule.height
			continue
		}
		thick += rule.height
		if rule.width < Length(stack.Attrs["width"])-lineTolerance {
			partial = true
			continue
		}
		at := 0
		for at < len(rows) && rows[at][0].offset > rule.foot {
			at++
		}
		across = append(across, at)
	}
	for at, height := range tall {
		// An upright line is set piece by piece, one for each row, or in one piece as high as the stack.
		if pieces[at] < len(rows) && height+thick < stackHeight(stack)-lineTolerance {
			partial = true
			continue
		}
		down = append(down, at)
	}
	slices.Sort(across)
	slices.Sort(down)
	return slices.Compact(across), slices.Compact(down), partial
}

func stackHeight(stack *xmltree.Node) float64 {
	return Length(stack.Attrs["height"]) + Length(stack.Attrs["depth"])
}

// ruledRowGap keeps a line between two rows clear of their scripts, which Typst's own gap does not.
const ruledRowGap = "#0.5em"

// mat writes the matrix as Typst's mat, whose augment draws the lines.
func (g placedGrid) mat(delimiter string) string {
	lines := []string{}
	if len(g.across) > 0 {
		lines = append(lines, "hline: "+offsetList(g.across))
	}
	if len(g.down) > 0 {
		lines = append(lines, "vline: "+offsetList(g.down))
	}
	arguments := "delim: " + delimiter + ", "
	if len(lines) > 0 {
		arguments += "augment: #(" + strings.Join(lines, ", ") + "), "
	}
	if len(g.across) > 0 {
		arguments += "row-gap: " + ruledRowGap + ", "
	}
	rows := make([]string, len(g.cells))
	for at, cells := range g.cells {
		rows[at] = strings.Join(g.alignedCells(cells), ", ")
	}
	return g.size.written("mat(" + arguments + strings.Join(rows, "; ") + ")")
}

// offsetList is a Typst array of numbers.
func offsetList(offsets []int) string {
	written := make([]string, len(offsets))
	for at, offset := range offsets {
		written[at] = strconv.Itoa(offset)
	}
	return "(" + strings.Join(written, ", ") + ",)"
}

// edged reports a line along an edge of the matrix, beside which Typst's mat moves its other lines onto the entries.
func (g placedGrid) edged() bool {
	return slices.Contains(g.across, 0) || slices.Contains(g.across, len(g.cells)) ||
		slices.Contains(g.down, 0) || slices.Contains(g.down, g.columns)
}

// table writes the matrix as a Typst grid with its lines, the middle of it on the height of a minus sign.
func (g placedGrid) table() string {
	parts := []string{"columns: " + strconv.Itoa(g.columns), "align: " + g.alignment(), "inset: (x: 0.4em, y: 0.3em)"}
	for _, line := range g.across {
		parts = append(parts, "grid.hline(y: "+strconv.Itoa(line)+", stroke: "+drawnLength(ruleStroke)+")")
	}
	for _, line := range g.down {
		parts = append(parts, "grid.vline(x: "+strconv.Itoa(line)+", stroke: "+drawnLength(ruleStroke)+")")
	}
	for _, cells := range g.cells {
		for _, cell := range cells {
			parts = append(parts, "$"+cell+"$")
		}
	}
	return "#box(baseline: 50% - 0.25em)[#set par(leading: 0pt);#grid(" + strings.Join(parts, ", ") + ")]\"\""
}

// openBrace is the delimiter of cases, whose columns Typst sets flush left.
const openBrace = `#("{", none)`

// linedTable writes a table with the lines of its MathML, the | and \hline of an array, or with columns set flush left or right, which
// Typst's mat centres, between two fences or none. False for any other.
func (m *MathWriter) linedTable(table *xmltree.Node, delimiter string) (string, bool) {
	if !tableLooksLined(table, delimiter) {
		return "", false
	}
	grid := placedGrid{size: m.matrixSize(tableCells(table))}
	for _, row := range table.Elements() {
		cells := []string{}
		for _, cell := range row.Elements() {
			cells = append(cells, argument(m.cell(grid.size, cell.Elements())))
		}
		grid.cells = append(grid.cells, cells)
		grid.columns = max(grid.columns, len(cells))
	}
	lines := mathml.TableLinesOf(table.Attrs["rowlines"], table.Attrs["columnlines"], table.Attrs["frame"], len(grid.cells), grid.columns)
	grid.aligns = statedAligns(table.Attrs["columnalign"], grid)
	sided := slices.ContainsFunc(grid.aligns, func(align columnAlign) bool { return align != alignCentre })
	if !lines.Any() && (!sided || delimiter == openBrace || isAlignmentClass(table.Attrs["class"]) || isAlignedColumns(table.Attrs["columnalign"])) {
		return "", false
	}
	grid.across, grid.down = mathml.Places(lines.Across), mathml.Places(lines.Down)
	if grid.edged() {
		return grid.table(), true
	}
	return grid.mat(delimiter), true
}

// tableLooksLined: the table can have lines or columns set flush, by its attributes alone. The entries of any other are not written to
// find that out: in a matrix of matrices each would be written twice, and those in it four times (Codex's review of 2026-12-29).
func tableLooksLined(table *xmltree.Node, delimiter string) bool {
	columns := 0
	for _, row := range table.Elements() {
		columns = max(columns, len(row.Elements()))
	}
	if mathml.TableLinesOf(table.Attrs["rowlines"], table.Attrs["columnlines"], table.Attrs["frame"], len(table.Elements()), columns).Any() {
		return true
	}
	stated := table.Attrs["columnalign"]
	return (strings.Contains(stated, "left") || strings.Contains(stated, "right")) && delimiter != openBrace &&
		!isAlignmentClass(table.Attrs["class"]) && !isAlignedColumns(stated)
}

// statedAligns are the alignments of a grid's columns that a table's columnalign states, whose last one holds for the columns
// after it. A column with alignment points of its own stays centred.
func statedAligns(stated string, grid placedGrid) []columnAlign {
	names := strings.Fields(stated)
	if len(names) == 0 {
		return nil
	}
	aligns := make([]columnAlign, grid.columns)
	for at := range aligns {
		aligns[at] = map[string]columnAlign{"left": alignLeft, "right": alignRight}[names[min(at, len(names)-1)]]
	}
	for _, row := range grid.cells {
		for at, cell := range row {
			if strings.Contains(cell, "&") {
				aligns[at] = alignCentre
			}
		}
	}
	return aligns
}

// undrawnLines is the loss of a line beside some entries of a matrix only, or of one in a stack that is no matrix.
const undrawnLines = "a line drawn in a formula has no Typst form"

// ruledGrid: a stack with lines and no fences around it, a table set in math (papers5/1370).
func (m *MathWriter) ruledGrid(stack *xmltree.Node) (string, bool) {
	if len(stackRules(stack)) == 0 {
		return "", false
	}
	rows, ok := m.placedRows(unwrapSingle(stack).Elements()) // once: a stack in a stack would be written twice at each level
	if tree, one := m.proofTree(stack, rows); ok && one {
		return tree, true
	}
	grid, matrix := m.gridOfRows(stack, rows)
	if !ok || !matrix {
		m.lost = undrawnLines
		return "", false
	}
	if !grid.edged() {
		return grid.mat("#none"), true
	}
	// The cells of a Typst grid are formulas of their own, in text style whatever is around them.
	m.sized(displaySize, func() string { grid, _ = m.gridOf(stack); return "" })
	return grid.table(), true
}

// The padding of \fbox, which \boxed sets its formula in, and the thickness of LaTeX's lines.
const (
	frameInset = 3.0
	ruleStroke = 0.4
)

// linedWords: words of a formula with a line as wide as they are, below their baseline (\text{\underline{SHM}}, papers6/1440) or through
// them (\text{\sout{old}}).
func (m *MathWriter) linedWords(stack *xmltree.Node) (string, bool) {
	rules := stackRules(stack)
	if len(rules) != 1 || rules[0].upright() || rules[0].foot == 0 || rules[0].foot+rules[0].height >= Length(stack.Attrs["height"]) ||
		math.Abs(rules[0].width-Length(stack.Attrs["width"])) > columnTolerance {
		return "", false
	}
	words := []*xmltree.Node{}
	for _, chunk := range unwrapSingle(stack).Elements() {
		name := unwrapSingle(chunk).Name
		switch {
		case name == "mspace":
		case name == "mtext" && positionedChunk(chunk) && Length(chunk.Attrs["voffset"]) == 0:
			words = append(words, chunk)
		default:
			return "", false
		}
	}
	if len(words) == 0 {
		return "", false
	}
	if rules[0].foot > 0 {
		return "cancel(" + argument(m.sequence(words)) + ", length: #100%, angle: #90deg)", true
	}
	return "underline(" + argument(m.sequence(words)) + ")", true
}

// framed: a formula in a frame (\boxed): the lines at the two sides of the box, from its top to its foot, and those above
// and below the formula they enclose, which documents before 0.3.115 have no record of. A formula taller
// than its line keeps its height in the box only where the lines of a paragraph have no space between them.
func (m *MathWriter) framed(stack *xmltree.Node) (string, bool) {
	rules := stackRules(stack)
	sides := slices.DeleteFunc(slices.Clone(rules), func(rule stackRule) bool { return frameEdge(rule, stack) })
	if len(sides) != 2 || len(rules) != 2 && len(rules) != 4 || !frameSides(sides, stack) {
		return "", false
	}
	inside := slices.DeleteFunc(slices.Clone(unwrapSingle(stack).Elements()), func(chunk *xmltree.Node) bool {
		return !positionedChunk(chunk) || unwrapSingle(chunk).Name == "mspace"
	})
	if len(inside) != 1 && !framedLine(inside, sides) {
		return "", false
	}
	body := m.sized(min(m.size, textSize), func() string { return m.sequence(inside) })
	if m.size == displaySize {
		body = "display(" + argument(body) + ")"
	}
	return "#box(stroke: " + drawnLength(ruleStroke) + ", inset: " + drawnLength(frameInset) +
		")[#set par(leading: 0pt);$" + body + "$]\"\"", true
}

// framedLine reports whether the pieces inside the two sides are a line of words (\fbox{one \textit{two} three}): on one
// baseline, words among them, and no farther from the sides than \fbox sets them. The cells of an array stand farther in.
func framedLine(inside []*xmltree.Node, sides []stackRule) bool {
	words := false
	for _, chunk := range inside {
		if Length(chunk.Attrs["voffset"]) != 0 {
			return false
		}
		words = words || unwrapSingle(chunk).Name == "mtext"
	}
	left := min(sides[0].x, sides[1].x)
	return words && Length(inside[0].Attrs["lspace"])-left-ruleStroke < frameInset+lineTolerance/2
}

// frameEdge reports whether a rule is the line along the top or the foot of a box, as wide as it.
func frameEdge(rule stackRule, stack *xmltree.Node) bool {
	top, foot := Length(stack.Attrs["height"]), -Length(stack.Attrs["depth"])
	return !rule.upright() && math.Abs(rule.width-Length(stack.Attrs["width"])) < columnTolerance &&
		(math.Abs(rule.foot+rule.height-top) < drawnTolerance || math.Abs(rule.foot-foot) < drawnTolerance)
}

// frameSides reports whether the two rules are the sides of a box: at its edges and as high as it. An array's |
// has a depth of its own, a frame's side stands on the foot of the box.
func frameSides(rules []stackRule, stack *xmltree.Node) bool {
	left, right := rules[0], rules[1]
	if left.x > right.x {
		left, right = right, left
	}
	for _, rule := range rules {
		if !rule.upright() || rule.depth != 0 || math.Abs(rule.height-stackHeight(stack)) > lineTolerance {
			return false
		}
	}
	return math.Abs(left.x) < columnTolerance && math.Abs(right.x+right.width-Length(stack.Attrs["width"])) < columnTolerance
}

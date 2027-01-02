package html

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/mathexport"
	"github.com/sarielhp/relatex/internal/mathwidth"
	"github.com/sarielhp/relatex/internal/pagetree"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// Each row of an align or eqnarray is a display of its own, which a browser would centre by itself: the relations, one
// under the other in print, would stand at another place in each row (papers4/1162). TeX gives the rows common columns.
// No style rule can share columns between displays, so the widest left side and the widest right side of the rows are
// estimated, and the stylesheet (alignedCSS) starts every row at the same place and gives its left column the same width.

// rowWidths are the widths of the parts of an equation's rows, in thousandths of the text size, and whether a number stands
// before one of them.
type rowWidths struct {
	left, relation, right, number int
	// beside is the space on each side of the relation: the document's (an eqnarray's), else the browser's.
	beside       int
	numberBefore bool
	// centred is whether there is a column for the relation: an eqnarray's, which may be empty in every row (\Leftrightarrow && a = b, papers4/1034).
	centred bool
	// further are the widths of the columns after the first two in an alignment of several groups, columns how many there are.
	further [maxColumns - 2]int
	columns int
	// adjacent is whether the groups stand beside each other without a gap: an alignat's.
	adjacent bool
}

// maxColumns is how many columns of an alignment the stylesheet can place: four groups.
const maxColumns = 8

// leastGap is the room between two groups of columns where the line is full, in thousandths of the text size: TeX's \minalignsep.
const leastGap = 1000

// alignedSlack is added to the estimate of the left side, a seventh and this much: a row wider than the common column would
// stand off, while a column somewhat too wide only moves all of them.
const alignedSlack = 600

// alignedRows are the common widths of the rows of the document's equations of several rows, by block, read once. An
// \intertext between two rows leaves their columns alone.
func (p *Paper) alignedRows() map[string]rowWidths {
	if p.rowWidths != nil {
		return p.rowWidths
	}
	rows, common := map[int64][]string{}, map[int64]rowWidths{}
	for identifier := range p.doc.Nodes {
		if widths, entity, ok := p.rowOfEquation(identifier); ok {
			rows[entity], common[entity] = append(rows[entity], identifier), common[entity].widest(widths)
		}
	}
	p.rowWidths = map[string]rowWidths{}
	for entity, widths := range common {
		if widths.columns > 2 && !widths.groupsFit() {
			continue
		}
		// A row alone needs its widths for its number: the browser would give the room of the line to all columns; and for the gaps between
		// its groups, which the browser sets as narrow as any (papers6/1404).
		if len(rows[entity]) < 2 && widths.number == 0 && widths.columns <= 2 {
			continue
		}
		for _, identifier := range rows[entity] {
			p.rowWidths[identifier] = widths
		}
	}
	return p.rowWidths
}

func (w rowWidths) widest(other rowWidths) rowWidths {
	widest := rowWidths{
		left: max(w.left, other.left), relation: max(w.relation, other.relation),
		right: max(w.right, other.right), number: max(w.number, other.number),
		numberBefore: w.numberBefore || other.numberBefore, centred: w.centred || other.centred, beside: max(w.beside, other.beside), columns: max(w.columns, other.columns),
		adjacent: w.adjacent || other.adjacent,
	}
	for column := range widest.further {
		widest.further[column] = max(w.further[column], other.further[column])
	}
	return widest
}

// rowOfEquation reads a display that is a row of an equation, or all its rows, with one alignment point: the widths of its
// parts and the equation it is of.
func (p *Paper) rowOfEquation(identifier string) (widths rowWidths, entity int64, ok bool) {
	node := p.doc.Nodes[identifier]
	if node == nil || node.Type != "display_math" || node.Semantics == nil || node.Semantics.Entity == nil {
		return widths, -1, false
	}
	content := node.Content
	if p.labelLine(node) {
		// The label has its own line; the row is its formula.
		content = content[len(content)-1:]
	}
	formula, before, beside := p.formulaAndNumber(content)
	if formula == nil || !strings.Contains(*formula, "<mtable") {
		return widths, -1, false
	}
	math := mathexport.ParsePaper(*formula)
	mathexport.FitToPage(math, p.base)
	widths, ok = widthsOfRow(pagetree.Parse(math.String()))
	if !ok {
		return widths, -1, false
	}
	if beside {
		widths.number = numberBeside
	}
	// A number of the class's own (leqno) stands in a cell behind the formula and is moved: its row leaves the same room, and so do the others.
	widths.numberBefore = before || widths.number > 0 && p.doc.PageGeometry != nil && p.doc.PageGeometry.TagsLeft != nil && *p.doc.PageGeometry.TagsLeft
	widths.adjacent = node.Semantics.Environment != nil && strings.TrimSuffix(*node.Semantics.Environment, "*") == "alignat"
	return widths, *node.Semantics.Entity, true
}

// numberBeside is the room the page keeps for a number that is a text behind the formula, 5rem less the space of a cell.
const numberBeside = 4200

// numberPrinted is about how wide such a number is, "(12)".
const numberPrinted = 1700

// numberText is an equation's number, or its name, in print.
var numberText = regexp.MustCompile(`^\S{1,12}$`)

// formulaAndNumber is the formula of a display that holds nothing else but perhaps one text, its number: behind it, or before
// it where the class sets numbers at the left (papers2/0257).
func (p *Paper) formulaAndNumber(content []*paperdoc.Span) (formula *string, before, beside bool) {
	content = withoutNoteCalls(p.contentWithoutFormulaPictures(content))
	if p.labelApart(content) {
		content = content[:1]
	}
	if len(content) == 2 && content[0].Type == "text" && content[0].Text != nil && !content[1].LineBreak &&
		numberText.MatchString(strings.TrimSpace(*content[0].Text)) {
		before, content = true, content[1:]
	}
	if len(content) == 0 || len(content) > 2 || content[0].Node == nil {
		return nil, false, false
	}
	beside = len(content) == 2
	if beside && (content[1].Type != "text" || content[1].LineBreak) {
		return nil, false, false
	}
	return p.node(*content[0].Node).MathML, before, beside
}

// widthsOfRow are the widths of a formula that is one table with the columns of an align or eqnarray in every row: a number
// or none, then a right column, perhaps a centred one, and a left one, or
// several groups of a right and a left column.
func widthsOfRow(formula *pagetree.Node) (widths rowWidths, ok bool) {
	table := formula
	for table.Name != "mtable" {
		inner := mathwidth.Elements(table)
		if len(inner) != 1 && (table.Name != "semantics" || len(inner) == 0) {
			return widths, false
		}
		table = inner[0]
	}
	rows := mathwidth.Elements(table)
	for _, row := range rows {
		cells, columns := widthsOfCells(row)
		groups := strings.Count(columns, "right left ")
		if columns != "right center left " && (groups == 0 || 2*groups > maxColumns || columns != strings.Repeat("right left ", groups)) {
			return widths, false
		}
		widths = widths.widest(cells)
	}
	widths.beside = 800
	if spacing, spaced := table.Attr("columnspacing"); spaced {
		if space, err := strconv.ParseFloat(strings.TrimSuffix(spacing, "em"), 64); err == nil {
			widths.beside = int(1000 * space)
		}
	}
	return widths, len(rows) > 0
}

// widthsOfCells are the widths of a row's cells and the alignments of those that hold no number.
func widthsOfCells(row *pagetree.Node) (widths rowWidths, columns string) {
	var columnsSb119 strings.Builder
	beyond, column := 0, 0
	for _, cell := range mathwidth.Elements(row) {
		align, _ := cell.Attr("columnalign")
		if intent, _ := cell.Attr("intent"); intent == ":equation-label" {
			widths.number = mathwidth.Cell(cell)
			continue
		}
		columnsSb119.WriteString(align + " ")
		// The middle cell of an eqnarray may be empty: its third column is no second group.
		if column++; column > 2 && !strings.Contains(columnsSb119.String(), "center") {
			if column <= maxColumns {
				widths.further[column-3], widths.columns = mathwidth.Cell(cell), column
			}
			continue
		}
		switch align {
		case "right":
			// What prints beyond the column (\lefteqn) runs over those after it.
			widths.left = mathwidth.Declared(cell)
			beyond = mathwidth.Cell(cell) - widths.left
		case "center":
			widths.centred = true
			// A relation alone in its cell has no space beside it. An author may write the whole right side here (papers6/0604).
			widths.relation = mathwidth.Text(cell.TextContent())
			if utf8.RuneCountInString(strings.TrimSpace(cell.TextContent())) > 2 {
				widths.relation = mathwidth.Cell(cell)
			}
		case "left":
			widths.right = mathwidth.Cell(cell)
		}
	}
	columns += columnsSb119.String()
	widths.right = max(widths.right, beyond-widths.relation)
	return widths, columns
}

// alignedRowMark is the mark of a display that is a row of an equation, with its place in a consecutive run and the widths
// its columns are computed from.
func (p *Paper) alignedRowMark(identifier string, node *paperdoc.Node) string {
	if node.Type != "display_math" {
		return ""
	}
	row := ""
	if side := p.displayRowSides()[identifier]; side != "" {
		row = ` data-display-row="` + side + `"`
	}
	if p.labelApart(p.contentWithoutFormulaPictures(node.Content)) {
		row += ` data-label-apart`
	}
	if p.labelLine(node) {
		row += ` data-label-line`
	}
	widths, ok := p.alignedRows()[identifier]
	row += p.notedMark(node.Content, ok)
	if !ok {
		return row
	}
	em := func(width int) string { return strconv.FormatFloat(float64(width)/1000, 'f', -1, 64) + "em" }
	left := safe(widths.left) + alignedSlack
	// The space beside the cells is 0.4em a side, but none stands at the alignment point of an align.
	columns := left + widths.right + 800
	style := "--left:" + em(left) + ";--row:"
	if widths.centred {
		style = "--left:" + em(left) + ";--relation:" + em(widths.relation) + ";--row:"
		columns += widths.relation + 2*widths.beside
	}
	number := 0
	if widths.number > 0 {
		number = widths.number + 800
	}
	style += em(columns) + ";--number:" + em(number)
	if widths.numberBefore {
		style += ";--before:5rem"
	}
	if widths.columns > 2 {
		style = widths.groups(left, p.printedLines(), em) + ";--number:" + em(number)
	}
	mark := ` data-aligned-row`
	if widths.columns > 2 {
		mark += `="groups"`
	}
	return row + mark + ` style="` + style + `"`
}

// displayRowSides marks consecutive display_math blocks of one entity ("first", "middle", "last") so the stylesheet
// spaces them as rows of one display. \intertext paragraphs and other entities break the run.
func (p *Paper) displayRowSides() map[string]string {
	if p.displayRows != nil {
		return p.displayRows
	}
	p.displayRows = map[string]string{}
	for _, parent := range p.doc.Nodes {
		if parent != nil && len(parent.Children) >= 2 {
			p.markDisplayRuns(parent.Children)
		}
	}
	return p.displayRows
}

func (p *Paper) markDisplayRuns(children []string) {
	for start := 0; start < len(children); {
		entity, ok := p.displayEntity(children[start])
		if !ok {
			start++
			continue
		}
		end := start + 1
		for end < len(children) {
			next, same := p.displayEntity(children[end])
			if !same || next != entity {
				break
			}
			end++
		}
		if end-start >= 2 {
			for index := start; index < end; index++ {
				p.displayRows[children[index]] = "middle"
			}
			p.displayRows[children[start]], p.displayRows[children[end-1]] = "first", "last"
		}
		start = end
	}
}

func (p *Paper) displayEntity(identifier string) (int64, bool) {
	node := p.doc.Nodes[identifier]
	if node == nil || node.Type != "display_math" || node.Semantics == nil || node.Semantics.Entity == nil {
		return 0, false
	}
	return *node.Semantics.Entity, true
}

// rowGapCSS overrides --row-gap (floor 0.35em per touching side, keeping tall rows apart and MathML ink clear of the
// scroller) when page_geometry.baseline_skip_sp plus \jot (3pt) exceeds the 1.2em row strut by more than 0.7em.
func rowGapCSS(doc *paperdoc.Document) string {
	if doc == nil || doc.PageGeometry == nil || doc.PageGeometry.BaselineSkipSP == nil || doc.PageGeometry.NormalSizeSP == nil {
		return ""
	}
	size := float64(*doc.PageGeometry.NormalSizeSP)
	if size <= 0 {
		return ""
	}
	gap := min((float64(*doc.PageGeometry.BaselineSkipSP+3*65536)/size-1.2)/2, 2.0)
	if gap <= 0.35 {
		return ""
	}
	return ":root { --row-gap: " + strconv.FormatFloat(gap, 'f', 3, 64) + "em; }\n"
}

// safe is an estimated width with a reserve of a seventh.
func safe(width int) int { return width * 8 / 7 }

// filled is what the columns of several groups take of the line, with the space beside their cells.
func (w rowWidths) filled() int {
	filled := safe(w.left) + alignedSlack + safe(w.right) + 400*w.columns
	for _, width := range w.further {
		filled += safe(width)
	}
	return filled
}

// groupsFit is whether the line holds the columns of several groups and the number. A wider alignment stays as the browser sets it: with
// widths of its own it would run beyond the line (papers4/0974).
func (w rowWidths) groupsFit() bool {
	return w.filled()+leastGap*(w.columns/2-1)+w.number+800 <= pageWidth*1000
}

// groups are the places of the columns of several groups. TeX gives the margins and the gaps between the groups equal parts of what
// the columns leave of the line, but none in an alignat, where a reserve would be seen as one. The line is the printed one: shares of the
// page's wider line drew what belongs together far apart, "max r      s.t." (papers2/0233). The last column has no width: it takes the rest
// of the line.
func (w rowWidths) groups(left int, lines []int, em func(int) string) string {
	columns := append([]int{w.left, w.right}, w.further[:w.columns-2]...)
	filled := w.filled()
	gap := max(leastGap, (pageWidth*1000-filled)/(w.columns/2+1))
	printed, known := w.printedGap(lines)
	var style strings.Builder
	row := filled
	style.WriteString("--left:" + em(left))
	for index := 1; index < w.columns-1; index++ {
		width := safe(columns[index])
		if w.adjacent {
			width = columns[index]
		}
		style.WriteString(";--least" + strconv.Itoa(index+1) + ":" + em(width))
		if index%2 == 1 && !w.adjacent {
			wide := width + gap
			if reserve := safe(columns[index+1]) - columns[index+1]; known {
				// The reserves of the two columns lie in the gap, and the space beside their cells.
				wide = max(width+leastGap, min(wide, columns[index]+printed-reserve-800))
			}
			row, width = row+wide-width, wide
		}
		style.WriteString(";--column" + strconv.Itoa(index+1) + ":" + em(width))
	}
	if w.adjacent {
		return style.String() + ";--between:0em;--row:" + em(filled)
	}
	return style.String() + ";--row:" + em(row)
}

// printedGap is the gap between two groups in print, by the first of the lines that holds the columns. A number wider than half the margin
// takes its width from the line first (amsmath's \x@calc@shift@rc).
func (w rowWidths) printedGap(lines []int) (int, bool) {
	filled := w.left + w.right
	for _, width := range w.further {
		filled += width
	}
	number := w.number
	if number == numberBeside {
		number = numberPrinted
	}
	for _, line := range lines {
		gap := (line - filled) / (w.columns/2 + 1)
		if gap < 2*number {
			gap = (line - filled - number) / (w.columns/2 + 1)
		}
		if gap >= leastGap {
			return gap, true
		}
	}
	return 0, false
}

// printedLines are the widths of the printed lines, in thousandths of the text size: a column's and the whole page's.
func (p *Paper) printedLines() []int {
	if p.doc == nil || p.doc.PageGeometry == nil || p.doc.PageGeometry.NormalSizeSP == nil || *p.doc.PageGeometry.NormalSizeSP <= 0 {
		return nil
	}
	g := p.doc.PageGeometry
	var lines []int
	for _, width := range []*int64{g.ColumnWidthSP, g.TextWidthSP} {
		if width != nil && *width > 0 {
			lines = append(lines, int(*width*1000/(*g.NormalSizeSP)))
		}
	}
	return lines
}

// alignedCSS places the rows. An equation is centred by its columns alone, its number beside it, and moves to the left
// where the line would not hold both, as in TeX. The elements around a table that spans the line take the line too: they
// have the width of their content otherwise, and the number stood beside the formula, not at the margin. Every table takes
// the rest of its line, or the browser would centre it there once more. Where a number stands before a row, it has the first
// 5rem of the line, and every row of the equation leaves them free; the formula beside the number starts that much further.
// The box of a row reaches a little into its neighbours: it cut the limits of a sum in a row close to the next (books/0003).
var alignedCSS = `math[display="block"] > semantics:has(> mrow > mtable[style*="width:100%"]), math[display="block"] > semantics > mrow:has(> mtable[style*="width:100%"]) { display: block; width: 100%; }
[data-aligned-row] math[display="block"] > semantics:has(> mrow > mtable), [data-aligned-row] math[display="block"] > semantics > mrow:has(> mtable), [data-aligned-row] math[display="block"] > mrow:has(> mtable) { display: block; width: 100%; }
[data-aligned-row] { --beside: 0rem; --shift: 0rem; --at: calc(max(var(--before, 0rem), min(calc(50% + var(--beside) / 2 - var(--row) / 2), calc(100% + var(--beside) - var(--row) - var(--number)))) - var(--shift)); }
[data-aligned-row]:has(> [data-kind="text"]) { --beside: 5rem; }
[data-aligned-row]:has(> [data-kind="text"]:first-child) { --shift: 5rem; }
[data-aligned-row] > [data-kind="text"] { min-width: 5rem; }
[data-display-row="first"], [data-display-row="middle"] { margin-bottom: -.7em; padding-bottom: calc(var(--row-gap, .35em) + .5em); }
[data-display-row="middle"], [data-display-row="last"] { margin-top: 0; padding-top: calc(var(--row-gap, .35em) + .2em); }
` + rowTables("") + ` { margin-inline-start: var(--at) !important; width: calc(100% - var(--at)) !important; }
` + rowTables(" > mtr > mtd:first-child") + ` { width: var(--left); min-width: var(--left); }
` + rowTables(` > mtr > mtd[columnalign="center"]`) + ` { width: var(--relation); min-width: var(--relation); }
` + furtherColumns() + `mtable[style*="width:100%"] > mtr > mtd[intent=":equation-label"], mtable[style*="width:100%"] > mtr > mtd[data-intent=":equation-label"] { width: 1px; }
mtd[intent=":equation-label"]:last-child, mtd[data-intent=":equation-label"]:last-child { padding-inline-end: 0 !important; }
mtd[intent=":equation-label"]:first-child, mtd[data-intent=":equation-label"]:first-child { padding-inline-start: 0 !important; }
mtable[class^="align"] > mtr > mtd[columnalign="right"] { padding-inline-end: 0; }
mtable[class^="align"] > mtr > mtd[columnalign="right"] + mtd[columnalign="left"] { padding-inline-start: 0; }
` + rowGroups(`[columnalign="left"]:nth-child(even)`) + ` { padding-inline-end: var(--between, .4em); }
` + rowGroups(`[columnalign="right"]:nth-child(odd)`) + ` { padding-inline-start: var(--between, .4em); }
`

// rowTables selects the table of a row, or what the rest of the selector names of it, and no table inside a cell. (An EPUB's
// style sheet may not hold :is.)
func rowTables(rest string) string {
	return "[data-aligned-row] math > mtable" + rest + ", [data-aligned-row] math > mrow > mtable" + rest +
		", [data-aligned-row] math > semantics > mrow > mtable" + rest
}

// rowGroups selects cells of an alignment of several groups.
func rowGroups(cell string) string {
	return strings.ReplaceAll(rowTables(" > mtr > mtd"+cell), "[data-aligned-row]", `[data-aligned-row="groups"]`)
}

// furtherColumns are the rules for the columns between the first and the last of an alignment of several groups. The cell of the number
// keeps its own rule. A line narrower than the page's keeps the natural widths: fixed ones would only run further beyond it.
func furtherColumns() string {
	var rules strings.Builder
	rules.WriteString("@media (max-width: 51.99rem) { " + rowGroups(":first-child") + " { width: auto; min-width: 0; } }\n@media (min-width: 52rem) {\n")
	for column := 2; column < maxColumns; column++ {
		number := strconv.Itoa(column)
		rules.WriteString(rowGroups(":nth-child("+number+"):not([intent])") + " { width: var(--column" + number + "); min-width: var(--least" + number + "); }\n")
	}
	return rules.String() + "}\n"
}

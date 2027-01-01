package tables

import (
	"math"
	"slices"
)

// slackLine is a printed line of a paragraph cell that does not fill its cell: the room on its left and its right, and the width of its ink.
type slackLine struct{ left, right, width float64 }

// markCentredParagraphs sets the alignment of the cells of a p, m or b column that TeX set in the middle of their lines or at the right:
// >{\centering\arraybackslash}p{2.2cm} and its kin have the letter of a paragraph, and the page set them at the left (papers4/1024). All
// lines of the column that show it must agree, two of them of different width: what one line alone shows may be chance.
func (e *rich) markCentredParagraphs(table any, rows []*NativeRow, cells []*GridCell) {
	columns := map[int64][]*GridCell{}
	for _, cell := range cells {
		if cell.Alignment == "l" && cell.Colspan == 1 && cell.Rowspan == 1 && e.paragraphCell(cell.SourceCell) {
			columns[cell.Column] = append(columns[cell.Column], cell)
		}
	}
	if len(columns) == 0 {
		return
	}
	boxes, noalign, glyphs := cellBoxes(rows), noalignCellSet(rows), e.glyphsByCell(table)
	for _, members := range columns {
		var lines []slackLine
		for _, cell := range members {
			if box := boxes[key(cell.SourceCell)]; box != nil && !noalign[key(cell.SourceCell)] {
				lines = append(lines, slackLines(inkLines(glyphs[key(cell.SourceCell)]), box, number(cell.PaddingSP))...)
			}
		}
		alignment := paragraphColumn(lines, number(members[0].PaddingSP))
		for _, cell := range members {
			if alignment != "" && len(cell.Lists) == 0 {
				cell.Alignment = alignment
			}
		}
	}
}

// slackLines are the lines that end short of their cell; a line that stands out of it tells nothing.
func slackLines(lines []lineInk, box []float64, padding float64) []slackLine {
	var found []slackLine
	for _, line := range lines {
		left, right := line.left-box[0], box[1]-line.right
		if min(left, right) >= -alignTolerance && left+right > 2*padding+alignSlack {
			found = append(found, slackLine{left, right, line.right - line.left})
		}
	}
	return found
}

// paragraphColumn is the alignment the lines of a column show, "" for the left one or none. In the middle, the room on the left is as much more or
// less than that on the right in every line: a double rule takes some of it on one side (papers4/1086), an @{} beside the first or the last column
// all of its padding. Lines at one edge differ in it by as much as in width, which is more than the two points allowed here.
func paragraphColumn(lines []slackLine, padding float64) string {
	if !unequalWidths(lines) {
		if len(lines) > 1 && !slices.ContainsFunc(lines, func(line slackLine) bool {
			return line.right > padding+alignTolerance || line.left <= 2*padding+alignSlack
		}) {
			return "r" // marks of one width at the right edge of a column much wider than they are
		}
		if len(lines) > 2 && !slices.ContainsFunc(lines, func(line slackLine) bool { return math.Abs(line.left-line.right) > alignTolerance }) {
			return "c" // a column of ticks under a heading wider than it (papers5/1187)
		}
		return ""
	}
	least, most, right := math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, line := range lines {
		least, most = min(least, line.left-line.right), max(most, line.left-line.right)
		right = max(right, line.right)
	}
	switch {
	case most-least <= 2*alignTolerance && max(-least, most) <= 2*padding+alignTolerance:
		return "c"
	case right <= padding+alignTolerance:
		return "r"
	}
	return ""
}

// unequalWidths is whether two lines differ in width by more than two points.
func unequalWidths(lines []slackLine) bool {
	least, most := math.Inf(1), math.Inf(-1)
	for _, line := range lines {
		least, most = min(least, line.width), max(most, line.width)
	}
	return most-least > 2*alignTolerance
}

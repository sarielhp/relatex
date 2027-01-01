package mathexport

import (
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/mathml"
)

// lineBorder is a line of an array as TeX draws it, and doubleBorder two of them with \doublerulesep between: on a plain screen a pixel, two
// pixels of room and a pixel. A border of CSS's own is there in print and in high contrast too, where a drawn background is not.
const (
	lineBorder   = "0.4pt solid"
	dashedBorder = "0.4pt dashed"
	doubleBorder = "3pt double"
	// doubleRoom is how high a double border is, in em of the page's letters of 12pt.
	doubleRoom = 0.25
)

// frameRoom keeps the first and the last column off a frame: Firefox gives the outer sides of a table no room.
const frameRoom = "0.4em"

// tableLines are the lines of a table: the | and \hline of an array.
func tableLines(table *Node) mathml.TableLines {
	rows := table.Elements()
	columns := 0
	for _, row := range rows {
		columns = max(columns, len(row.Elements()))
	}
	return mathml.TableLinesOf(table.Get("rowlines"), table.Get("columnlines"), table.Get("frame"), len(rows), columns)
}

// tableBorders draws the lines of a table as borders of its cells, for the browsers that do not draw MathML's own.
func tableBorders(table *Node) {
	lines := tableLines(table)
	unspokenLines(table)
	if !lines.Any() {
		return
	}
	appendStyle(table, "border-spacing:0")
	rows := table.Elements()
	for index, row := range rows {
		cells := row.Elements()
		for column, cell := range cells {
			appendStyle(cell, borderStyle(lines.Across, lines.AcrossDashed, index, len(rows), "border-top", "border-bottom")+
				borderStyle(lines.Down, lines.DownDashed, column, len(cells), "border-inline-start", "border-inline-end")+
				roomStyle(lines.Down, column, len(cells)))
		}
	}
}

// unspokenLines takes MathML's own lines off a table that a screen reader reads, and reports whether it had any. One line
// between two columns stays, as in (A|b): MathCAT says "augmented matrix" and "separator" for it. It would say "separator"
// after every cell of a table ruled throughout; the document keeps those lines.
func unspokenLines(table *Node) bool {
	if tableLines(table).Divides() {
		return onlyMathMLLines(table)
	}
	had := false
	for _, name := range supportLines {
		had = had || table.Has(name)
		table.RemoveAttribute(name)
	}
	return had
}

// onlyMathMLLines writes a double line between two columns as the one line MathML has for it, and reports whether there was one.
func onlyMathMLLines(table *Node) bool {
	lines := table.Get("columnlines")
	if !strings.Contains(lines, mathml.DoubleLine) {
		return false
	}
	table.SetAttribute("columnlines", strings.ReplaceAll(lines, mathml.DoubleLine, "solid"))
	return true
}

// borderStyle is a cell's borders on two opposite sides: every cell has the line before it, the last one the line after
// it too. A browser that draws columnlines sets the border before a cell, so the line is there once.
func borderStyle(lines, dashed []int, index, count int, before, after string) string {
	style := borderAt(lines, dashed, index, before)
	if index == count-1 {
		style += borderAt(lines, dashed, count, after)
	}
	return style
}

func borderAt(lines, dashed []int, place int, side string) string {
	switch {
	case isDouble(lines, place):
		return side + ":" + doubleBorder + ";"
	case slices.Contains(dashed, place):
		return side + ":" + dashedBorder + ";"
	case slices.Contains(lines, place):
		return side + ":" + lineBorder + ";"
	}
	return ""
}

func isDouble(lines []int, place int) bool {
	at := slices.Index(lines, place)
	return at >= 0 && at+1 < len(lines) && lines[at+1] == place
}

// roomStyle is the room of an outer cell beside the frame.
func roomStyle(lines []int, index, count int) string {
	style := ""
	if index == 0 && slices.Contains(lines, 0) {
		style = "padding-inline-start:" + frameRoom + ";"
	}
	if index == count-1 && slices.Contains(lines, count) {
		style += "padding-inline-end:" + frameRoom
	}
	return style
}

// texLines writes the lines of a table into an array's column letters and before its rows.
func texLines(lines mathml.TableLines, columns, rows []string) (string, string) {
	letters := append([]string{""}, columns...)
	for _, line := range lines.Down {
		letters[line] += "|"
	}
	written := make([]string, len(rows)+1)
	copy(written, rows)
	for _, line := range lines.Across {
		written[line] = "\\hline " + written[line]
	}
	body := strings.Join(written[:len(rows)], " \\\\ ")
	if last := strings.TrimSpace(written[len(rows)]); last != "" {
		body += " \\\\ " + last
	}
	return strings.Join(letters, ""), body
}

// typstNumbers is a Typst array of numbers.
func typstNumbers(numbers []int) string {
	var builder strings.Builder
	for _, number := range numbers {
		builder.WriteString(strconv.Itoa(number) + ",")
	}
	return "(" + builder.String() + ")"
}

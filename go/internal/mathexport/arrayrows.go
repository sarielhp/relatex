package mathexport

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/mathml"
)

// The rows of an array on the page. A browser makes a row as tall as its ink and pads every cell, so that rows of fractions
// stand further apart than TeX printed them and rows of letters closer. The page takes the padding away and gives
// each row the room it has in print, as a strut; a row that needs more in the reader's font still grows.

// ArrayRowCSS takes away the browser's own distance between the rows.
const ArrayRowCSS = "mtd{padding-top:0;padding-bottom:0}"

// The room of a row whose place was not read is LaTeX's: lines 1.2 font sizes apart, and 0.3 more between the rows of a
// display (\jot).
var (
	plainRow   = mathml.ArrayRow{Height: "0.84em", Depth: "0.36em"}
	displayRow = mathml.ArrayRow{Height: "0.84em", Depth: "0.66em"}
)

// SetArrayRows gives the rows of a formula's arrays the rooms the document records. They are kept beside the elements, as the
// colours are (SetInks), and become struts at the end of the page's projection (roomForRows).
func SetArrayRows(root *Node, rows []mathml.ArrayRow) {
	if len(rows) == 0 {
		return
	}
	rooms := map[string]mathml.ArrayRow{}
	for _, row := range rows {
		rooms[row.Path] = row
	}
	eachPath(root, func(node *Node, path string) {
		if room, ok := rooms[path]; ok {
			node.room = &room
		}
	})
}

// roomForRows writes the rooms of the rows of a projected formula. An author's own distance (rowspacing) stays.
func roomForRows(root *Node) {
	for _, table := range root.Descendants() {
		if table.Name != "mtable" {
			continue
		}
		rows := table.Elements()
		if !table.Has("rowlines") {
			joinBlankRows(rows)
		}
		for _, row := range rows {
			room := rowRoom(table, row, len(rows))
			if room == nil {
				continue
			}
			if room.Close {
				appendStyle(row.Elements()[0], "padding-inline:0")
			}
			if line := rowLine(row); line != nil {
				strut := &Node{Name: "mspace", Parent: line}
				strut.SetAttribute("width", "0pt")
				strut.SetAttribute("height", belowLines(row, room.Height))
				strut.SetAttribute("depth", room.Depth)
				line.setElements(append([]*Node{strut}, line.Elements()...))
			}
		}
	}
}

// joinBlankRows gives the room of a row with nothing in it but space to the row below. The row that states the width of a multlined lies
// between its lines, and a fraction under it reaches into its room in print (papers6/1455).
func joinBlankRows(rows []*Node) {
	for at, row := range rows {
		if at+1 == len(rows) || row.room == nil || rows[at+1].room == nil || !blankRow(row) || ruledBetween(row, rows[at+1]) {
			continue
		}
		above, first := ems(row.room.Height, row.room.Depth)
		below, second := ems(rows[at+1].room.Height)
		if !first || !second {
			continue
		}
		row.room = &mathml.ArrayRow{Path: row.room.Path, Height: "0em", Depth: "0em", Close: row.room.Close}
		next := *rows[at+1].room
		next.Height = fmt.Sprintf("%.4fem", above+below)
		rows[at+1].room = &next
	}
}

// blankRow reports a row whose cells hold nothing but spaces that are not drawn.
func blankRow(row *Node) bool {
	for _, node := range row.Descendants() {
		switch node.Name {
		case "mtd", "mrow", "mstyle":
		case "mspace":
			if node.Has("mathbackground") {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// ruledBetween reports a line between two rows, which marks where the upper one ends. A line above the upper row stays where it is when
// that row gives its room away, and so do lines at its sides (papers3/0697); a double one has its room taken from its own row (belowLines).
func ruledBetween(upper, lower *Node) bool {
	styled := func(row *Node, line string) bool {
		return slices.ContainsFunc(row.Elements(), func(cell *Node) bool { return strings.Contains(cell.Get("style"), line) })
	}
	return styled(upper, "border-bottom") || styled(upper, "border-top:"+doubleBorder) || styled(lower, "border-top")
}

// ems is the sum of lengths in em.
func ems(lengths ...string) (sum float64, ok bool) {
	for _, length := range lengths {
		em, err := strconv.ParseFloat(strings.TrimSuffix(length, "em"), 64)
		if err != nil {
			return 0, false
		}
		sum += em
	}
	return sum, true
}

// rowRoom is the room of a row of a table of so many rows: the one the document records, else LaTeX's; nil where the author's distance stays.
func rowRoom(table, row *Node, rows int) *mathml.ArrayRow {
	switch {
	case row.room != nil:
		return row.room
	case table.Has("rowspacing"):
		return nil
	case rows > 1 && isDisplayTable(table.Get("class")):
		return &displayRow
	}
	return &plainRow
}

// belowLines is the height of a row, which in print holds the room of a double line above it: on the page the border is that room.
func belowLines(row *Node, height string) string {
	cells, printed := row.Elements(), strings.TrimSuffix(height, "em")
	if len(cells) == 0 || !strings.Contains(cells[0].Get("style"), "border-top:"+doubleBorder) {
		return height
	}
	em, err := strconv.ParseFloat(printed, 64)
	if err != nil {
		return height
	}
	return fmt.Sprintf("%.4fem", max(em-doubleRoom, 0))
}

// rowLine is the element whose content stands on a row's line, in the size of the row's letters: the innermost row or style
// that is all of a cell. The first cell with something in it says it, and that of an equation number only for want of another.
func rowLine(row *Node) *Node {
	var found *Node
	for _, cell := range row.Elements() {
		if found == nil || holdsNumber(found) || isEmpty(found) && !holdsNumber(cell) {
			found = cell
		}
	}
	for found != nil {
		parts := found.Elements()
		if len(parts) != 1 || parts[0].Name != "mrow" && parts[0].Name != "mstyle" || holdsOwnFences(parts[0]) {
			break
		}
		found = parts[0]
	}
	return found
}

// holdsOwnFences reports whether a row has a meaning or fences of its own, which would grow with the room of the array's row.
func holdsOwnFences(row *Node) bool {
	parts := row.Elements()
	return row.Has("intent") || len(parts) > 0 && parts[0].Name == "mo" && parts[0].Get("fence") == "true"
}

func isDisplayTable(class string) bool {
	return strings.HasPrefix(class, "align") || strings.HasPrefix(class, "gather") ||
		strings.HasPrefix(class, "eqnarray") || strings.HasPrefix(class, "multline")
}

func holdsNumber(cell *Node) bool { return cell.Get("intent") == ":equation-label" }

func isEmpty(cell *Node) bool { return strings.TrimSpace(strings.Join(textsOf(cell), "")) == "" }

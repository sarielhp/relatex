package mathexport

import (
	"slices"
	"strconv"
	"strings"
)

// amsmath sets \overrightarrow and its kin as a table of two rows: the part in one, centred, and the arrow at the left end of
// the other, a shaft it repeats to the width of the part and a head pulled back over it. The document records the shaft once.
// Drawn as a table the part stood below the line of the formula under a short arrow, and speech read "minus, right arrow". Here it
// is an arrow over or under the part, as \vec is, which the browser stretches.

// stretchedArrows are the arrows by the signs of their row; \leftrightarrowfill@ is recorded as one text.
var stretchedArrows = map[string]string{"−→": "→", "←−": "←", "←−→": "↔"}

// stretchedNames are the names of these arrows in the alternative text, by the element they are in; → over a part is a vector's.
var stretchedNames = map[string]string{"mover←": "left-arrow-over", "mover↔": "left-right-arrow-over", "munder→": "right-arrow-under",
	"munder←": "left-arrow-under", "munder↔": "left-right-arrow-under"}

// leastPull is the smallest space back of a head over its shaft, in em: amsmath takes 7 mu from both, 0.78 em.
const leastPull = 0.7

// arrowUnder tells whether a sign under a part is an arrow as wide as the part, as amsmath's \varprojlim has one: it is as large as the
// part, not of the size of an index. The arrow to the right is one of the accents.
func arrowUnder(text string, sign *Node) bool {
	return (text == "←" || text == "↔") && sign.Get("stretchy") == "true"
}

// joinArrows writes the arrows a formula sets of several signs as one sign each; it reports whether there was one.
func joinArrows(root *Node) bool {
	stretched := false
	for _, table := range append([]*Node{root}, root.Descendants()...) {
		if table.Name == "mtable" && !table.Has("class") {
			stretched = joinStackedTable(table) || stretchArrow(table) || stretched
		} else {
			stretched = joinStackedBoxes(table) || stretched
		}
	}
	stretched = joinBarredH(root) || stretched
	stretched = joinLabelledArrows(root) || stretched
	stretched = joinLongArrows(root) || stretched
	lowerLabels(root)
	return stretched
}

// StretchedArrows writes the arrows over and under parts of a formula alone, and those and the equals signs TeX draws at a length of their
// own (drawnsigns.go), and joins the two signs of a long arrow (longarrows.go), for a writer that reads the document's formulas itself.
func StretchedArrows(source string) string {
	arrows := strings.ContainsAny(source, "←→") && (strings.Contains(source, "<mtable") || strings.Contains(source, "<mpadded"))
	long := strings.ContainsAny(source, "←→⇐⇒") && strings.Contains(source, `width="-`)
	if !arrows && !long && !strings.Contains(source, "mathbackground") {
		return source
	}
	root := parseRaw(source)
	stretched := false
	for _, node := range root.Descendants() {
		if node.Name == "mtable" && !node.Has("class") {
			stretched = stretchArrow(node) || stretched
		}
	}
	drawn, equals, joined := drawArrows(root), drawEquals(root), joinLongArrows(root)
	if !stretched && !drawn && !equals && !joined {
		return source
	}
	return root.String()
}

func stretchArrow(table *Node) bool {
	upper, lower := onlyCell(table, 0), onlyCell(table, 1)
	if upper == nil || lower == nil || len(table.Elements()) != 2 {
		return false
	}
	name, accent, part, arrow := "mover", "accent", lower, arrowRow(table, upper)
	if arrow == nil {
		name, accent, part, arrow = "munder", "accentunder", upper, arrowRow(table, lower)
	}
	if arrow == nil || len(part.Elements()) == 0 || columnAlign(table, part) != "center" {
		return false
	}
	base := part.Elements()[0]
	if len(part.Elements()) > 1 {
		base = &Node{Name: "mrow"}
		base.setElements(part.Elements())
	}
	table.Name = name
	table.Attrs = slices.DeleteFunc(table.Attrs, func(attribute *Attr) bool { return attribute.Expanded() == "columnalign" })
	table.SetAttribute(accent, "true")
	table.setElements([]*Node{base, arrow})
	return true
}

// arrowRow is the arrow that is all of a cell at the left end of the table's column; nil for any other cell.
func arrowRow(table, cell *Node) *Node {
	if columnAlign(table, cell) != "left" {
		return nil
	}
	var signs []*Node
	pull := 0.0
	row := cell
	for len(row.Elements()) == 1 && slices.Contains([]string{"mtd", "mrow", "mstyle"}, row.Name) {
		row = row.Elements()[0]
	}
	elements := row.Elements()
	if row.Name == "mo" {
		elements = []*Node{row}
	}
	for _, element := range elements {
		if element.Name == "mspace" {
			width, err := strconv.ParseFloat(strings.TrimSuffix(element.Get("width"), "em"), 64)
			if err != nil || width >= 0 {
				return nil
			}
			pull -= width
			continue
		}
		sign := soleOperator(element)
		if sign == nil {
			return nil
		}
		signs = append(signs, sign)
	}
	var text strings.Builder
	for _, sign := range signs {
		text.WriteString(tokenString(sign))
		if sign.Get("mathcolor") != signs[0].Get("mathcolor") {
			return nil
		}
	}
	sign := stretchedArrows[text.String()]
	if sign == "" || len(signs) == 2 && pull < leastPull || len(signs) > 2 {
		return nil
	}
	arrow := signs[0].Clone()
	arrow.SetText(sign)
	arrow.Attrs = slices.DeleteFunc(arrow.Attrs, func(attribute *Attr) bool { return strings.HasSuffix(attribute.Expanded(), "space") })
	arrow.SetAttribute("stretchy", "true")
	return arrow
}

// columnAlign is the alignment of a cell: its own, or the table's.
func columnAlign(table, cell *Node) string {
	if own := cell.Get("columnalign"); own != "" {
		return own
	}
	return table.Get("columnalign")
}

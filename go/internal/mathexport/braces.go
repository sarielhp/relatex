package mathexport

import "slices"

// A brace over or under a part of a formula is a table in the collector's MathML, as TeX sets it: the part in one row and the
// brace, a sign of one letter's width, in the other. On the page it is a mark on the part, which the browser stretches over all
// of it, and the part stands on the line of the formula.

// MarkCSS lets the browser paint all of a stretched mark, a brace or a line. Its box keeps the width of the plain sign, and Chromium paints the
// sign only in those tiles of the screen that the box reaches; a shadow without a colour reaches as far as any mark.
const MarkCSS = "munder>mo[stretchy='true'],mover>mo[stretchy='true']{box-shadow:0 0 0 60em transparent}" + wideAccentCSS

// markBraces writes such tables of a projected formula as munder and mover.
func markBraces(root *Node) {
	for _, table := range root.Descendants() {
		if table.Name == "mtable" && !table.Has("class") {
			markBrace(table)
		}
	}
}

func markBrace(table *Node) {
	upper, lower := onlyCell(table, 0), onlyCell(table, 1)
	if upper == nil || lower == nil || len(table.Elements()) != 2 {
		return
	}
	name, accent, part, brace := "munder", "accentunder", upper, loneBrace(lower, "⏟")
	if brace == nil {
		name, accent, part, brace = "mover", "accent", lower, loneBrace(upper, "⏞")
	}
	if brace == nil || len(part.Elements()) == 0 {
		return
	}
	kept := slices.DeleteFunc(table.Attrs, func(attribute *Attr) bool {
		return !slices.Contains([]string{"arg", "intent"}, attribute.Expanded())
	})
	content := part.Elements()
	base := content[0]
	if len(content) > 1 {
		base = &Node{Name: "mrow"}
		base.setElements(content)
	}
	table.Name, table.Attrs = name, kept
	table.SetAttribute(accent, "true")
	brace.SetAttribute("stretchy", "true")
	table.setElements([]*Node{base, brace})
}

func onlyCell(table *Node, row int) *Node {
	if rows := table.Elements(); row < len(rows) && len(rows[row].Elements()) == 1 {
		return rows[row].Elements()[0]
	}
	return nil
}

// loneBrace is the brace that is all of a cell.
func loneBrace(cell *Node, brace string) *Node {
	node := cell
	for len(node.Elements()) == 1 {
		node = node.Elements()[0]
	}
	if text, _ := node.TextValue(); node.Name != "mo" || text != brace {
		return nil
	}
	return node
}

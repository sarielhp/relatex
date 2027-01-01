package mathml

import (
	"slices"
	"strings"
)

// atomSpaces are the spaces TeX puts between a letter and an operator, a relation or a function name before it.
var atomSpaces = []string{"0.167em", "0.222em", "0.278em"}

// spaceBeforeAccents moves the space of a relation in front of the accent after it. An accent that TeX sets over an empty box (two
// accents over one letter; decision 114) is a box of its own before its letter, and the collector writes the space of the relation
// where the letter's atom begins: between the two, so that the accent stood left of its letter.
func spaceBeforeAccents(source string) string {
	if !strings.Contains(source, `</mover><mspace width="-`) {
		return source
	}
	roots, err := parse(source)
	if err != nil || len(roots) != 1 {
		return source
	}
	grouped := groupAccents(roots[0])
	if !moveAccentSpaces(roots[0]) && !grouped {
		return source
	}
	var builder strings.Builder
	writeNode(&builder, roots[0])
	return builder.String()
}

// accentRows are the elements whose children stand in a row.
var accentRows = []string{"math", "mrow", "mstyle", "mtd", "mpadded", "msqrt"}

// groupAccents puts an accent over an empty box and the way back in a row of their own, as LuaMML does unless a \mathchoice around them is
// taken apart (decision 220): the accents are named with their letter by that row.
func groupAccents(row *Node) bool {
	grouped := false
	for _, child := range row.Elements() {
		grouped = groupAccents(child) || grouped
	}
	if !slices.Contains(accentRows, row.Name) {
		return grouped
	}
	for index := 0; index < len(row.Children); index++ {
		stop := index + 1
		for stop < len(row.Children) && row.Children[stop].Name == "mspace" && strings.HasPrefix(row.Children[stop].Attr("width"), "-") {
			stop++
		}
		group := &Node{Name: "mrow", Children: slices.Clone(row.Children[index:stop])}
		if stop < len(row.Children) && accentAlone(group) {
			row.Children = slices.Replace(row.Children, index, stop, group)
			grouped = true
		}
	}
	return grouped
}

func moveAccentSpaces(row *Node) bool {
	moved := false
	for index := 0; index+2 < len(row.Children); index++ {
		space := row.Children[index+1]
		if space.Name == "mspace" && len(space.Attrs) == 1 && slices.Contains(atomSpaces, space.Attr("width")) && accentAlone(row.Children[index]) {
			row.Children[index], row.Children[index+1] = space, row.Children[index]
			moved = true
		}
	}
	for _, child := range row.Elements() {
		moved = moveAccentSpaces(child) || moved
	}
	return moved
}

// accentAlone is whether an element is an accent over an empty box and the way back to the start of that box.
func accentAlone(node *Node) bool {
	parts := node.Elements()
	if node.Name != "mrow" || len(parts) < 2 || parts[0].Name != "mover" {
		return false
	}
	width := 0.0
	for _, back := range parts[1:] {
		if back.Name != "mspace" || !strings.HasSuffix(back.Attr("width"), "pt") {
			return false
		}
		width += emLength(back.Attr("width"))
	}
	return width < 0 && emptyBase(parts[0])
}

// emptyBase is whether the innermost base of the accents holds space only.
func emptyBase(node *Node) bool {
	parts := node.Elements()
	switch node.Name {
	case "mspace":
		return true
	case "mover":
		return len(parts) == 2 && emptyBase(parts[0])
	case "mrow", "mstyle":
		return len(parts) > 0 && !slices.ContainsFunc(parts, func(part *Node) bool { return !emptyBase(part) })
	}
	return false
}

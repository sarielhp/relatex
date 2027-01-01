package mathml

import (
	"slices"
	"strings"
)

// statedSpaces keeps a browser from giving a space twice. TeX sets one space between two signs, and LuaMML states it on one of them: in
// ") \cong \bigoplus" on the bracket and on the sum. A sign it makes from pieces says nothing then, and a browser adds the space that
// the sign has by itself to the one stated beside it (papers3/0853).
func statedSpaces(source string) string {
	built := strings.ContainsAny(source, strings.Join(builtRelations, ""))
	if !strings.Contains(source, `<mo`) || !built && !strings.Contains(source, `pace="0.`) {
		return source
	}
	roots, err := parse(source)
	if err != nil || len(roots) != 1 {
		return source
	}
	shared := stateSpaces(roots[0])
	if !silentSpaces(roots[0]) && !shared {
		return source
	}
	var builder strings.Builder
	writeNode(&builder, roots[0])
	return builder.String()
}

func stateSpaces(row *Node) bool {
	changed := false
	parts := row.Elements()
	for _, part := range parts {
		changed = stateSpaces(part) || changed
	}
	if !slices.Contains(accentRows, row.Name) {
		return changed
	}
	for index := len(parts) - 2; index >= 0; index-- {
		before, after := edgeSign(parts[index], true), edgeSign(parts[index+1], false)
		if before == nil || after == nil {
			continue
		}
		if space := before.Attr("rspace"); after.Attr("lspace") == "" && stated(space) {
			if !endsInScripts(parts[index]) {
				space = "0"
			} else { // the page sets a bracket with scripts in a box, which keeps its space from standing behind them
				before.setSpace("rspace", "0")
			}
			after.setSpace("lspace", space)
			changed = true
		}
		if before.Attr("rspace") == "" && stated(after.Attr("lspace")) {
			before.setSpace("rspace", "0")
			changed = true
		}
	}
	return changed
}

// stated is whether a length is given and is not zero.
func stated(length string) bool { return length != "" && strings.Trim(length, "0.empt") != "" }

// edgeSign is the sign at the end of an element, or at its start: itself, the one its scripts or limits belong to, or that of the last or
// first part of a group.
func edgeSign(node *Node, end bool) *Node {
	parts := node.Elements()
	switch {
	case node.Name == "mo":
		return node
	case len(parts) == 0:
		return nil
	case scriptedSign(node):
		return edgeSign(parts[0], end)
	case node.Name == "mrow" || node.Name == "mstyle":
		if end {
			return edgeSign(parts[len(parts)-1], end)
		}
		return edgeSign(parts[0], end)
	}
	return nil
}

// endsInScripts is whether scripts stand between the sign at the end of an element and what follows it.
func endsInScripts(node *Node) bool {
	for node.Name == "mrow" || node.Name == "mstyle" {
		parts := node.Elements()
		node = parts[len(parts)-1]
	}
	return scriptedSign(node)
}

func scriptedSign(node *Node) bool {
	return slices.Contains([]string{"msub", "msup", "msubsup", "munder", "mover", "munderover"}, node.Name)
}

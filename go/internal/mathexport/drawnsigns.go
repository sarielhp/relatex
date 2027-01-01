package mathexport

import (
	"slices"
	"strings"
)

// DrawnLength is the attribute with the printed length, in points, of a sign that TeX draws as long as it needs it.
const DrawnLength = "data-relatex-length"

const (
	thickestRule = 1.0  // the lines of a long equals sign, in points
	leastEquals  = 10.0 // its length
	leastRuleGap = 1.5  // and the distance of its lines, 3 of amscd's \ex@
	mostRuleGap  = 4.0
	aboveText    = 4.0 // how far its lower line lies above the base line of the text beside it, at most
)

// drawArrows writes each box that holds nothing but a shaft with a head pulled back over it, \xrightarrow and the arrows of amscd, as one
// arrow of the length of the box; it reports whether there was one.
func drawArrows(root *Node) bool {
	drawn := false
	for _, node := range root.Descendants() {
		width := points(node, "width")
		if node.Name != "mpadded" || width <= 0 || !strings.Contains(boxText(node), pulledShaft) {
			continue
		}
		arrow := labelledArrow(node)
		if arrow == nil {
			continue
		}
		arrow.SetAttribute(DrawnLength, node.Get("width"))
		arrow.Parent = node.Parent
		replaceElement(node, arrow)
		drawn = true
	}
	return drawn
}

// drawEquals writes the two lines of the long equals sign of amscd, @=, as one sign at the place of the lower line.
func drawEquals(root *Node) bool {
	drawn := false
	for _, row := range append([]*Node{root}, root.Descendants()...) {
		parts := row.Elements()
		kept := make([]*Node, 0, len(parts))
		for at := 0; at < len(parts); at++ {
			if at+1 < len(parts) && equalRules(parts[at], parts[at+1]) && betweenObjects(parts, parts[at+1]) {
				at++
				kept = append(kept, equalsAt(parts[at]))
				continue
			}
			kept = append(kept, parts[at])
		}
		if len(kept) < len(parts) {
			row.setElements(kept)
			drawn = true
		}
	}
	return drawn
}

// equalRules tells whether two chunks of a drawing are lines of one length, the second just below the first.
func equalRules(upper, lower *Node) bool {
	first, second := drawnRule(upper), drawnRule(lower)
	if first == nil || second == nil || first.Get("width") != second.Get("width") || upper.Get("lspace") != lower.Get("lspace") {
		return false
	}
	gap := points(upper, "voffset") - points(lower, "voffset")
	return gap >= leastRuleGap && gap <= mostRuleGap
}

// betweenObjects tells whether letters stand at the left or the right of a line, and the line just above their base line. An equals sign of a
// diagram stands beside its objects so; a double rule between the rows of a matrix lies below the letters of one row and far above the next
// (papers5/1370).
func betweenObjects(parts []*Node, line *Node) bool {
	left, level := points(line, "lspace"), points(line, "voffset")
	right := left + points(drawnRule(line), "width")
	return slices.ContainsFunc(parts, func(part *Node) bool {
		if part.Name != "mpadded" || !part.Has("lspace") || !part.Has("voffset") || !printsText(part) {
			return false
		}
		at, above := points(part, "lspace"), level-points(part, "voffset")
		return above >= 0 && above <= aboveText && (at < left-1 || at > right-1)
	})
}

// printsText tells whether a part holds a letter or a sign, not only space and lines.
func printsText(part *Node) bool {
	return slices.ContainsFunc(part.Descendants(), func(node *Node) bool {
		return slices.Contains([]string{"mi", "mn", "mo", "mtext"}, node.Name) && strings.TrimSpace(tokenString(node)) != ""
	})
}

// drawnRule is the level line that is all of a chunk placed in a drawing, nil for any other chunk.
func drawnRule(chunk *Node) *Node {
	if chunk.Name != "mpadded" || !chunk.Has("voffset") || !chunk.Has("lspace") || len(chunk.Elements()) != 1 {
		return nil
	}
	rule := chunk.Elements()[0]
	thick := points(rule, "height") + points(rule, "depth")
	if rule.Name != "mspace" || !rule.Has("mathbackground") || points(rule, "width") < leastEquals || thick <= 0 || thick > thickestRule {
		return nil
	}
	return rule
}

func equalsAt(chunk *Node) *Node {
	sign := &Node{Name: "mo"}
	sign.SetText("=")
	sign.SetAttribute("stretchy", "true")
	sign.SetAttribute(DrawnLength, drawnRule(chunk).Get("width"))
	placed := chunk.Clone()
	placed.setElements([]*Node{sign})
	return placed
}

func boxText(box *Node) string {
	var text strings.Builder
	for _, leaf := range box.Descendants() {
		if leaf.Name == "mo" {
			text.WriteString(tokenString(leaf))
		}
	}
	return text.String()
}

func replaceElement(old, replacement *Node) {
	elements := old.Parent.Elements()
	for at, element := range elements {
		if element == old {
			elements[at] = replacement
		}
	}
	old.Parent.setElements(elements)
}

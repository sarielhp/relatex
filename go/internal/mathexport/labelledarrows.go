package mathexport

import (
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// \xrightarrow and \xleftarrow of amsmath set a shaft, repeated to the width of the label, and a head pulled back over it, in a box
// under or over the labels. The document records the shaft once. The page showed an arrow as short as that under a long label, and
// speech read "minus, right arrow". Here the box is one arrow, which the browser stretches to its labels.

// labelledArrows are these arrows and those of mathtools by the signs of their box. The hooks are a comma and a hyphen to their font.
var labelledArrows = map[string]string{"−→": "→", "←−": "←", "←−→": "↔", "←→": "↔", "⟹": "⇒", "⟸": "⇐", "⟺": "⇔", "⟺=": "⇔", "⟼": "↦",
	",−→": "↪", "←−-": "↩"}

// pulledShaft is the shaft that a head of its own is pulled back over.
const pulledShaft = "−"

// labelSide is the space on each side of a label, in em of its size: with the 3 mu the document has beside the label, the
// 14 mu amsmath makes the arrow longer than it.
const labelSide = "0.306em"

// shortLabelSides are the spaces beside a label of no, one and two letters. The shortest arrow a browser stretches is 1.4 em long: over a
// box narrower than that it covered the space around it up to the signs beside it (books/0007, a span of f and g).
var shortLabelSides = [...]string{"1em", "0.7em", "0.5em"}

// labelDrop brings the label over an arrow down to it, in em of the label's size: a browser leaves a third of an em more than TeX.
const labelDrop = "margin-bottom:-0.3em"

// joinLabelledArrows writes the arrow under or over labels as one sign; it reports whether there was one.
func joinLabelledArrows(root *Node) bool {
	joined := false
	for _, node := range append([]*Node{root}, root.Descendants()...) {
		if !slices.Contains([]string{"mover", "munder", "munderover"}, node.Name) || len(node.Elements()) < 2 {
			joined = joinHeads(node) || joined
			continue
		}
		parts := node.Elements()
		arrow := labelledArrow(parts[0])
		if arrow == nil {
			continue
		}
		parts[0] = arrow
		for index, label := range parts[1:] {
			parts[index+1] = widerLabel(label)
		}
		if node.Name != "munder" {
			appendStyle(parts[len(parts)-1], labelDrop)
		}
		node.setElements(parts)
		joined = true
	}
	return joined
}

// labelledArrow is the arrow a box consists of; nil when it holds anything else.
func labelledArrow(box *Node) *Node {
	if box.Name != "mpadded" {
		return nil
	}
	var signs []*Node
	pull := 0.0
	for _, leaf := range box.Descendants() {
		switch {
		case leaf.Name == "mo":
			signs = append(signs, leaf)
		case leaf.Name == "mspace":
			if width, em := strings.CutSuffix(leaf.Get("width"), "em"); em {
				back, err := strconv.ParseFloat(width, 64)
				if err != nil || back > 0 {
					return nil
				}
				pull -= back
			}
		case !slices.Contains(speechWrappers, leaf.Name):
			return nil
		}
	}
	var text strings.Builder
	shaft := false
	for _, sign := range signs {
		if sign.Get("mathcolor") != signs[0].Get("mathcolor") {
			return nil
		}
		text.WriteString(tokenString(sign))
		shaft = shaft || tokenString(sign) == pulledShaft
	}
	sign := labelledArrows[text.String()]
	if sign == "" || shaft && pull < leastPull {
		return nil
	}
	arrow := signs[0].Clone()
	arrow.SetText(sign)
	for _, side := range []string{"lspace", "rspace"} {
		arrow.SetAttribute(side, "0")
	}
	arrow.SetAttribute("stretchy", "true")
	return arrow
}

// joinHeads writes the arrow of two heads that is recorded as one text, as \xleftrightarrow without labels is, as one sign.
func joinHeads(node *Node) bool {
	if text := tokenString(node); node.Name != "mo" || text != "←→" && text != "←−→" {
		return false
	}
	node.SetText(labelledArrows[tokenString(node)])
	return true
}

// widerLabel is a label with the space the arrow reaches beyond it.
func widerLabel(label *Node) *Node {
	row := &Node{Name: "mrow"}
	width := labelSide
	if letters := utf8.RuneCountInString(lettersOf(label)); letters < len(shortLabelSides) {
		width = shortLabelSides[letters]
	}
	side := func() *Node {
		space := &Node{Name: "mspace"}
		space.SetAttribute("width", width)
		return space
	}
	row.setElements([]*Node{side(), label, side()})
	return row
}

// lettersOf is what the signs of a label print.
func lettersOf(label *Node) string {
	var text strings.Builder
	for _, node := range append([]*Node{label}, label.Descendants()...) {
		if slices.Contains([]string{"mi", "mn", "mo", "mtext"}, node.Name) {
			text.WriteString(strings.TrimSpace(tokenString(node)))
		}
	}
	return text.String()
}

// plainArrows are the arrows whose ink is higher than the height TeX's fonts state for them.
const plainArrows = "→←↔⇒⇐⇔⟶⟵⟷⟹⟸⟺↦⟼↪↩↠"

// plainLabelDrop is 0.14 em of the arrow in the label's size: a browser sets the label over the ink of the arrow, TeX over its stated
// height (papers6/0764).
const plainLabelDrop = "margin-bottom:-0.2em"

// lowerLabels brings the labels over arrows of a fixed length, as \overset sets them, down to them.
func lowerLabels(root *Node) {
	for _, node := range root.Descendants() {
		parts := node.Elements()
		if (node.Name != "mover" || len(parts) != 2) && (node.Name != "munderover" || len(parts) != 3) {
			continue
		}
		base := parts[0]
		for base.Name == "mrow" && len(base.Elements()) == 1 {
			base = base.Elements()[0]
		}
		text := strings.TrimSpace(tokenString(base))
		if (base.Name == "mo" || base.Name == "mi") && base.Get("stretchy") != "true" && utf8.RuneCountInString(text) == 1 && strings.Contains(plainArrows, text) {
			appendStyle(parts[len(parts)-1], plainLabelDrop)
		}
	}
}

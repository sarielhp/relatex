package mathexport

import (
	"slices"
	"strconv"
	"strings"
)

// TeX sets a long arrow from two signs that reach into each other: \longrightarrow is a minus, a space back of three mu and
// →, and amsmath keeps the minus in a box. The document records the signs as they are printed. A browser gives each its own
// space, so the page showed a dash and an arrow apart, and speech read "minus, right arrow": here the two are one sign.

// longArrows are the long arrows by their two signs.
var longArrows = map[string]string{"−→": "⟶", "←−": "⟵", "←→": "⟷", "=⇒": "⟹", "⇐=": "⟸", "⇐⇒": "⟺"}

// The space back between the two signs, in em: \joinrel is 3 mu, and a font may take a little more. What the signs have of their own
// towards each other counts against it: in x\leftarrow\!-y the minus belongs to y, and TeX leaves room before it.
const leastJoin, mostJoin = 0.1, 0.4

// joinLongArrows reports whether there was one.
func joinLongArrows(node *Node) bool {
	joined := false
	for _, child := range node.Elements() {
		joined = joinLongArrows(child) || joined
	}
	if !slices.Contains(speechRows, node.Name) {
		return joined
	}
	elements := node.Elements()
	var result []*Node
	for index := 0; index < len(elements); {
		arrow, after := longArrowAt(elements, index)
		if arrow == nil {
			arrow, after = elements[index], index+1
		}
		result = append(result, arrow)
		index = after
	}
	if len(result) == len(elements) {
		return joined
	}
	node.setElements(result)
	return true
}

// longArrowAt is the long arrow whose signs begin at a place of a row, and the place after them; nil when none does.
func longArrowAt(elements []*Node, start int) (arrow *Node, after int) {
	first := soleOperator(elements[start])
	if first == nil {
		return nil, start
	}
	back, index := 0.0, start+1
	for ; index < len(elements) && elements[index].Name == "mspace"; index++ {
		width, err := strconv.ParseFloat(strings.TrimSuffix(elements[index].Get("width"), "em"), 64)
		if err != nil || width >= 0 {
			return nil, start
		}
		back -= width
	}
	if index == len(elements) {
		return nil, start
	}
	second := soleOperator(elements[index])
	if second == nil {
		second = arrowLetter(elements[index])
	}
	if second == nil {
		return nil, start
	}
	if first == elements[start] && second == elements[index] {
		back -= emsOf(first.Get("rspace")) + emsOf(second.Get("lspace"))
	}
	if back < leastJoin || back > mostJoin {
		return nil, start
	}
	sign := longArrows[tokenString(first)+tokenString(second)]
	if sign == "" || first.Get("mathcolor") != second.Get("mathcolor") {
		return nil, start
	}
	arrow = first.Clone()
	arrow.SetText(sign)
	arrow.SetAttribute("lspace", outerSpace(first, elements[start], second, "lspace"))
	arrow.SetAttribute("rspace", outerSpace(second, elements[index], first, "rspace"))
	arrow.SetAttribute("stretchy", "false")
	return arrow, index + 1
}

// emsOf is a space in em, 0 for one that is not.
func emsOf(width string) float64 {
	number, found := strings.CutSuffix(width, "em")
	ems, err := strconv.ParseFloat(number, 64)
	if !found || err != nil {
		return 0
	}
	return ems
}

// outerSpace is the space of the arrow on one side: that of the operator there. One in a box has none of its own; under a
// label (\stackrel) the other operator then carries the spaces of both sides.
func outerSpace(operator, element, other *Node, side string) string {
	if operator != element {
		operator = other
	}
	if !operator.Has(side) {
		return "0"
	}
	return operator.Get(side)
}

// arrowLetter is the second sign of a long arrow that TeX set as a letter: \mathop{\longrightarrow} (papers2/0430).
func arrowLetter(node *Node) *Node {
	if node.Name == "mi" && (tokenString(node) == "→" || tokenString(node) == "⇒") {
		return node
	}
	return nil
}

// soleOperator is the one operator in an element, through its boxes and rows; nil when it holds anything else.
func soleOperator(node *Node) *Node {
	if node.Name == "mo" {
		return node
	}
	if !slices.Contains(speechWrappers, node.Name) {
		return nil
	}
	var found *Node
	for _, child := range node.Elements() {
		if child.Name == "mspace" && strings.Trim(child.Get("width"), "0.") == "pt" {
			continue
		}
		if found != nil {
			return nil
		}
		if found = soleOperator(child); found == nil {
			return nil
		}
	}
	return found
}

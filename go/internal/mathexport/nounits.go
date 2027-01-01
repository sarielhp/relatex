package mathexport

import (
	"slices"
	"strings"
)

// noUnits are the upright letters that MathCAT takes for a unit behind any number and that are none where they stand directly at it: "13B" and
// "7M" count parameters in billions and millions and are no bytes and molars, ψ(2S) is a state and no 2 siemens. A unit has a space before
// it; the other letters, 0.45V and 6K, are units without one too.
var noUnits = []string{"B", "M", "S"}

// nameNoUnit says such a letter as the letter.
func nameNoUnit(row *Node) bool {
	parts, changed := adjoining(row), false
	for index := 1; index < len(parts); index++ {
		letter := parts[index]
		upright := letter.Name == "mtext" || letter.Name == "mi" && letter.Get("mathvariant") == "normal"
		if text := strings.TrimSpace(tokenString(letter)); parts[index-1].Name == "mn" && upright && !letter.Has("intent") && slices.Contains(noUnits, text) {
			letter.SetAttribute("intent", text)
			changed = true
		}
	}
	return changed
}

// adjoining are the elements side by side in a row, out of the rows inside it, with the spaces that part them.
func adjoining(node *Node) []*Node {
	if node.Name == "mspace" && length(node, "width") != 0 {
		return []*Node{node}
	}
	if !slices.Contains(speechWrappers, node.Name) && node.Name != "math" && node.Name != "mtd" && node.Name != "msqrt" {
		return flatParts(node)
	}
	parts := []*Node{}
	for _, child := range node.Elements() {
		parts = append(parts, adjoining(child)...)
	}
	return parts
}

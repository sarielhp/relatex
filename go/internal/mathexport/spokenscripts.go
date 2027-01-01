package mathexport

import (
	"slices"
	"strings"
)

// What a script says in the name of a table's head: one on nothing, the "_{IC}" of "FID$_{IC}\downarrow$", whose base is the text before the
// formula; and a word typed letter by letter, A_{Crit}. The names were the raw "_(IC)↓" before.

var scriptElements = []string{"msub", "msup", "msubsup"}

// leadingScript is the script on nothing that a formula begins with, nil where there is none or where a letter or a number follows, whose
// script it may be: {}^{14}C.
func leadingScript(formula *Node) *Node {
	parts := []*Node{}
	for _, element := range formula.Elements() {
		parts = append(parts, flatParts(element)...)
	}
	if len(parts) == 0 || !slices.Contains(scriptElements, parts[0].Name) || len(parts) > 1 && parts[1].Name != "mo" {
		return nil
	}
	if printedText(flatParts(parts[0].Elements()[0])) != "" {
		return nil
	}
	return parts[0]
}

// scriptSaid reads the script at the index as the word that its letters make.
func (s *speaker) scriptSaid(node *Node, index int) (speech, bool) {
	if index == 0 || !slices.Contains(scriptElements, node.Name) {
		return speech{}, false
	}
	word := scriptWord(flatParts(node.Elements()[index]))
	if word == "" {
		return speech{}, false
	}
	s.tokens++
	return speech{word, 1}, true
}

// onNothing are the words of a script without a base.
func onNothing(node *Node, words string) string {
	if raised := strings.TrimSpace(tokenText(node.Elements()[1])); node.Name == "msup" && slices.Contains([]string{"∘", "°"}, raised) {
		return "degrees"
	}
	return strings.TrimSpace(words)
}

package mathexport

import (
	"slices"
	"strings"
	"unicode"
)

// TeX has no sign for a script before its letter: an author writes {}^t B or {}_2F_1, and the empty box looks as it does in
// Σ{}^{-1}, where a macro put it between a letter and its own script, and in e^μ{}_a, where it staggers the indices of a tensor.
// After another term it is not said whose script it is. It is that of the letter after it only where the formula shows so.

// prescripts are the scripts that a formula sets before a letter where no term stands to their left: "msub ±2 Δ" for {}_{±2}Δ.
type prescripts map[string]bool

// transposition is the script t of {}^t B, for any letter after it, and staggered any other script on an empty box after a term.
const (
	transposition = "msup t"
	staggered     = "staggered"
)

// hypergeometric are the letters of the functions {}_pF_q.
const hypergeometric = "FΦϕφΨψ"

// closingMarks end a term: a script after one of them may be that term's.
const closingMarks = ")]}⟩⌋⌉|‖′!"

// openingMarks begin a term in parentheses.
const openingMarks = "([{⟨"

// prescriptsOf lists the scripts of a formula that can only be those of the letter after them.
func prescriptsOf(root *Node) prescripts {
	found := prescripts{}
	for _, node := range append([]*Node{root}, root.Descendants()...) {
		children := node.Elements()
		for index, child := range children {
			if emptyBaseScript(child) {
				found.add(children, index)
			}
		}
	}
	return found
}

// add notes what the script on an empty box at index says of the same script elsewhere in the formula.
func (known prescripts) add(children []*Node, index int) {
	key := scriptKey(children[index])
	first := index == 0 || opensTerm(children[index-1])
	if !first && key != transposition {
		known[staggered] = true
	}
	if index+1 == len(children) {
		return
	}
	letter := firstLetter(children[index+1])
	if letter == nil {
		return
	}
	if first {
		known[key+" "+baseLetters(tokenString(letter))] = true
	}
	if key == transposition && (first || children[index-1].Name == "mi") {
		known[transposition] = true
	}
}

// opensTerm reports whether a term begins after the node: it is an operator, alone in its rows, and no closing mark.
func opensTerm(node *Node) bool {
	if inside := leaf(node); inside != nil {
		node = inside
	}
	text := tokenString(node)
	return node.Name == "mo" && text != "" && !strings.Contains(closingMarks, text)
}

// scriptKey names a script on an empty box: its element and its text without the alphabets.
func scriptKey(script *Node) string {
	texts := []string{}
	for _, part := range script.Elements()[1:] {
		texts = append(texts, baseLetters(strings.Join(textsOf(part), "")))
	}
	return script.Name + " " + strings.Join(texts, " ")
}

// baseLetters is a text without its mathematical alphabets.
func baseLetters(text string) string {
	var builder strings.Builder
	for _, character := range text {
		base, _, _ := decode(character, "", false)
		builder.WriteString(base)
	}
	return builder.String()
}

// firstLetter is the token of the letters a term begins with, under its scripts, accents and rows; nil when it begins otherwise.
func firstLetter(term *Node) *Node {
	node := leaf(term)
	for node != nil && slices.Contains(speechScripts, node.Name) && len(node.Elements()) > 0 {
		node = leaf(node.Elements()[0])
	}
	if node == nil || node.Name != "mi" && node.Name != "mtext" {
		return nil
	}
	if !strings.ContainsFunc(tokenString(node), unicode.IsLetter) {
		return nil
	}
	return node
}

// ofNext reports whether a script on an empty box is that of the first of the terms after it, not of the one before it.
func (known prescripts) ofNext(previous, script *Node, after []*Node) bool {
	if len(after) == 0 {
		return false
	}
	next := after[0]
	letter := firstLetter(next)
	if letter == nil {
		return scriptKey(script) == transposition && previous.Name == "mi" && opensFence(next)
	}
	switch {
	case wrapsNothing(previous), emptyBaseScript(previous) && !emptyBaseScript(next):
		return true
	case known[scriptKey(script)+" "+baseLetters(tokenString(letter))], functionOfOrder(script, next, letter):
		return true
	case scriptKey(script) == transposition:
		return previous.Name == "mi" || known[transposition] || !known[staggered]
	case script.Name == "msub" && slices.Contains([]string{"mfrac", "msqrt", "mroot"}, previous.Name):
		return true
	}
	return limitsTaken(previous, script) || isotope(previous, script, letter)
}

// opensFence reports whether a term is an opening parenthesis or begins with one.
func opensFence(term *Node) bool {
	if term.Name == "mrow" && len(term.Elements()) > 0 {
		term = term.Elements()[0]
	}
	text := tokenString(term)
	return term.Name == "mo" && text != "" && strings.Contains(openingMarks, text)
}

// wrapsNothing reports whether a term is a strut or an empty row.
func wrapsNothing(term *Node) bool {
	return slices.Contains([]string{"mrow", "mstyle", "mpadded"}, term.Name) && !hasInk(term)
}

// functionOfOrder reports whether the script and the term after it are a hypergeometric function {}_pF_q.
func functionOfOrder(script, next, letter *Node) bool {
	return script.Name == "msub" && strings.HasPrefix(next.Name, "msub") && digits(leafOr(script.Elements()[1])) &&
		digits(leafOr(next.Elements()[1])) && strings.Contains(hypergeometric, baseLetters(tokenString(letter)))
}

// leafOr is the token that a script holds, or the script itself.
func leafOr(script *Node) *Node {
	if token := leaf(script); token != nil {
		return token
	}
	return script
}

// limitsTaken reports whether the term before the script is an operator that has a script of its own in that place.
func limitsTaken(previous, script *Node) bool {
	if previous.Name != "msubsup" && previous.Name != script.Name {
		return false
	}
	base := leaf(previous.Elements()[0])
	return base != nil && opensTerm(base)
}

// isotope reports whether the script is the mass number of the chemical element after it, with its atomic number or without: a number above,
// before an upright capital letter and after a number or another upright letter.
func isotope(previous, script, letter *Node) bool {
	numbers := script.Elements()[1:]
	if script.Name == "msub" || slices.ContainsFunc(numbers, func(number *Node) bool { return !digits(leafOr(number)) }) || !uprightCapital(letter) {
		return false
	}
	before := firstLetter(previous)
	return digits(previous) || before != nil && uprightCapital(before)
}

func uprightCapital(letter *Node) bool {
	text := tokenString(letter)
	if text == "" || text[0] < 'A' || text[0] > 'Z' {
		return false
	}
	return letter.Name == "mtext" || len(text) > 1 || letter.Get("mathvariant") == "normal"
}

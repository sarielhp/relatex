package mathexport

import (
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// A raised mark that is a label and no power is said as it is printed: "cap x super open paren i close paren end super", not "cap x raised to
// the open paren i close paren power" (decision 215, amendment 2026-12-27). The name of the script holds the words and refers to its parts, so
// that each part is heard as it is anywhere else. What is said is true of a power as well.

// readsLabel names such a script: a raised part in brackets, X^{(i)}, or with a list, h^{p,q}; a word, E^{NS} or p^{obs}; an italic T, or any T
// behind an index, which MathCAT does not know for a transpose; several signs, x^{++}; a 1, H^1, for
// nobody writes that power; a letter on a letter before its argument, u^ε(t), L^p(X); and what isNoPower tells. F^{-1}(c) is "F inverse", B^♭ "B flat".
func readsLabel(node *Node) bool {
	if node.Name != "msup" && node.Name != "msubsup" || node.Has("intent") || slices.ContainsFunc(node.Elements(), refersOutside) {
		return false
	}
	parts := node.Elements()
	raised := parts[len(parts)-1]
	marks := flatParts(raised)
	bars := areErrorBars(parts)
	if !bars && !carriesLabel(parts, node) || len(marks) == 0 {
		return false
	}
	words, end := "_super,$high", ",_end,_super"
	switch {
	case bars:
		nameArgument("high", []*Node{raised})
	case marksTranspose(marks):
		words, end = "_transpose", ""
	case marksBase(marks):
		words, end = "$high", ""
		nameArgument("high", []*Node{raised})
	case isMinusOne(marks) && takesArgument(node):
		words, end = "_inverse", ""
	case areSigns(marks):
		words = "_super" + signsSaid(marks)
	case inBracketsWhole(marks):
		if !bracketsSaid(raised) {
			return false
		}
		words = "_super," + nameInBrackets(raised)
	case isList(marks) || areShapes(marks) || scriptWord(marks) != "" || len(marks) == 1 && (isRaisedOne(marks[0]) || isUprightWord(marks[0]) || isPlainT(node, marks[0]) || isLetterBeforeArgument(node, marks[0])),
		isNoPower(node, marks):
		nameArgument("high", []*Node{raised})
	default:
		return false
	}
	nameArgument("base", parts[:1])
	name := "_($base,"
	if len(parts) == 3 && len(flatParts(parts[1])) > 0 {
		name += lowerWords(parts[1]) + ","
	}
	node.SetAttribute("intent", name+words+end+")")
	return true
}

// bracketsSaid tells that the brackets around a raised label can be said with what is between them.
func bracketsSaid(raised *Node) bool {
	row, inside := betweenBrackets(raised)
	return row != nil && fixedInside(inside)
}

// nameInBrackets names what is between the brackets of a raised label, and says it with them.
func nameInBrackets(raised *Node) string {
	word := bracketWords[signOf(flatParts(raised)[0])]
	_, inside := betweenBrackets(raised)
	nameArgument("high", inside)
	return "_open," + word + ",$high,_close," + word
}

// bracketWords are the names of the brackets around a label or a range.
var bracketWords = map[string]string{"(": "_paren", "[": "_bracket", "{": "_brace"}

// lowerWords says the lower script, with its end when it has more than one part.
func lowerWords(low *Node) string {
	single := len(flatParts(low)) == 1 && !slices.Contains(speechScripts, flatParts(low)[0].Name)
	nameArgument("low", []*Node{low})
	if single {
		return "_sub,$low"
	}
	return "_sub,$low,_end,_sub"
}

// nameArgument gives the name to an element, or to a new row around several or around a row: the acceptance knows the new rows by the name.
func nameArgument(name string, nodes []*Node) {
	node := nodes[0]
	if len(nodes) > 1 || node.Name == "mrow" || node.Has("arg") {
		node = wrap(node.Parent, node, nodes[len(nodes)-1])
	}
	node.SetAttribute("arg", name)
}

// refersOutside tells that a part is an argument of a name further out, which must still find it, or a mark with a rule of its own.
func refersOutside(node *Node) bool {
	if node.Has("arg") || node.Get("intent") == "$mark" {
		return true
	}
	return !node.Has("intent") && slices.ContainsFunc(node.Elements(), refersOutside)
}

// flatParts are the elements a part prints side by side, out of the rows around them.
func flatParts(node *Node) []*Node {
	if node.Name == "mspace" || node.Name == "mphantom" || invisibleOperator(node) {
		return nil
	}
	if !slices.Contains(speechWrappers, node.Name) {
		return []*Node{node}
	}
	parts := []*Node{}
	for _, child := range node.Elements() {
		parts = append(parts, flatParts(child)...)
	}
	return parts
}

// belowAccent is what an accent that stands beside its letter belongs to, \tilde{\pmb\beta}, or the element itself.
func belowAccent(node *Node) *Node {
	if strings.Contains(node.Get("intent"), ":postfix($speech-a") && len(node.Elements()) == 2 && strings.HasPrefix(node.Elements()[1].Get("arg"), "speech-a") {
		return node.Elements()[1]
	}
	return node
}

// carriesLabel tells that a letter or a word is the base; an e without an index is the one of the exponential function.
func carriesLabel(parts []*Node, node *Node) bool {
	bases := flatParts(belowAccent(parts[0]))
	if len(bases) != 1 {
		return false
	}
	base := labelledLetter(bases[0])
	if base == nil || base.Name != "mi" && base.Name != "mtext" {
		return false
	}
	raw, text := printedText([]*Node{base}), plainText(base)
	if text == "" || strings.ContainsFunc(text, func(r rune) bool { return !unicode.IsLetter(r) }) {
		return false
	}
	return raw != "e" && raw != "𝑒" || node.Name == "msubsup" || bases[0] != base
}

// labelledLetter is the letter of a base below its scripts and marks, also in a box with a strut, \tilde{\bm\beta}; nil where more is printed.
func labelledLetter(base *Node) *Node {
	core := scriptCore(base)
	for core != nil && slices.Contains(speechWrappers, core.Name) {
		parts := flatParts(core)
		if len(parts) != 1 {
			return nil
		}
		core = scriptCore(parts[0])
	}
	return core
}

// inBracketsWhole tells that one pair of brackets holds all of the elements.
func inBracketsWhole(parts []*Node) bool {
	last := len(parts) - 1
	if last < 2 || bracketWords[signOf(parts[0])] == "" || speechPairs[signOf(parts[0])] != signOf(parts[last]) {
		return false
	}
	depth := 0
	for _, part := range parts[:last] {
		depth += bracketStep(part)
		if depth == 0 {
			return false
		}
	}
	return true
}

// betweenBrackets is the row that has the brackets of a part as its own first and last elements, and what stands between them.
func betweenBrackets(node *Node) (row *Node, inside []*Node) {
	for slices.Contains(speechWrappers, node.Name) {
		children := node.Elements()
		first := slices.IndexFunc(children, printsSomething)
		last := len(children) - 1
		for last > first && !printsSomething(children[last]) {
			last--
		}
		if first < 0 {
			return nil, nil
		}
		if first < last {
			if bracketWords[signOf(children[first])] == "" || speechPairs[signOf(children[first])] != signOf(children[last]) || last-first < 2 {
				return nil, nil
			}
			if inside := flatParts(children[first+1]); len(inside) == 1 && inside[0].Name == "mfrac" && ruleless(inside[0]) {
				return nil, nil // (−1)^{\binom{k}{2}} is said "k choose 2"
			}
			return node, children[first+1 : last]
		}
		node = children[first]
	}
	return nil, nil
}

func printsSomething(node *Node) bool { return len(flatParts(node)) > 0 }

func bracketStep(part *Node) int {
	sign := signOf(scriptCore(part))
	switch {
	case among(sign, "([{⟨⌊⌈"):
		return 1
	case among(sign, ")]}⟩⌋⌉"):
		return -1
	}
	return 0
}

// isList tells that a comma or a semicolon outside of brackets parts the script.
func isList(parts []*Node) bool {
	depth := 0
	for _, part := range parts {
		depth += bracketStep(part)
		if depth == 0 && among(signOf(part), ",;") {
			return true
		}
	}
	return false
}

func isRaisedOne(raised *Node) bool { return raised.Name == "mn" && plainText(raised) == "1" }

func isUprightWord(raised *Node) bool {
	text := norm.NFKC.String(printedText([]*Node{raised}))
	upright := raised.Name == "mtext" || raised.Name == "mi" && len([]rune(text)) > 1
	return upright && len(text) > 1 && !strings.ContainsFunc(text, func(r rune) bool { return r > unicode.MaxASCII || !unicode.IsLetter(r) })
}

func isPlainT(node, raised *Node) bool {
	return raised.Name == "mi" && printedText([]*Node{raised}) == "𝑇" || node.Name == "msubsup" && plainText(raised) == "T"
}

// isLetterBeforeArgument: a round bracket behind a letter with a letter on it holds an argument, unless it is a factor of a product: it has a
// sum in it, begins with a number or the name of a function, or carries a script or a factorial, p^k(1 − p), n^c(log n)^d.
func isLetterBeforeArgument(node, raised *Node) bool {
	return isLetter(node) && raised.Name == "mi" && isLetter(raised) && takesArgument(node)
}

// takesArgument tells that the round or square bracket behind a script holds an argument, L^4(D) or C^0[0, 1).
func takesArgument(node *Node) bool {
	next := beside(node, 1)
	if next != nil && tokenString(next) == "\u2061" {
		next = beside(next, 1)
	}
	if !among(signOf(next), "([") {
		return false
	}
	first := beside(next, 1)
	if first == nil || slices.Contains(speechFunctions, plainText(scriptCore(first))) || first.Name == "mn" && !among(signOf(beside(first, 1)), "),;") {
		return false
	}
	depth := 1
	for inside := first; inside != nil; inside = beside(inside, 1) {
		depth += bracketStep(inside)
		switch {
		case depth == 0:
			return inside != first && among(signOf(inside), ")]") && !among(signOf(beside(inside, 1)), "!")
		case depth == 1 && among(signOf(inside), "+−-±!"):
			return false
		}
	}
	return false
}

func isLetter(node *Node) bool {
	letter := []rune(plainText(scriptCore(node)))
	return len(letter) == 1 && unicode.IsLetter(letter[0])
}

func plainText(node *Node) string { return norm.NFKC.String(printedText([]*Node{node})) }

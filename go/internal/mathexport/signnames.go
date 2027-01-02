package mathexport

import (
	"slices"
	"strings"
	"unicode"
)

// A sign that means something else than its name in MathCAT's list, by the place where it stands, carries what it means there (decision 215,
// amendment 2026-12-27). Nothing looks different.

const (
	placeholderDot = "dot"               // f(⋅), ⟨⋅,⋅⟩: heard as "times"
	exclamation    = "exclamation-point" // π_!: heard as "factorial"
	starSign       = "star"              // 0∗∗: heard as "times times"
	plainBar       = "bar"               // (A|x): heard as "divides"
	conditionBar   = "given"             // P(A | B): heard as "divides"
	builderBar     = "such-that"         // {x ∈ S | …}: the same
	aboutSign      = "about"             // "∼ 60" in the text: heard as "varies with"
	ratioSign      = "∶"
	colonSign      = "colon"
	definedSign    = "is-defined-as"     // a := b: heard as "colon is equal to"
	definesSign    = "defines"           // a =: b
	independence   = "is-independent-of" // X ⫫ Y: heard as "double up tack"
	similarSign    = "is-similar-to"     // Γ ∼ ℤ, and any other relation of this sign: heard as "varies with"
	tildeSign      = "tilde"             // S/∼, the sign itself: the same
	ringMark       = "ring"              // \mathring{X}: heard as "X with ring above above"
	joinSign       = "double-bar"        // H(m ∥ r), c = a ∥ b: heard as "is parallel to"
	slashSign      = "slash"             // X//N: heard as "divided by divided by"
	noSign         = "_"                 // the full stop behind a formula: heard as "times dot" in a table or before a space
)

// nameSigns names such signs in a formula; it reports whether there was one.
func nameSigns(root *Node) bool {
	changed := false
	for _, node := range withSelf(root) {
		if node.Name != "mo" && !letterSign(node) || node.Has("intent") || len(node.Elements()) != 0 || unseen(node) {
			continue
		}
		if name := signName(node); name != "" {
			node.SetAttribute("intent", name)
			changed = true
		}
	}
	return changed
}

// unseen tells that a sign only keeps room open (\phantom): nobody hears it (papers3/0582).
func unseen(node *Node) bool {
	for ; node != nil; node = node.Parent {
		if node.Name == "mphantom" {
			return true
		}
	}
	return false
}

func signName(node *Node) string {
	switch markSign(node) {
	case "⫫":
		return independenceName(node)
	case "∼":
		return whatTildeSays(node)
	case "<", ">":
		return typedAngleName(node)
	}
	if isBase(node) {
		return "" // with a script of its own the sign is another one: x =_2 y
	}
	switch markSign(node) {
	case ":", ratioSign, "=", "≔", "≕":
		if name := definitionName(node); name != "" || markSign(node) != ratioSign {
			return name
		}
		return ratioName(node)
	case "˚":
		if over := node.Parent; over != nil && over.Name == "mover" && over.Elements()[1] == node && printedText(over.Elements()[:1]) != "" {
			return ringMark
		}
	case "⋅", "·":
		if isPlaceholder(node) {
			return placeholderDot
		}
	case "|", "∣":
		return barName(node)
	case parallelSign, "/":
		return doubledName(node)
	case ".":
		if endsFormula(node) {
			return noSign
		}
	case "!":
		if beside(node, -1) == nil && insideScript(node) {
			return exclamation
		}
	case "∗":
		if isStarOfMark(node) {
			return starSign
		}
	}
	return ""
}

// independenceName is what ⫫ says between two things, also with a graph or a measure at its foot: X ⫫_P Y.
func independenceName(sign *Node) string {
	for isBase(sign) {
		sign = sign.Parent
	}
	before, after := beside(sign, -1), beside(sign, 1)
	if before == nil || after == nil || among(signOf(before), "([{,;") || among(signOf(after), ")]},;") {
		return ""
	}
	return independence
}

// isBase tells that a sign alone is what a script or an accent stands on.
func isBase(node *Node) bool {
	for node.Parent != nil && slices.Contains(speechWrappers, node.Parent.Name) && len(flatParts(node.Parent)) == 1 {
		node = node.Parent
	}
	return node.Parent != nil && slices.Contains(speechScripts, node.Parent.Name) && node.Parent.Elements()[0] == node
}

// isNumberOrEnd tells that a number follows, perhaps with a script, or nothing: "$\sim$ 60" has it in the text.
func isNumberOrEnd(node *Node) bool {
	return node == nil || scriptCore(node).Name == "mn"
}

// isPlaceholder tells that a dot stands for an argument: nothing it could multiply follows, or stands before it.
func isPlaceholder(dot *Node) bool {
	if isThreeDots(dot) {
		return true
	}
	before, after := beside(dot, -1), beside(dot, 1)
	if among(signOf(scriptCore(before)), "⋅·") {
		return false
	}
	switch sign := signOf(scriptCore(after)); {
	case after == nil:
		return insideScript(dot)
	case among(sign, ")]}⟩⌋⌉,;"):
		return true
	case among(sign, "|∣‖"):
		return before == nil || among(signOf(before), "([{⟨,;") || opensBars(dot, sign)
	}
	return false
}

// isThreeDots tells that a dot is one of three typed one behind the other, an ellipsis: MathCAT hears "times times times". A group of nothing
// but them has a name as a whole (nameCenteredDots).
func isThreeDots(dot *Node) bool {
	if dot.Parent != nil && dot.Parent.Has("intent") {
		return false
	}
	count := 1
	for _, step := range []int{-1, 1} {
		for next := beside(dot, step); next != nil && among(signOf(next), "⋅·"); next = beside(next, step) {
			count++
		}
	}
	return count == 3
}

// opensBars tells that the bar directly before the dot opens a pair: ‖⋅‖, but |A|⋅|B| is a product. The bars before the dot are counted.
func opensBars(dot *Node, bar string) bool {
	if signOf(scriptCore(beside(dot, -1))) != bar {
		return false
	}
	count := 0
	for node := beside(dot, -1); node != nil; node = beside(node, -1) {
		if signOf(scriptCore(node)) == bar {
			count++
		}
	}
	return count%2 == 1
}

// barName is what the one bar inside a pair of brackets says: a condition where a name stands before round or square ones, a property in
// braces; "" for any other bar.
func barName(bar *Node) string {
	if isIndexCondition(bar) || isExpectedCondition(bar) || isIndependenceCondition(bar) || isDrawnCondition(bar) {
		return conditionBar
	}
	if name := openBarName(bar); name != "" {
		return name
	}
	open := enclosing(bar, -1)
	shut := enclosing(bar, 1)
	if opensState(bar, shut) {
		return plainBarName(bar)
	}
	if open == nil || shut == nil || beside(open, 1) == bar || beside(shut, -1) == bar {
		return ""
	}
	switch signOf(open) + signOf(shut) {
	case "{}":
		if opensExpectation(open) {
			return ""
		}
		if inRows(open, bar, shut) || colonDivides(open, bar) {
			return ""
		}
		return builderBar
	case "()", "[]":
		name := beside(open, -1)
		if takesExpectation(name) {
			return ""
		}
		if namesFunction(name) && !numberAlone(open, bar) {
			return conditionBar
		}
		if !numberAlone(open, bar) && !mayDivide(open, bar, shut) {
			return plainBarName(bar)
		}
	case "⟨⟩":
		return plainBarName(bar)
	}
	return ""
}

// definitions are the signs of a := b, a ::= b and a =: b, where the left side defines the right one, and their names.
var definitions = map[string]string{":=": definedSign, "::=": definedSign, "=:": definesSign, "≔": definedSign, "≕": definesSign}

// definitionName: the two signs of a := b are heard as "colon is equal to"; the last of them says "is defined as" and the others nothing. A
// longer chain of colons and equals signs is none of these, and a =: by itself defines nothing.
func definitionName(node *Node) string {
	if among(definingSign(node), "≔≕") {
		return definitions[definingSign(node)]
	}
	if !among(definingSign(node), ":=") {
		return ""
	}
	chain, first, last := definingSign(node), node, node
	for next := beside(first, -1); next != nil && among(definingSign(next), ":="); next = beside(first, -1) {
		first, chain = next, definingSign(next)+chain
	}
	for next := beside(last, 1); next != nil && among(definingSign(next), ":="); next = beside(last, 1) {
		last, chain = next, chain+definingSign(next)
	}
	name := definitions[chain]
	if name == "" || name == definesSign && beside(first, -1) == nil && beside(last, 1) == nil {
		return ""
	}
	if node != last {
		return noSign
	}
	return name
}

// definingSign is the sign of a node, the ratio sign as the colon it was typed as.
func definingSign(node *Node) string {
	if sign := signOf(node); sign != ratioSign {
		return sign
	}
	return ":"
}

// ratioName: the fonts of unicode-math print the ratio sign for a typed colon, and f∶ A → B is heard as "f is to A". Between two numbers it
// may well be a ratio, unless it is typed as \colon, a letter.
func ratioName(node *Node) string {
	before, after := beside(node, -1), beside(node, 1)
	if !letterSign(node) && before != nil && after != nil && before.Name == "mn" && after.Name == "mn" {
		return ""
	}
	return colonSign
}

// letterSign tells that an exclamation mark or a star is typed as a letter, \pi_!; the \colon of unicode-math is one as well.
func letterSign(node *Node) bool {
	text := tokenString(node)
	return node.Name == "mi" && (text == "!" || text == "∗" || text == "∼" || text == ratioSign)
}

// markSign is the sign of an operator or of a letter that prints one.
func markSign(node *Node) string {
	if letterSign(node) {
		return tokenString(node)
	}
	return signOf(node)
}

// isStarOfMark tells that nothing but stars follow and that a star or an exclamation mark stands beside it, 0∗∗, j_!∗, or that a script holds
// nothing but such marks and signs, D^{∗+} and x^{∗⊤}, or that it is the whole formula, the mark behind a name: no product.
func isStarOfMark(star *Node) bool {
	if insideScript(star) && besideMarksOnly(star) || wholeFormula(star) {
		return true
	}
	for next := beside(star, 1); next != nil; next = beside(next, 1) {
		if markSign(next) != "∗" {
			return false
		}
	}
	before, after := beside(star, -1), beside(star, 1)
	return after != nil || before != nil && (markSign(before) == "∗" || markSign(before) == "!" && insideScript(star))
}

// wholeFormula tells that a formula holds this sign and nothing else.
func wholeFormula(sign *Node) bool {
	for node := sign; node.Parent != nil; node = node.Parent {
		if node.Parent.Name == "semantics" {
			continue
		}
		if !slices.Contains([]string{"math", "mrow", "mstyle"}, node.Parent.Name) || len(node.Parent.Elements()) > 1 {
			return false
		}
	}
	return true
}

// besideMarksOnly tells that marks stand beside the star, and nothing else.
func besideMarksOnly(star *Node) bool {
	marks := 0
	for _, step := range []int{-1, 1} {
		for node := beside(star, step); node != nil; node = beside(node, step) {
			if (node.Name != "mo" && node.Name != "mi") || !among(tokenString(node), "∗+−-⊤†‡′") {
				return false
			}
			marks++
		}
	}
	return marks > 0
}

// opensState tells that a bar behind a term opens a state, Γ|Ω⟩: its bracket ends at an angle that none before it opened.
func opensState(bar, shut *Node) bool {
	before := beside(bar, -1)
	if signOf(shut) != "⟩" || beside(bar, 1) == shut || before == nil {
		return false
	}
	term := before.Name != "mo" || among(signOf(before), ")]}⟩⋅·…⋯")
	return term && signOf(bracketAround(bar, -1)) != "⟨"
}

// plainBarName: a bar typed as such between two parts in brackets, (A|x), [m|n], ⟨a|b⟩, is heard as "divides"; \mid is a relation and stays.
func plainBarName(bar *Node) string {
	if signOf(bar) == "|" {
		return plainBar
	}
	return ""
}

// mayDivide tells that one small letter or number stands on each side: d divides n. With an index on the brackets, (x|y)_H, they are the
// product of two vectors.
func mayDivide(open, bar, shut *Node) bool {
	left, right := beside(open, 1), beside(bar, 1)
	last := beside(right, 1)
	return beside(left, 1) == bar && scriptCore(last) == scriptCore(shut) && plainFactor(left) && plainFactor(right) &&
		(last == nil || last.Name != "msub" && last.Name != "msubsup")
}

// plainFactor is false where nothing stands: the bar of ⟨0, 0| has nothing behind it (papers2/0412).
func plainFactor(node *Node) bool {
	if node == nil {
		return false
	}
	letter := []rune(plainText(node))
	return node.Name == "mn" || node.Name == "mi" && len(letter) == 1 && unicode.IsLower(letter[0])
}

// colonDivides tells that a colon before the bar divides the set already, {d : d ∣ n}; {f: A → B | …} has a map before the bar.
func colonDivides(open, bar *Node) bool {
	depth, arrow := 0, false
	for node := beside(bar, -1); node != nil && node != open; node = beside(node, -1) {
		switch sign := signOf(scriptCore(node)); {
		case among(sign, ")]}⟩"):
			depth++
		case among(sign, "([{⟨"):
			depth--
		case depth == 0 && isArrow(sign):
			arrow = true
		case depth == 0 && sign == ":":
			return !arrow
		}
	}
	return false
}

func isArrow(sign string) bool { return among(sign, "→⟶↦⟼↪↠") }

// numberAlone tells that one number stands before the bar: 2 divides X, whatever names the brackets.
func numberAlone(open, bar *Node) bool {
	first := beside(open, 1)
	return first != nil && first.Name == "mn" && beside(first, 1) == bar
}

// inRows tells that each side of the bar is one element, a row of its own (setRows): MathCAT then knows the set. A ∣ behind one letter
// "divides" there all the same.
func inRows(open, bar, shut *Node) bool {
	siblings := bar.Parent.Elements()
	at := slices.Index(siblings, bar)
	if at < 2 || at+2 >= len(siblings) || siblings[at-2] != open || siblings[at+2] != shut {
		return false
	}
	return signOf(bar) == "|" || siblings[at-1].Name == "mrow"
}

// enclosing is the bracket around the bar on one side of it, nil when there is another bar on the way.
func enclosing(bar *Node, step int) *Node { return bracketBeyond(bar, step, false) }

// bracketAround is that bracket whatever bars are on the way.
func bracketAround(bar *Node, step int) *Node { return bracketBeyond(bar, step, true) }

func bracketBeyond(bar *Node, step int, barsToo bool) *Node {
	opening, closing := "([{⟨", ")]}⟩"
	if step > 0 {
		opening, closing = closing, opening
	}
	depth := 0
	for node := beside(bar, step); node != nil; node = beside(node, step) {
		sign := signOf(scriptCore(node))
		switch {
		case among(sign, closing):
			depth++
		case among(sign, opening) && depth == 0:
			return scriptCore(node)
		case among(sign, opening):
			depth--
		case depth == 0 && !barsToo && among(sign, "|∣‖"):
			return nil
		}
	}
	return nil
}

// scriptCore is the element that carries the scripts and boxes of a node, the node itself without any.
func scriptCore(node *Node) *Node {
	for node != nil && baseWrapper(node) {
		node = node.Elements()[0]
	}
	return node
}

// namesFunction tells that a bracket behind the node holds the arguments of a letter or a word (P, E, Pr, p with an index).
func namesFunction(node *Node) bool {
	if node == nil {
		return false
	}
	if signOf(node) == "\u2061" {
		node = beside(node, -1)
	}
	if node == nil {
		return false
	}
	core := scriptCore(node)
	text := strings.TrimSpace(tokenString(core))
	return (core.Name == "mi" || core.Name == "mo") && text != "" && letterOf(node) != 'I' && strings.IndexFunc(text, func(r rune) bool { return !unicode.IsLetter(r) }) < 0
}

// endsFormula tells that the full stop is the last sign of a formula or of a line of it, where MathCAT names it: in a table, or before a space.
func endsFormula(stop *Node) bool {
	if beside(stop, 1) != nil || insideScript(stop) || signOf(beside(stop, -1)) == "." || beside(stop, -1) == nil {
		return false
	}
	siblings := stop.Parent.Elements()
	return inCell(stop) || siblings[len(siblings)-1] != stop
}

// insideScript tells that a sign stands somewhere in a script.
func insideScript(node *Node) bool {
	for ; node.Parent != nil; node = node.Parent {
		if slices.Contains(speechScripts, node.Parent.Name) && slices.Index(node.Parent.Elements(), node) > 0 {
			return true
		}
	}
	return false
}

func inCell(node *Node) bool {
	for ; node != nil; node = node.Parent {
		if node.Name == "mtd" {
			return true
		}
	}
	return false
}

// scriptedBars sets what stands between an opening bar and a closing one with a script in a row of its own, "C|s|²", as normBars does for
// double bars: MathCAT hears "C divides s; vertical line squared". The script keeps its place, on the closing bar.
func scriptedBars(row *Node) bool {
	children := row.Elements()
	partner := map[*Node]*Node{}
	for _, pair := range barPairs(children) {
		partner[children[pair[1]]] = children[pair[0]]
	}
	result := make([]*Node, 0, len(children))
	changed := false
	for index, child := range children {
		result = append(result, child)
		if !scriptedBar(child, "|") {
			continue
		}
		open := lastBar(result[:len(result)-1])
		if open >= 0 && partner[child] != nil && partner[child] != result[open] {
			continue // the last bar ends an inner length, |∫ |f| dx|²: pairedBars finds both (papers5/1514)
		}
		if open < 0 || open == 0 && index == len(children)-1 || !encloses(result, open) || child.Name == "msub" && namesSet(child.Elements()[1]) && closesPair(result, open) {
			continue
		}
		group := &Node{Name: "mrow", Parent: row}
		group.setElements(slices.Clone(result[open:]))
		result = append(result[:open], group)
		changed = true
	}
	if changed {
		row.setElements(result)
	}
	return changed
}

// closesPair tells that the bar at the place closes one that is open already, |S| + u|_D: an odd number of them stands before it.
func closesPair(nodes []*Node, at int) bool {
	bars := 0
	for _, node := range nodes[:at] {
		if signOf(scriptCore(node)) == "|" {
			bars++
		}
	}
	return bars%2 == 1
}

// lastBar is the place of the last bar without a script, -1 when there is none, or when a bar in a box of its own, \Big|, comes behind it: that
// one is the partner, and pairedBars finds it (papers2/0268, ||∂|^{1/4}Λ|).
func lastBar(nodes []*Node) int {
	for index, node := range slices.Backward(nodes) {
		if signOf(node) == "|" {
			return index
		}
		if barText(node) == "|" {
			return -1
		}
	}
	return -1
}

// encloses tells that the bar at open and the last of the nodes are a pair: they hold one term, no list (a|b, f|_0 has a divisor and a value
// at a place) and no lone operator (|∇|).
func encloses(nodes []*Node, open int) bool {
	inner := nodes[open+1 : len(nodes)-1]
	term := false
	for _, node := range inner {
		if signOf(node) == "," {
			return false
		}
		term = term || node.Name != "mo" && node.Name != "mspace"
	}
	return term && balanced(inner) && fixedInside(nodes[open:])
}

// balanced tells that every bracket among the elements has its partner there.
func balanced(nodes []*Node) bool {
	depth := 0
	for _, node := range nodes {
		switch sign := signOf(scriptCore(node)); {
		case among(sign, "([{⟨"):
			depth++
		case among(sign, ")]}⟩"):
			if depth--; depth < 0 {
				return false
			}
		}
	}
	return depth == 0
}

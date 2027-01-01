package mathexport

import (
	"slices"
	"strings"
)

// applyToArgument writes the sign of a function, U+2061, between a letter and the brackets of its argument where the closing one carries a
// script. MathCAT says "f of x" for f(x) but "f times, open paren x close paren squared" for f(x)², and for d(v, w)^α, B(x)^T and F_a(z)^{-1}
// (decision 215, amendment 2026-12-27). The sign prints nothing. Brackets around one letter, a list or another such function are never those of
// a factor; around a sum or a product they may be, and stay as they are.
func applyToArgument(node *Node) bool {
	if !isFunctionLetter(node) {
		return false
	}
	next, name := beside(node, 1), plainText(scriptCore(node))
	inside, script := scriptedBrackets(next)
	nameLabelsIn(inside)
	if inside == nil || !isArgument(inside) || name == "π" || countsThePower(name, script) || betweenAlike(node, script) || opensSquare(next) && !among(name, "EP") {
		return false
	}
	siblings := node.Parent.Elements()
	at := slices.Index(siblings, node) + 1
	node.Parent.setElements(slices.Insert(slices.Clone(siblings), at, newToken(node.Parent, "mo", functionApplication)))
	return true
}

// nameLabelsIn names the labels of an argument before it is judged, σ^{[i]}(z): the walk comes to its letters only later (papers5/1185).
func nameLabelsIn(argument []*Node) {
	for _, part := range argument {
		readsLabel(part)
	}
}

// betweenAlike tells the a of (σ(z))²a(σ(z))², which is a factor: the same brackets with the same script stand right before it (papers5/1185).
func betweenAlike(letter, script *Node) bool {
	behind := []*Node{}
	for at := beside(letter, 1); at != nil; at = beside(at, 1) {
		if behind = append(behind, at); at == script {
			break
		}
	}
	before := beside(letter, -1)
	for _, mirrored := range slices.Backward(behind) {
		if before == nil || plainText(before) != plainText(mirrored) {
			return false
		}
		before = beside(before, -1)
	}
	return before == nil || !isFunctionLetter(before)
}

// applyResult writes the sign between a function of an argument and the round brackets of the next argument, λ(x)(y) and α(s, t)(v), which
// MathCAT hears as "lambda of x times y".
func applyResult(node *Node) bool {
	next := beside(node, 1)
	if signOf(node) != ")" || slices.Contains(speechScripts, node.Name) || signOf(next) != "(" || !isSecondArgument(insideOf(next)) {
		return false
	}
	inside, depth, open := []*Node{}, 1, beside(node, -1)
	for ; open != nil; open = beside(open, -1) {
		if depth -= bracketStep(open); depth == 0 {
			break
		}
		inside = append(inside, open)
	}
	slices.Reverse(inside)
	if signOf(open) != "(" || !isArgument(inside) {
		return false
	}
	name := beside(open, -1)
	if signOf(name) == functionApplication {
		name = beside(name, -1)
	}
	if name == nil || !isFunctionLetter(name) || plainText(scriptCore(name)) == "π" {
		return false
	}
	for endsBox(node) {
		node = node.Parent
	}
	siblings := node.Parent.Elements()
	at := slices.Index(siblings, node) + 1
	node.Parent.setElements(slices.Insert(slices.Clone(siblings), at, newToken(node.Parent, "mo", functionApplication)))
	return true
}

// endsBox tells that nothing is printed behind the element in the row or box around it, which has no name: a bracket of \bigl stands in a box
// of its own (papers5/1389), and the sign belongs behind the box.
func endsBox(node *Node) bool {
	box := node.Parent
	if !slices.Contains(speechWrappers, box.Name) || box.Has("intent") || box.Has("arg") {
		return false
	}
	siblings := box.Elements()
	return !slices.ContainsFunc(siblings[slices.Index(siblings, node)+1:], func(next *Node) bool { return leafAt(next, 1) != nil })
}

// isSecondArgument: a list of terms with brackets of their own is a vector rather, b(t)(X(t), Y(t)).
func isSecondArgument(parts []*Node) bool {
	sign := func(signs string) bool {
		return slices.ContainsFunc(parts, func(part *Node) bool { return among(signOf(scriptCore(part)), signs) })
	}
	return isArgument(parts) && !(sign(",;") && sign("([{⟨"))
}

// insideOf is what stands between a bracket and the one that closes it, which may carry a script.
func insideOf(open *Node) []*Node {
	inside, depth := []*Node{}, 1
	for at := beside(open, 1); at != nil; at = beside(at, 1) {
		if depth += bracketStep(at); depth == 0 {
			return inside
		}
		inside = append(inside, at)
	}
	return nil
}

// opensSquare tells the square brackets of a ring, k[X]^G, which hold an argument only behind an E or a P.
func opensSquare(open *Node) bool {
	if slices.Contains(speechScripts, open.Name) {
		if fence, inside := betweenBrackets(open.Elements()[0]); fence != nil {
			open = beside(inside[0], -1)
		}
	}
	return signOf(open) == "["
}

// isFunctionLetter tells one letter, perhaps with an index, an accent, primes or a label; a letter with a power is a factor or has a name of
// its own from MathCAT.
func isFunctionLetter(node *Node) bool {
	for slices.Contains(speechScripts, node.Name) {
		parts := node.Elements()
		if raisesPower(node, parts) && !strings.Contains(node.Get("intent"), ",_super") {
			return false
		}
		node = parts[0]
	}
	core := labelledLetter(node)
	return core != nil && core.Name == "mi" && isLetter(core)
}

// raisesPower tells a raised part that is more than primes, stars and daggers.
func raisesPower(node *Node, parts []*Node) bool {
	return (node.Name == "msup" || node.Name == "msubsup") &&
		slices.ContainsFunc(flatParts(parts[len(parts)-1]), func(mark *Node) bool { return !among(plainText(mark), "′″‴∗⋆*†‡") })
}

// countsThePower tells the n of n(f(x))^{n-1}, which is a factor: the exponent of the brackets has the letter too.
func countsThePower(name string, script *Node) bool {
	if script.Name != "msup" && script.Name != "msubsup" {
		return false
	}
	parts := script.Elements()
	exponent := parts[len(parts)-1]
	return slices.ContainsFunc(append(exponent.Descendants(), exponent), func(part *Node) bool { return part.Name == "mi" && plainText(part) == name })
}

// scriptedBrackets is what stands between a bracket and the closing one that carries a script, or in a group in brackets that does, and the
// element with the script; nil for anything else.
func scriptedBrackets(open *Node) (inside []*Node, script *Node) {
	if open == nil {
		return nil, nil
	}
	if slices.Contains(speechScripts, open.Name) {
		if fence, group := betweenBrackets(open.Elements()[0]); fence != nil && among(signOf(beside(group[0], -1)), "([") {
			return flatRow(group), open
		}
		return nil, nil
	}
	if !among(signOf(open), "([") {
		return nil, nil
	}
	depth := 1
	for at := beside(open, 1); at != nil; at = beside(at, 1) {
		if depth += bracketStep(at); depth > 0 {
			inside = append(inside, at)
			continue
		}
		if len(inside) > 0 && slices.Contains([]string{"msub", "msup", "msubsup"}, at.Name) && speechPairs[signOf(open)] == signOf(scriptCore(at)) {
			return inside, at
		}
		return nil, nil
	}
	return nil, nil
}

func flatRow(nodes []*Node) []*Node {
	parts := []*Node{}
	for _, node := range nodes {
		parts = append(parts, flatParts(node)...)
	}
	return parts
}

// isArgument tells that brackets around these parts hold an argument: one letter, word or number, a list, a pair with one bar, p(x|y), or a
// function of such an argument.
func isArgument(parts []*Node) bool {
	parts = slices.DeleteFunc(slices.Clone(parts), func(part *Node) bool { return signOf(part) == functionApplication })
	if len(parts) == 0 {
		return false
	}
	if len(parts) == 1 {
		return isArgumentLetter(parts[0]) || parts[0].Name == "mn"
	}
	depth, bars := 0, 0
	for at, part := range parts {
		depth += bracketStep(part)
		if depth > 0 {
			continue
		}
		sign := signOf(part)
		if among(sign, ",;") && at > 0 && at < len(parts)-1 {
			return true
		}
		if among(signOf(scriptCore(part)), "|∣∥‖") { // also one with an exponent, a + |x|^2
			bars++
			if at == 0 || at == len(parts)-1 {
				bars++
			}
		}
	}
	return bars == 1 || len(parts) > 3 && isFunctionLetter(parts[0]) && isBracketed(parts[1:]) && isArgument(parts[2:len(parts)-1])
}

// isBracketed tells that the first and the last part are the brackets of one pair.
func isBracketed(parts []*Node) bool {
	depth := 0
	for at, part := range parts {
		if depth += bracketStep(part); depth == 0 {
			return at == len(parts)-1 && among(signOf(parts[0]), "([")
		}
	}
	return false
}

// isArgumentLetter tells a letter or a word with no power: a(x²)³ may be a product. An e carries one.
func isArgumentLetter(node *Node) bool {
	for slices.Contains(speechScripts, node.Name) {
		parts := node.Elements()
		if raisesPower(node, parts) {
			return false
		}
		node = parts[0]
	}
	core := labelledLetter(node)
	return core != nil && (core.Name == "mi" || core.Name == "mtext")
}

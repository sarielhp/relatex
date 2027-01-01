package mathexport

import (
	"slices"
	"strings"
)

// The bar of a condition where other bars, braces or indices stand beside it (decision 215, amendment 2026-12-27).

// opensExpectation tells that a brace opens the argument of an E or a P, and no set: P{x | x ∈ S} is a projection or a set of sets.
func opensExpectation(brace *Node) bool {
	if signOf(brace) != "{" || !takesExpectation(beside(brace, -1)) {
		return false
	}
	first := beside(brace, 1)
	bar := beside(first, 1)
	again := beside(bar, 1)
	letter := letterOf(first)
	return !among(signOf(bar), "|∣:") || letter == 0 || letter != letterOf(again) || !among(signOf(beside(again, 1)), "∈")
}

// isExpectedCondition tells that a bar in the brackets behind an E or a P is the condition, also where lengths stand beside it, E{|X|² | Y}: all
// other bars pair up on both sides of it, and it is the only one of which that is true.
func isExpectedCondition(bar *Node) bool {
	open, shut := bracketAround(bar, -1), bracketAround(bar, 1)
	if open == nil || shut == nil || !slices.Contains([]string{"()", "[]", "{}"}, signOf(open)+signOf(shut)) ||
		!takesExpectation(beside(open, -1)) || signOf(open) == "{" && !opensExpectation(open) || numberAlone(open, bar) {
		return false
	}
	inside := levelBetween(open, shut)
	if barsIn(inside, "|∣‖") == 1 {
		return inside[0] != bar && inside[len(inside)-1] != bar
	}
	found := []*Node{}
	for at, node := range inside {
		if among(signOf(node), "|∣") && dividesBars(inside, at) {
			found = append(found, node)
		}
	}
	return len(found) == 1 && found[0] == bar
}

// levelBetween are the elements between two brackets that no other bracket among them holds, with those brackets.
func levelBetween(open, shut *Node) []*Node {
	inside, depth := []*Node{}, 0
	for node := beside(open, 1); node != nil && scriptCore(node) != shut; node = beside(node, 1) {
		sign := signOf(scriptCore(node))
		if among(sign, ")]}⟩") {
			depth--
		}
		if depth == 0 {
			inside = append(inside, node)
		}
		if among(sign, "([{⟨") {
			depth++
		}
	}
	return inside
}

// dividesBars tells that all bars on each side of a place pair up, and that a part can end before it and one begin behind it.
func dividesBars(nodes []*Node, at int) bool {
	if at == 0 || at == len(nodes)-1 {
		return false
	}
	for _, side := range [][]*Node{nodes[:at], nodes[at+1:]} {
		if barsIn(side, "|∣")%2 == 1 || barsIn(side, "‖")%2 == 1 {
			return false
		}
	}
	before, after := signOf(nodes[at-1]), signOf(nodes[at+1])
	return (before == "" || among(before, ")]}⟩|∣‖!")) && (after == "" || among(after, "([{⟨|∣‖−¬∃∀"))
}

// barsIn counts the bars of a kind among the nodes.
func barsIn(nodes []*Node, kind string) int {
	count := 0
	for _, node := range nodes {
		if among(signOf(scriptCore(node)), kind) {
			count++
		}
	}
	return count
}

// isIndexCondition tells that a bar in the index of a letter is a condition, P_{Y|X}: an equation follows (c = s), or a range or a step of time
// stands on both sides, or the letters are those of variables. A divisor below a sum, a place over another (w | v) and a set are none.
func isIndexCondition(bar *Node) bool {
	row := bar
	for row.Parent != nil && slices.Contains(speechWrappers, row.Parent.Name) {
		row = row.Parent
	}
	script := row.Parent
	if script == nil || (script.Name != "msub" && script.Name != "msubsup") || script.Elements()[1] != row {
		return false
	}
	left, right := indexSide(bar, -1), indexSide(bar, 1)
	letter := letterOf(script.Elements()[0])
	if len(left) == 0 || len(right) == 0 || letter == 0 || enclosing(bar, -1) != nil || enclosing(bar, 1) != nil {
		return false
	}
	if printedText(flatParts(script.Elements()[0])) == "𝔼" {
		letter = 'P' // the mean of Y given X, 𝔼_{Y|X}
	}
	equation := len(right) > 1 && signOf(right[1]) == "="
	return equation || holdsSign(left, ":") && holdsSign(right, ":") || stepOfTime(left, right) ||
		ofVariables(letter, letterOf(left[len(left)-1]), letterOf(right[0]))
}

// isIndependenceCondition tells that a bar is the only one behind a sign of independence, X ⫫ Y | Z and X ⫫ Y, Z | W.
func isIndependenceCondition(bar *Node) bool {
	independent, listed := false, false
	for _, step := range []int{-1, 1} {
		depth := 0
		for node := beside(bar, step); node != nil; node = beside(node, step) {
			if depth += step * bracketStep(node); depth < 0 {
				break
			}
			if depth == 0 && among(signOf(scriptCore(node)), "|∣‖") {
				return false
			}
			if step < 0 && depth == 0 && !independent {
				independent = signOf(scriptCore(node)) == "⫫"
				listed = listed || !independent && among(signOf(node), ",;")
			}
		}
	}
	divides := listed && plainFactor(beside(bar, -1)) && plainFactor(beside(bar, 1)) // X ⫫ Y, d | n
	return independent && beside(bar, 1) != nil && !divides
}

// isDrawnCondition tells the only bar in front of a distribution, s | y ∼ 𝒩(y, 1) (papers4/1003), in the bracket both stand in.
func isDrawnCondition(bar *Node) bool {
	if beside(bar, -1) == nil || slices.ContainsFunc(besideInBracket(bar, -1), anyBar) {
		return false
	}
	behind := besideInBracket(bar, 1)
	at := slices.IndexFunc(behind, func(node *Node) bool {
		return among(signOf(scriptCore(node)), "∼|∣‖=≠<>≤≥∈∉⊂⊆→↦⇒")
	})
	return at > 0 && signOf(behind[at]) == "∼" && tildeName(behind[at]) == drawnFrom && !slices.ContainsFunc(behind, anyBar)
}

func anyBar(node *Node) bool { return among(signOf(scriptCore(node)), "|∣‖") }

// besideInBracket are the elements on one side of a sign, up to the bracket around it, without what stands in brackets of their own.
func besideInBracket(sign *Node, step int) []*Node {
	found, depth := []*Node{}, 0
	for node := beside(sign, step); node != nil; node = beside(node, step) {
		outside := depth == 0
		if depth += step * bracketStep(node); depth < 0 {
			break
		}
		if outside && depth == 0 {
			found = append(found, node)
		}
	}
	return found
}

// ofVariables tells that a letter with the index a | b is the probability, the density, the entropy or the channel of a given b. A divisor d of
// n, a field L over K and a map of X restricted to U look alike.
func ofVariables(letter, a, b rune) bool {
	if strings.ContainsRune("PpQq", letter) {
		return a != 'd' && (a == 0 || b == 0 || !strings.ContainsRune("EFKL", a) || !strings.ContainsRune("EFKL", b))
	}
	return a != 0 && b != 0 && strings.ContainsRune("fFgGhHWΣσμ", letter) && strings.ContainsRune("WXYZ", a) && strings.ContainsRune("WXYZ", b)
}

// indexSide are the elements on one side of a bar, from it to the end of the index; nil when another bar is among them.
func indexSide(bar *Node, step int) []*Node {
	side := []*Node{}
	for node := beside(bar, step); node != nil; node = beside(node, step) {
		if among(signOf(scriptCore(node)), "|∣‖") {
			return nil
		}
		side = append(side, node)
	}
	return side
}

func holdsSign(nodes []*Node, signs string) bool {
	return slices.ContainsFunc(nodes, func(node *Node) bool { return among(signOf(node), signs) })
}

// stepOfTime tells that an index has one letter on both sides and a step between them: t | t − 1, t + 1 | t.
func stepOfTime(left, right []*Node) bool {
	letter := letterOf(left[len(left)-1])
	return letter != 0 && letter == letterOf(right[0]) && (holdsSign(left, "+−") || holdsSign(right, "+−"))
}

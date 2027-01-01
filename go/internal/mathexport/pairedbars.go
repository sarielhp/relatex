package mathexport

import (
	"slices"
	"strings"
)

// pairedBars sets each length, |f(x) − f(y)|, in a row of its own where it has something beside it: MathCAT then hears "the absolute value
// of", and without the row, before a letter or behind an integral, "vertical line, f of x minus f of y, divides, cap k" (decision 215,
// amendment 2026-12-27). It reports whether it added a row.
func pairedBars(row *Node) bool {
	children := row.Elements()
	printed := withoutBarRows(children)
	asPrinted := map[*Node]*Node{}
	for _, pair := range barPairs(printed) {
		asPrinted[printed[pair[0]]] = printed[pair[1]]
	}
	changed := false
	for _, pair := range barPairs(children) {
		open, shut := pair[0], pair[1]
		if open == 0 && shut == len(children)-1 || asPrinted[children[open]] != children[shut] || slices.ContainsFunc(children[open:shut+1], growsWithRow) {
			continue
		}
		wrap(row, children[open], children[shut])
		changed = true
	}
	return changed
}

// withoutBarRows is the elements with those of each row around two bars, |s|², in place of the row: a bar in |b|c|²| may belong to either
// length, and such a row does not decide it.
func withoutBarRows(children []*Node) []*Node {
	printed := make([]*Node, 0, len(children))
	for _, child := range children {
		inner := child.Elements()
		if child.Name == "mrow" && len(inner) > 2 && !placeholderRow(child) && fenceSign(inner[0]) == "|" && fenceSign(inner[len(inner)-1]) == "|" {
			printed = append(printed, withoutBarRows(inner)...)
			continue
		}
		printed = append(printed, child)
	}
	return printed
}

// barPairs finds the lengths among the elements of a row, an inner one before the one around it. The bars between the same two brackets are
// read together: when they do not all pair up, but for one that divides a set or states a condition, none of them does.
func barPairs(children []*Node) [][2]int {
	type level struct {
		bracket string
		at      []int
	}
	levels := []level{{}}
	pairs := [][2]int{}
	shut := func() {
		last := levels[len(levels)-1]
		if last.bracket != "⟨" {
			pairs = append(pairs, levelPairs(children, last.at)...)
		}
		levels = levels[:len(levels)-1]
	}
	for i, child := range children {
		if child.Name == "mspace" {
			continue
		}
		sign := fenceSign(child)
		if among(sign, closingFences) {
			shut()
			if len(levels) == 0 {
				levels = []level{{}}
			}
		}
		last := &levels[len(levels)-1]
		last.at = append(last.at, i)
		if among(sign, openingFences) {
			levels = append(levels, level{bracket: sign})
		}
	}
	for len(levels) > 0 {
		shut()
	}
	slices.SortStableFunc(pairs, func(a, b [2]int) int { return a[1] - a[0] - b[1] + b[0] })
	return withoutNorms(children, pairs)
}

// withoutNorms leaves out the bars of a norm typed as four of them, ||x||: MathCAT hears "magnitude of x" without a row.
func withoutNorms(children []*Node, pairs [][2]int) [][2]int {
	next := func(at, step int) int {
		at += step
		for children[at].Name == "mspace" {
			at += step
		}
		return at
	}
	inNorm := map[[2]int]bool{}
	for _, pair := range pairs {
		if inner := [2]int{next(pair[0], 1), next(pair[1], -1)}; slices.Contains(pairs, inner) {
			inNorm[pair], inNorm[inner] = true, true
		}
	}
	return slices.DeleteFunc(pairs, func(pair [2]int) bool { return inNorm[pair] })
}

const (
	openingFences = "([{⟨⌊⌈"
	closingFences = ")]}⟩⌋⌉"
	// lengthless are the signs that no length holds: its bars belong to two conditions, a|b ⇒ a|c, or to a list.
	lengthless = ",;:=≠<>≤≥≦≧⩽⩾≪≫∈∉∋⊂⊆⊊⊃⊇∼≃≈≅≡→←↔⟶⟵⇒⇐⇔⟹⟸⟺↦⟼⊢⊨⊥∣‖"
)

// levelPairs pairs the bars among the elements at the places, nil when they do not come out even. With an odd number of them one divides,
// {x | |x| < 1}, and must be the only one that can.
func levelPairs(children []*Node, at []int) [][2]int {
	bars := []int{}
	for place, i := range at {
		if fenceSign(children[i]) == "|" {
			bars = append(bars, place)
		}
	}
	if len(bars)%2 == 0 {
		return matchBars(children, at, -1)
	}
	var found [][2]int
	ways := 0
	for _, place := range bars {
		if slices.Contains(speechScripts, children[at[place]].Name) || place == 0 || place == len(at)-1 {
			continue
		}
		if pairs := matchBars(children, at, place); pairs != nil {
			found = pairs
			ways++
		}
	}
	if ways != 1 {
		return nil
	}
	return found
}

// matchBars reads the bars from left to right: one with no term before it opens a length, one behind a term ends the open one, and opens
// one when there is none, C|s|. The bar at the divider's place is none of them. A set below a bar restricts what is before it, but below the
// second bar of a norm it names the space, ||f||_{C(ℝ)} (papers/0218).
func matchBars(children []*Node, at []int, divider int) [][2]int {
	open := []int{}
	pairs := [][2]int{}
	behind := false
	for place, i := range at {
		node := children[i]
		scripted := slices.Contains(speechScripts, node.Name)
		switch {
		case place == divider:
			if !behind {
				return nil
			}
			behind = false
		case fenceSign(node) != "|":
			behind = endsTerm(node, behind)
		case !scripted && (!behind || len(open) == 0):
			open = append(open, place)
			behind = false
		case len(open) == 0 || !behind || scripted && fenceSign(children[at[place-1]]) != "|" && namesSet(node.Elements()[len(node.Elements())-1]):
			return nil
		default:
			first := open[len(open)-1]
			if !isLength(children, at[first+1:place]) {
				return nil
			}
			pairs = append(pairs, [2]int{at[first], i})
			open = open[:len(open)-1]
			behind = true
		}
	}
	if len(open) > 0 {
		return nil
	}
	return pairs
}

// endsTerm tells that a term ends with the node, when one stood before it or not.
func endsTerm(node *Node, before bool) bool {
	if sign := fenceSign(node); sign != "" {
		return among(sign, closingFences)
	}
	core := scriptCore(node)
	switch {
	case core == nil || core.Name != "mo":
		return true
	case among(signOf(core), "!′″"):
		return before
	case signOf(core) == "\u2061":
		return false // the length is what the function is applied to
	case invisibleOperator(core):
		return before
	}
	return false
}

// isLength tells that the elements at the places are one term: no list, no relation, nothing that waits for a factor before it, and
// more than dots.
func isLength(children []*Node, at []int) bool {
	term := false
	for place, i := range at {
		sign := signOf(scriptCore(children[i]))
		if among(sign, lengthless) || place == 0 && among(sign, "+⋅·×") {
			return false
		}
		term = term || sign == "" && strings.Trim(plainText(children[i]), "…⋯⋅·") != "" && children[i].Name != "mspace"
	}
	return term
}

// fence is the bracket or bar that a node prints, the scripts and the box of a sized one, \Big|, left out; nil for any other node.
func fence(node *Node) *Node {
	for node != nil && node.Name != "mo" {
		var inner []*Node
		for _, child := range node.Elements() {
			if child.Name != "mspace" {
				inner = append(inner, child)
			}
		}
		script := slices.Contains(speechScripts, node.Name)
		if len(inner) == 0 || !script && (len(inner) > 1 || !slices.Contains(speechWrappers, node.Name)) {
			return nil
		}
		node = inner[0]
	}
	if node == nil || !among(signOf(node), openingFences+closingFences+"|") {
		return nil
	}
	return node
}

func fenceSign(node *Node) string { return signOf(fence(node)) }

// growsWithRow tells that a node prints a bracket or another sign that is as tall as the row that holds it.
func growsWithRow(node *Node) bool {
	sign := fence(node)
	if sign == nil {
		sign = operatorCore(node)
	}
	if sign == nil || sign.Get("stretchy") == "false" || !among(tokenString(sign), speechStretchy) {
		return false
	}
	return !sign.Has("minsize") || sign.Get("minsize") != sign.Get("maxsize")
}

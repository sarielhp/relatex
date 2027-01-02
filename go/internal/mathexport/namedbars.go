package mathexport

import (
	"slices"
	"unicode"
)

// Bars with an own way to be said that MathCAT spells sign by sign: the norm itself, ‖·‖_X ("double vertical line, dot, double vertical line
// sub X"), and a value at the foot of a grown bar, \left. d/dt f(t) \right|_{t=0} ("vertical line sub t is equal to 0").

// emptyNorms are the names of two bars with nothing but a dot between them.
var emptyNorms = map[string]string{"‖": "_norm,_of,_dot", "|": "_absolute,_value,_of,_dot", "∣": "_absolute,_value,_of,_dot"}

// nameEmptyNorm names two bars around a dot, the closing one perhaps with an index, in a row of their own; a power, ‖·‖², is left as it is.
func nameEmptyNorm(row *Node) bool {
	changed := false
	for _, open := range slices.Clone(row.Elements()) {
		at := slices.Index(row.Elements(), open)
		said := emptyNorms[barOf(open)]
		if at < 0 || said == "" || row.Has("intent") || closesLength(row.Elements()[:at], barOf(open)) {
			continue // in a row made just now, or no bar, or the second one of |a| ⋅ |b|
		}
		three := slices.DeleteFunc(slices.Clone(row.Elements()[at:]), func(node *Node) bool { return node.Name == "mspace" })
		if len(three) < 3 || !among(signOf(three[1]), "⋅·") || isThreeDots(three[1]) || !isPlaceholder(three[1]) {
			continue
		}
		shut, low := three[2], lowOf(three[2])
		if low != nil {
			shut = shut.Elements()[0]
		}
		if barOf(shut) != barOf(open) || slices.ContainsFunc(three[:3], refersOutside) || slices.ContainsFunc(three[:3], growsWithRow) {
			continue
		}
		if low != nil {
			said += "," + lowerWords(low)
		}
		wrap(row, open, three[2]).SetAttribute("intent", "_("+said+")")
		changed = true
	}
	return changed
}

// closesLength tells that a bar behind these elements ends a length that one of them opens: an odd number of such bars, with a script or
// without, stands before it (papers2/0511, \big|a\big| ⋅ |b|).
func closesLength(before []*Node, bar string) bool {
	bars := 0
	for _, node := range before {
		if barOf(scriptCore(node)) == bar {
			bars++
		}
	}
	return bars%2 == 1
}

// barOf is the one sign that the rows and boxes of an element hold, "" for one with a script.
func barOf(node *Node) string {
	parts := flatParts(node)
	if len(parts) != 1 {
		return ""
	}
	return signOf(parts[0])
}

// lowOf is the index of an element that has one and no other script, nil for any other.
func lowOf(node *Node) *Node {
	if node.Name != "msub" || len(flatParts(node.Elements()[1])) == 0 {
		return nil
	}
	return node.Elements()[1]
}

// nameValueAt names a grown bar with something at its foot, the only bar in the part it closes, with the words MathCAT has for a small one:
// "evaluated at", with the two ends of an integral "evaluated at 1 minus the same expression evaluated at 0"; and "restricted to" where the
// foot names a set.
func nameValueAt(node *Node) bool {
	if node.Name != "msub" && node.Name != "msubsup" || node.Has("intent") || slices.ContainsFunc(node.Elements(), refersOutside) {
		return false
	}
	base, low := node.Elements()[0], node.Elements()[1]
	inner := base.Elements()
	if base.Name != "mrow" || base.Has("intent") || len(inner) < 2 || barOf(inner[len(inner)-1]) != "|" || slices.ContainsFunc(inner, growsWithRow) || len(flatParts(low)) == 0 {
		return false
	}
	body, before := inner[:len(inner)-1], []*Node{}
	for _, part := range body {
		before = append(before, partsButRestrictions(part)...)
	}
	if !restrictsTerm(before) || !balanced(before) {
		return false
	}
	name := "_($body,_evaluated,_at,$low)"
	switch {
	case node.Name == "msubsup":
		if !areEnds(low, node.Elements()[2]) {
			return false
		}
		name = "_($body,_evaluated,_at,$high,_minus,_the,_same,_expression,_evaluated,_at,$low)"
		nameArgument("high", node.Elements()[2:])
	case restrictsTo(node, before):
		name = "_($body,_restricted,_to,$low)"
	}
	nameArgument("body", body)
	nameArgument("low", []*Node{low})
	node.SetAttribute("intent", name)
	return true
}

// areEnds tells that the scripts of a bar are where a value is taken from and to: two equations, x=0 and x=1, or two values, 0 and π, −∞ and
// ∞, a and b. Behind a number the upper one may be any value; behind a letter it is a letter, for f|_a² is a square.
func areEnds(low, high *Node) bool {
	from, to := flatParts(low), flatParts(high)
	if len(to) == 0 {
		return false
	}
	equations := func(marks []*Node) int {
		return len(slices.DeleteFunc(slices.Clone(marks), func(mark *Node) bool { return signOf(mark) != "=" }))
	}
	if equations(from) > 0 || equations(to) > 0 {
		return equations(from) == 1 && equations(to) == 1
	}
	if among(signOf(from[0]), "-−") {
		from = from[1:]
	}
	if len(from) != 1 || len(to) != 1 || to[0].Name == "mo" && plainText(to[0]) != "∞" {
		return false
	}
	return from[0].Name == "mn" || plainText(from[0]) == "∞" || isSmall(from[0]) && isSmall(to[0])
}

func isSmall(node *Node) bool { return node.Name == "mi" && unicode.IsLower(letterOf(node)) }

// operatorBetweenStates: the two bars of ⟨a|A|b⟩ are no length, "a, the absolute value of A, b". Both are said as bars, and the operator stands
// in a row with the second one, or MathCAT pairs them all the same.
func operatorBetweenStates(row *Node) bool {
	changed := false
	for at := 0; at < len(row.Elements()); at++ {
		first, second := barsOfOperator(row.Elements(), at)
		if first == nil {
			continue
		}
		for _, bar := range []*Node{first, second} {
			flatParts(bar)[0].SetAttribute("intent", plainBar)
		}
		wrap(row, row.Elements()[slices.Index(row.Elements(), first)+1], second)
		changed = true
	}
	return changed
}

// barsOfOperator are the only two bars of the angles that open at a place: a state ends before the first, and one begins behind the second.
func barsOfOperator(children []*Node, open int) (first, second *Node) {
	if barOf(children[open]) != "⟨" {
		return nil, nil
	}
	depth, bars := 0, []int{}
	shut := slices.IndexFunc(children[open+1:], func(node *Node) bool {
		depth += bracketSteps(node)
		return depth < 0
	}) + open + 1
	if shut == open || signOf(scriptCore(children[shut])) != "⟩" && barOf(children[shut]) != "⟩" || barsIn(partsOf(children[open:shut]), "|∣‖") != 2 {
		return nil, nil
	}
	depth = 0
	for at := open + 1; at < shut; at++ {
		depth += bracketSteps(children[at])
		if depth == 0 && barOf(children[at]) == "|" && !flatParts(children[at])[0].Has("intent") {
			bars = append(bars, at)
		}
	}
	if len(bars) != 2 || bars[1]-bars[0] < 2 || !staysInRow(flatParts(children[bars[1]])[0]) || !standsAlone(children[bars[0]+1:bars[1]]) {
		return nil, nil
	}
	first, second = children[bars[0]], children[bars[1]]
	before, after := beside(first, -1), beside(second, 1)
	ends := signOf(before) == "" || among(signOf(before), ")]}⟩")
	begins := signOf(after) == "" || among(signOf(after), "([{⟨")
	if !ends || !begins {
		return nil, nil
	}
	return first, second
}

// staysInRow tells that a bar without room looks the same in a row of its own: a typed one, and one of a size of its own, \bigr|.
func staysInRow(bar *Node) bool {
	size := bar.Get("minsize")
	return closeBar(bar) || signOf(bar) == "|" && size != "" && size == bar.Get("maxsize") && bar.Get("lspace") == "0" && bar.Get("rspace") == "0"
}

// bracketSteps counts the brackets an element opens and does not shut; \bigl( stands in boxes of its own.
func bracketSteps(node *Node) (steps int) {
	for _, part := range flatParts(node) {
		steps += bracketStep(part)
	}
	return steps
}

// partsOf are the elements that several print side by side.
func partsOf(nodes []*Node) []*Node {
	parts := []*Node{}
	for _, node := range nodes {
		parts = append(parts, flatParts(node)...)
	}
	return parts
}

package mathexport

import (
	"slices"
	"strings"
)

// nameRanges says the scripts behind a pair of brackets as the range they are, "open brace x sub i, close brace from i is equal to 1 to n",
// where MathCAT hears "to the n-th power" (decision 215, amendment 2026-12-27). The lower script is an equation of an index that stands in a
// script between the brackets, so that [F(x)]_{x=a}^b stays the value at two places.
func nameRanges(row *Node) bool {
	changed := false
	for at := 0; at < len(row.Elements()); at++ {
		children := row.Elements()
		node := children[at]
		if node.Name != "msubsup" || node.Has("intent") || slices.ContainsFunc(node.Elements(), refersOutside) {
			continue
		}
		parts := node.Elements()
		if fence, inside := betweenBrackets(parts[0]); fence != nil {
			if rangesOver(signOf(beside(inside[0], -1)), inside, parts[1], parts[2]) && fixedInside(inside) {
				node.SetAttribute("intent", rangeName(inside, parts))
				changed = true
			}
			continue
		}
		open := openingOf(children, at)
		if open < 0 || slices.ContainsFunc(children[open:at], refersOutside) || !rangesOver(signOf(children[open]), children[open+1:at], parts[1], parts[2]) || !fixedInside(children[open:at]) {
			continue
		}
		group := wrap(row, children[open], node)
		group.SetAttribute("intent", rangeName(group.Elements()[1:at-open], parts))
		at, changed = open, true
	}
	return changed
}

// openingOf is the place of the bracket whose partner carries the scripts at the place, -1 for none.
func openingOf(children []*Node, at int) int {
	base := children[at].Elements()[0]
	if !slices.Contains(speechWrappers, base.Name) && base.Name != "mo" || !among(signOf(scriptCore(base)), ")]}") {
		return -1
	}
	depth := -1
	for open := at - 1; open >= 0; open-- {
		if depth += bracketStep(children[open]); depth == 0 {
			if speechPairs[signOf(children[open])] == signOf(scriptCore(base)) && open < at-1 {
				return open
			}
			return -1
		}
	}
	return -1
}

func rangeName(inside, parts []*Node) string {
	bracket := bracketWords["{"]
	switch sign := signOf(beside(inside[0], -1)); sign {
	case "(", "[":
		bracket = bracketWords[sign]
	}
	end := ""
	if len(flatParts(parts[2])) > 1 {
		end = ",_end,_range"
	}
	nameArgument("body", inside)
	nameArgument("low", parts[1:2])
	nameArgument("high", parts[2:3])
	return "_(_open," + bracket + ",$body,_close," + bracket + ",_from,$low,_to,$high" + end + ")"
}

// indexLetters are the letters a sequence in round or square brackets counts with; [F_x]_{x=0}^1 is the value at two places.
const indexLetters = "ijklmnpq"

// rangesOver tells that the lower script begins with letters, "i =" or "i, j =", each of them in a script between the brackets, and that
// the raised one can be an end: no sign, word, transpose or bracket, and no −1.
func rangesOver(open string, inside []*Node, low, high *Node) bool {
	marks := flatParts(low)
	equals := slices.IndexFunc(marks, func(mark *Node) bool { return signOf(mark) == "=" })
	if equals < 1 || equals == len(marks)-1 || !endsRange(open, flatParts(high)) {
		return false
	}
	letters := scriptLetters(inside)
	for _, mark := range marks[:equals] {
		letter := plainText(mark)
		if signOf(mark) == "," {
			continue
		}
		if !isLetter(mark) || mark.Name != "mi" || !slices.Contains(letters, letter) || open != "{" && !among(letter, indexLetters) {
			return false
		}
	}
	return true
}

// scriptLetters are the letters in the lower scripts of the parts, x_i, and those that are a raised one, u^j, but on an e.
func scriptLetters(parts []*Node) []string {
	letters := []string{}
	for _, part := range parts {
		for _, node := range withSelf(part) {
			if node.Name != "msub" && node.Name != "msup" && node.Name != "msubsup" {
				continue
			}
			scripts := node.Elements()[1:]
			if node.Name != "msup" {
				letters = append(letters, lettersIn(scripts[0])...)
			}
			if raised := scripts[len(scripts)-1]; node.Name != "msub" && len(flatParts(raised)) == 1 && plainText(node.Elements()[0]) != "e" {
				letters = append(letters, lettersIn(raised)...)
			}
		}
	}
	return letters
}

func lettersIn(script *Node) []string {
	letters := []string{}
	for _, mark := range withSelf(script) {
		if mark.Name == "mi" {
			letters = append(letters, plainText(mark))
		}
	}
	return letters
}

func endsRange(open string, high []*Node) bool {
	if len(high) == 0 || inBracketsWhole(high) {
		return false
	}
	first := high[0]
	text := plainText(first)
	if first.Name == "mo" && text != "∞" || first.Name == "mtext" || len(high) > 1 {
		return first.Name != "mo" && first.Name != "mtext"
	}
	if first.Name == "mn" {
		return open == "{" || text != "2"
	}
	return text == "∞" || isLetter(first) && printedText(high) != "T"
}

// nameRestriction says a bar with a set at its foot as "restricted to": u|_{∂D}, where MathCAT hears "evaluated at". The bar closes no pair,
// |S|_{∂D}; behind a bracket or before one MathCAT would put a "times" beside the name.
func nameRestriction(row *Node) bool {
	changed := false
	for at, node := range row.Elements() {
		if node.Name != "msub" || node.Has("intent") || signOf(scriptCore(node)) != "|" || slices.ContainsFunc(node.Elements(), refersOutside) {
			continue
		}
		before, behind := []*Node{}, []*Node{}
		for index, other := range row.Elements() {
			switch {
			case index < at:
				before = append(before, partsButRestrictions(other)...)
			case index > at:
				behind = append(behind, flatParts(other)...)
			}
		}
		if !restrictsTerm(before) || !restrictsTo(node, before) || len(behind) > 0 && bracketStep(behind[0]) > 0 {
			continue
		}
		nameArgument("low", node.Elements()[1:2])
		wrap(row, node, node).SetAttribute("intent", restrictedName)
		changed = true
	}
	return changed
}

const restrictedName = "_(_restricted,_to,$low)"

// partsButRestrictions are the parts printed side by side; a restriction is one of them, its bar is no half of a pair.
func partsButRestrictions(node *Node) []*Node {
	if node.Get("intent") == restrictedName {
		return []*Node{node}
	}
	if !slices.Contains(speechWrappers, node.Name) {
		return flatParts(node)
	}
	parts := []*Node{}
	for _, child := range node.Elements() {
		parts = append(parts, partsButRestrictions(child)...)
	}
	return parts
}

// restrictsTerm tells that the parts end with a term or a closing bracket, no sign, and leave no bar open in the bracket they end in.
func restrictsTerm(before []*Node) bool {
	if len(before) == 0 {
		return false
	}
	last := before[len(before)-1]
	if last.Get("intent") != restrictedName && bracketStep(last) >= 0 &&
		(last.Name == "mo" || bracketStep(last) > 0 || among(signOf(scriptCore(last)), "|∣‖")) {
		return false
	}
	depth, bars := 0, 0
	for _, part := range slices.Backward(before) {
		if part.Get("intent") == restrictedName {
			continue
		}
		if depth += bracketStep(part); depth > 0 {
			break
		}
		if depth == 0 && among(signOf(scriptCore(part)), "|∣‖") {
			bars++
		}
	}
	return bars%2 == 0
}

// namesSet tells that a script shows a set: a boundary, a pair of braces, an interval in square brackets, a double-struck letter, the spectrum
// of a ring, the group of a field, the points of a group over a field, P(F) (papers3/0765), or sets joined by a sign of sets. One capital may be a point or a value, df|_P; a pair in round brackets is a point, f(x, y)|_{(0,0)}.
func namesSet(low *Node) bool {
	marks := flatParts(low)
	if len(marks) == 0 || isList(marks) || slices.ContainsFunc(marks, func(mark *Node) bool { return among(signOf(mark), "=→<>≤≥≠∈") }) {
		return false
	}
	first := plainText(marks[0])
	switch {
	case first == "∂":
		core := scriptCore(marks[min(1, len(marks)-1)])
		return len(marks) > 1 && isLetter(core) && strings.ToUpper(plainText(core)) == plainText(core)
	case first == "Spec":
		return len(marks) > 1 // the points of a ring
	case first == "[" || first == "{":
		return inBracketsWhole(marks) && (first == "{" || isList(marks[1:len(marks)-1]))
	case pointsOverField(marks):
		return true
	case len(marks) == 1:
		return isFieldGroup(marks[0]) || marks[0].Name == "mi" && among(printedText(marks), "ℂℍℕℙℚℝℤ𝔸𝔹𝔻𝔼𝔽𝔾𝕀𝕁𝕂𝕃𝕄𝕆𝕊𝕋𝕌𝕍𝕎𝕏𝕐")
	}
	return slices.ContainsFunc(marks, func(mark *Node) bool { return among(signOf(mark), "∩∪×∖") })
}

// pointsOverField tells a capital in front of a field in round brackets, P(F) or G(ℚ): the points of a group over it. T(K) may be a value.
func pointsOverField(marks []*Node) bool {
	if len(marks) != 4 || signOf(marks[1]) != "(" || signOf(marks[3]) != ")" {
		return false
	}
	group, field := scriptCore(marks[0]), scriptCore(marks[2])
	name := plainText(group)
	return isLetter(group) && strings.ToLower(name) != name && (printedText([]*Node{field}) == "𝐹" || among(printedText([]*Node{field}), "ℚℝℂ"))
}

// isFieldGroup tells the Galois, Weil or inertia group of a field, G_F or I_{F_v}, by the letters used for fields, or by a place
// of the field, G_{E_v}. Any other such letter
// may be a value: the temperature T_H, the constant G_N, the current I_C.
func isFieldGroup(node *Node) bool {
	parts := node.Elements()
	if node.Name != "msub" && node.Name != "msubsup" || !among(plainText(parts[0]), "GWI") {
		return false
	}
	field := flatParts(parts[1])
	if len(field) > 1 && signOf(field[0]) == "(" {
		field = field[1:]
	}
	return len(field) > 0 && (isCompletion(field[0]) || among(plainText(scriptCore(field[0])), "FKL") || printedText([]*Node{scriptCore(field[0])}) == "ℚ")
}

// isCompletion tells a field at one of its places, E_v or M_w, by the letters used for places.
func isCompletion(field *Node) bool {
	if field.Name != "msub" && field.Name != "msubsup" {
		return false
	}
	letter, place := plainText(field.Elements()[0]), printedText(flatParts(field.Elements()[1])[:min(1, len(flatParts(field.Elements()[1])))])
	return among(letter, "EFKLM") && among(strings.TrimSpace(place), "𝑣𝑤𝑢𝔭𝔮vwu")
}

// isValueAt tells that a fraction stands before what may be the group of a field: dA/dt|_{G_F} is a derivative at a value.
func isValueAt(before []*Node, low *Node) bool {
	marks := flatParts(low)
	return len(before) > 0 && before[len(before)-1].Name == "mfrac" && len(marks) == 1 && isFieldGroup(marks[0])
}

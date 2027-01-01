package mathexport

import "slices"

// setRows sets the two sides of the one bar or colon in a pair of braces in rows of their own, {<row>x ∈ S</row> | <row>f(x) = 0</row>}: MathCAT
// then hears "the set of all x in S such that f of x is equal to 0", and without them "the set x is a member of S, divides, f of x" as soon as
// a side has more than one relation (decision 215, amendment 2026-12-27). It reports whether it added a row. Nothing looks different: a side
// whose signs would be spaced or stretched otherwise in a row of its own stays as it is.
func setRows(row *Node) bool {
	changed := false
	for index := 0; index < len(row.Elements()); index++ {
		children := row.Elements()
		if signOf(children[index]) != "{" || opensExpectation(children[index]) {
			continue
		}
		bar, shut := builderParts(children, index)
		if bar < 0 {
			continue
		}
		left, right := children[index+1:bar], children[bar+1:shut]
		if !standsAlone(left) || !standsAlone(right) {
			continue
		}
		if len(left) == 1 && len(right) == 1 {
			continue
		}
		result := slices.Clone(children[:index+1])
		result = append(result, inRow(row, left), children[bar], inRow(row, right))
		row.setElements(append(result, children[shut:]...))
		changed = true
	}
	return changed
}

func inRow(row *Node, part []*Node) *Node {
	if len(part) == 1 {
		return part[0]
	}
	group := &Node{Name: "mrow", Parent: row}
	group.setElements(slices.Clone(part))
	return group
}

// builderParts are the places of the sign that divides a set and of the closing brace that belong to the brace at open; -1 for a brace of any
// other kind. A colon divides it before a bar does, {d : d ∣ n}, unless it belongs to a map, {f: A → B | …}.
func builderParts(children []*Node, open int) (bar, shut int) {
	bar, colon, depth, arrow := -1, -1, 0, false
	for i := open + 1; i < len(children); i++ {
		sign := signOf(scriptCore(children[i]))
		switch {
		case among(sign, "([{⟨"):
			depth++
		case sign == "}" && depth == 0:
			if colon >= 0 && (bar < 0 || colon < bar && !arrow) {
				return builderOf(children, open, colon, i, bar >= 0)
			}
			return builderOf(children, open, bar, i, true)
		case among(sign, ")]}⟩"):
			depth--
		case depth > 0:
		case among(sign, "|∣‖") && bar >= 0:
			return -1, -1 // two bars: a length
		case bar < 0 && colon >= 0 && isArrow(sign):
			arrow = true
		case among(sign, "|∣"):
			bar = i
		case sign == ":" && colon < 0:
			colon = i
		}
	}
	return -1, -1
}

// builderOf accepts a sign with something on both sides; a colon also needs a relation behind it, or a bar: {f: A → B} is a map.
func builderOf(children []*Node, open, middle, shut int, hasBar bool) (bar, end int) {
	if middle <= open+1 || middle+1 >= shut || children[middle].Name != "mo" {
		return -1, -1
	}
	if !hasBar && !slices.ContainsFunc(children[middle+1:shut], func(node *Node) bool { return among(signOf(node), "=<>≤≥∈≠⩽⩾⊂⊆") }) {
		return -1, -1
	}
	return middle, shut
}

// standsAlone tells that the elements look the same in a row of their own: none of them stretches, and no operator at an end takes the space
// of another form.
func standsAlone(part []*Node) bool {
	for i, node := range part {
		core := scriptCore(node)
		if core.Name != "mo" {
			continue
		}
		bracket := among(signOf(core), "()[]{}⟨⟩|∣‖")
		if bracket && core.Get("stretchy") != "false" {
			return false
		}
		if (i == 0 || i == len(part)-1) && !bracket && (!core.Has("lspace") || !core.Has("rspace")) {
			return false
		}
	}
	return balanced(part)
}

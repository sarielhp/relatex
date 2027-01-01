package mathexport

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Double-struck letters made by hand (decision 114, amendment 2026-12-28): I\!\!R, {\rm I\!N}, 1\!\!1 and 1\hskip-2.5pt{\rm l} print
// two signs pushed together that stand for ℝ, ℕ and 𝟙. A reader hears "cap i cap r squared". The two signs stay as they are printed,
// in a row whose name is the letter they make: "double struck R squared".

const (
	// struckStem are the letters an I in front of them makes double-struck: those with a stem of their own at the left.
	struckStem = "BDEFHKLMNPR"
	// struckOne are the signs that make a double-struck one behind a 1.
	struckOne = "1lI"
	// minStruckBack is how far, in em, the second sign is pulled back at least: \! is 0.167 em.
	minStruckBack = 0.12
)

// struckNames hands out the argument names of the scripted letters of a formula: speech-d1, speech-d2... letters counts all it named.
type struckNames struct{ next, letters int }

func nameStruckLetters(node *Node, names *struckNames) {
	for _, child := range node.Elements() {
		nameStruckLetters(child, names)
	}
	if !slices.Contains(speechRows, node.Name) {
		return
	}
	for start := 0; start < len(node.Elements()); start++ {
		nameStruckLetter(node, start, names)
	}
}

// nameStruckLetter puts the pair that begins at a place of a row, if there is one, into a row of its own with the letter's name.
func nameStruckLetter(row *Node, start int, names *struckNames) {
	parts := row.Elements()
	stem := plainToken(parts[start])
	end := pulledBackTo(parts, start)
	if stem != "I" && stem != "1" || end < 0 || start > 1 && pulledBackTo(parts, start-2) == start && plainToken(parts[start-2]) != "" {
		return
	}
	letter := scriptBase(parts[end])
	text := plainToken(letter)
	if text == "" || stem == "I" && !strings.Contains(struckStem, text) || stem == "1" && !strings.Contains(struckOne, text) ||
		letter == parts[end] && (signFollows(parts, end) || isFactor(parts, start, end)) { // I\!P\!R is an abbreviation (papers/0074)
		return
	}
	group := &Node{Name: "mrow", Prefix: row.Prefix, Parent: row}
	switch spoken := struckName(stem, text, row, parts[end], len(parts) == end-start+1); {
	case letter == parts[end]:
		group.SetAttribute("intent", spoken)
	default:
		names.next++
		name := "speech-d" + strconv.Itoa(names.next)
		group.SetAttribute("intent", "$"+name)
		parts[end].SetAttribute("arg", name)
		letter.SetAttribute("intent", spoken)
	}
	names.letters++
	group.setElements(parts[start : end+1])
	named := []*Node{group}
	if stem == "I" && letter == parts[end] && end+1 < len(parts) && opensArgument(parts[end+1]) {
		named = append(named, newToken(row, "mo", functionApplication)) // I\!B(u): "double struck B of u", as of a B by itself
	}
	row.setElements(slices.Concat(parts[:start], named, parts[end+1:]))
}

// isFactor tells whether an italic I and R, one \! apart, are a current and a resistance, V = I\!R: they stand behind a letter, a number
// or a sign that numbers have. The letter ℝ stands behind ∈ or →, or by itself, and is most often set with \!\! or upright.
func isFactor(parts []*Node, start, end int) bool {
	if tokenString(parts[start]) != "𝐼" || tokenString(parts[end]) != "𝑅" || end-start > 2 {
		return false
	}
	for start--; start >= 0; start-- {
		if parts[start].Name == "mspace" || invisibleOperator(parts[start]) {
			continue
		}
		return parts[start].Name != "mo" || among(signOf(parts[start]), "=≠≈≃≡≤≥<>+−-±·⋅∗∝/")
	}
	return false
}

// struckName is the name of the letter two signs make. A one with a subscript is the indicator function, as in speechIndicator: the
// subscript is at its second sign, or at the row that holds nothing else.
func struckName(stem, text string, row, last *Node, alone bool) string {
	if stem == "I" {
		return "double-struck-" + text
	}
	holder := last
	if alone && last.Name != "msub" && last.Name != "msubsup" {
		for holder = row; holder.Parent != nil && holder.Parent.Name == "mrow" && len(holder.Parent.Elements()) == 1; {
			holder = holder.Parent
		}
		if holder.Parent == nil || holder.Parent.Elements()[0] != holder {
			return "double-struck-1"
		}
		holder = holder.Parent
	}
	if holder.Name == "msub" || holder.Name == "msubsup" {
		return indicatorIntent
	}
	return "double-struck-1"
}

// opensArgument is whether an element is or begins with an opening parenthesis.
func opensArgument(node *Node) bool {
	for node.Name == "mrow" && len(node.Elements()) > 0 {
		node = node.Elements()[0]
	}
	return node.Name == "mo" && tokenString(node) == "("
}

// signFollows is whether a third sign is pushed against the one at a place.
func signFollows(parts []*Node, place int) bool {
	next := pulledBackTo(parts, place)
	return next >= 0 && plainToken(scriptBase(parts[next])) != ""
}

// pulledBackTo is the place of the element that negative spaces pull back over the one at a place, -1 when there is none.
func pulledBackTo(parts []*Node, place int) int {
	back := 0.0
	next := place + 1
	for next < len(parts) && parts[next].Name == "mspace" && compensatingSpace(parts[next]) {
		back += pulledBackBy(parts[next])
		next++
	}
	if next >= len(parts) || back < minStruckBack {
		return -1
	}
	return next
}

// negativeWidth is a negative space as the document has it, and the tagged PDF.
var negativeWidth = regexp.MustCompile(`^-([\d.]+)(pt|em)$`)

// pulledBackBy is how far a negative space pulls back, in em; a length in pt is one of a text of 10 pt.
func pulledBackBy(space *Node) float64 {
	length := pulledBack.FindStringSubmatch(space.Get("style"))
	if length == nil {
		length = negativeWidth.FindStringSubmatch(space.Get("width"))
	}
	if length == nil {
		return 0
	}
	back, err := strconv.ParseFloat(length[1], 64)
	if err != nil {
		return 0
	}
	if length[2] == "pt" {
		back /= 10
	}
	return back
}

// plainToken is the Latin letter or digit a token without a name prints, italic or upright; "" for any other element.
func plainToken(node *Node) string {
	if node.Name != "mi" && node.Name != "mn" || node.Has("intent") || node.Has("arg") {
		return ""
	}
	text := tokenString(node)
	if letters := []rune(text); len(letters) == 1 && letters[0] >= '𝐴' && letters[0] <= '𝑍' {
		return string('A' + letters[0] - '𝐴')
	}
	if len(text) == 1 {
		return text
	}
	return ""
}

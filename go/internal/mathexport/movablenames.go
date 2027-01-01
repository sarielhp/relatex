package mathexport

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/mathtokens"
)

// TeX sets the limits of \min, \lim or an \operatorname* name under and over it in a display only, and beside it in a line
// of text. A browser moves limits so for an operator that is marked movable, as the formula marks \sum; a name is a row
// of letters there, whose limits stayed below it everywhere. The page writes such a name as an operator with that mark.

// nameSpace is the thin space inside a name of two words, \limsup, as a character.
const nameSpace = "\u2009"

// movableSigns are the large operators whose limits a browser moves beside them in a line of text by itself.
const movableSigns = "∏∐∑⋀⋁⋂⋃⨀⨁⨂⨃⨄⨅⨆⨇⨈⨉"

// limitSigns are the signs that are a limit when they stand alone at a name, \lim^{-}, and never an accent or a brace.
const limitSigns = "−+±∓∗⋆†‡"

// rowLimitSigns puts a sign that is the limit of a name in a row of its own, which no later step takes for an accent.
func rowLimitSigns(root *Node) {
	for _, node := range root.Descendants() {
		if node.Name != "munder" && node.Name != "mover" {
			continue
		}
		elements := node.Elements()
		if len(elements) != 2 || elements[1].Name != "mo" || elements[0].Get("movablelimits") == "false" {
			continue
		}
		text := tokenString(elements[1])
		if text == "" || !strings.Contains(limitSigns, text) || !recordedName(elements[0]) {
			continue
		}
		row := &Node{Name: "mrow"}
		row.setElements([]*Node{elements[1]})
		node.setElements([]*Node{elements[0], row})
	}
}

// recordedName tells whether a base of the document's formula is a name: upright letters, one by one or as a word, and thin spaces.
func recordedName(base *Node) bool {
	parts, letters := []*Node{base}, ""
	if base.Name == "mrow" {
		parts = nameParts(base)
	}
	for _, part := range parts {
		switch {
		case part.Name == "mspace" && part.Get("width") == "0.167em":
		case part.Name == "mi" && part.Get("mathvariant") == "normal":
			letters += tokenString(part)
		default:
			return false
		}
	}
	return len(letters) > 1 && strings.IndexFunc(letters, func(letter rune) bool { return letter > unicode.MaxASCII || !unicode.IsLetter(letter) }) < 0
}

// moveNameLimits marks the names of a projected formula whose limits TeX moves, and the large signs whose limits it does not: those of
// \underset{v}{\prod} stand under the sign everywhere.
func moveNameLimits(root *Node) {
	for _, node := range root.Descendants() {
		if !slices.Contains([]string{"munder", "mover", "munderover"}, node.Name) {
			continue
		}
		elements := node.Elements()
		base := elements[0]
		if sign := onlySign(base); sign != nil && !sign.Has("movablelimits") {
			sign.SetAttribute("movablelimits", "false")
		}
		fixed, moved := base.Get("movablelimits") == "false", base.Get("movablelimits") == "true"
		if base.Name == "mrow" || base.Name == "mi" {
			base.RemoveAttribute("movablelimits")
		}
		// A single operator in the place of a limit is an accent or a brace.
		if fixed || len(elements) == 2 && elements[1].Name == "mo" {
			continue
		}
		if moved && base.Name == "mi" && utf8.RuneCountInString(tokenString(base)) == 1 {
			// A letter as an operator, \mathop{\mathbb{E}}_x.
			asMovable(base)
		} else if name := operatorName(base); name != nil {
			node.setElements(append([]*Node{name}, elements[1:]...))
		}
	}
}

// onlySign is the large operator that is all of a base, nil for any other base.
func onlySign(base *Node) *Node {
	for base.Name == "mrow" || base.Name == "mstyle" {
		parts := base.Elements()
		if len(parts) != 1 {
			return nil
		}
		base = parts[0]
	}
	if text := tokenString(base); base.Name == "mo" && text != "" && strings.Contains(movableSigns, text) {
		return base
	}
	return nil
}

// operatorName is the operator for a base of upright words with thin spaces between them, or nil. The base is a row, or a
// name that the formula records as one word (the stix fonts). A name may also be of other letters, \mathop{\mathbf{Pr}}.
func operatorName(base *Node) *Node {
	parts := []*Node{base}
	if base.Name == "mrow" && len(base.Attrs) == 0 {
		parts = nameParts(base)
	}
	if styledName(parts) {
		return joinedStyledName(parts)
	}
	if len(parts) == 0 || !uprightName(parts[0]) || !uprightName(parts[len(parts)-1]) {
		return nil
	}
	for _, part := range parts {
		if !uprightName(part) && (part.Name != "mspace" || part.Get("width") != "0.167em") {
			return nil
		}
	}
	return joinedName(parts)
}

// styledName tells whether the parts of a base are a name in the letters of a text alphabet: words of them, or bold letters one by one, which
// the page parts by signs of a product. The formula marks such a name when its limits stand under it everywhere, \underset{x}{\mathbf{Pr}}.
func styledName(parts []*Node) bool {
	count := 0
	for index, part := range parts {
		text := tokenString(part)
		inside := index > 0 && index < len(parts)-1
		if inside && (part.Name == "mspace" && part.Get("width") == "0.167em" || part.Name == "mo" && text == invisibleTimes) {
			continue
		}
		if part.Name != "mi" || part.Has("mathvariant") {
			return false
		}
		letters := utf8.RuneCountInString(text)
		for _, letter := range text {
			base, variant, ok := mathtokens.DecodeAlphabet(letter)
			if !ok || len(base) != 1 || !asciiLetter(base[0]) || letters == 1 && variant != "bold" {
				return false
			}
		}
		count += letters
	}
	return count > 1
}

// joinedStyledName is the operator of such a name, which a voice reads as the plain word.
func joinedStyledName(parts []*Node) *Node {
	parts = slices.DeleteFunc(parts, func(part *Node) bool { return part.Name == "mo" })
	var said strings.Builder
	for _, part := range parts {
		if part.Name == "mspace" {
			said.WriteString("-")
			continue
		}
		for _, letter := range tokenString(part) {
			base, _, _ := mathtokens.DecodeAlphabet(letter)
			said.WriteString(base)
		}
	}
	name := joinedName(parts)
	name.SetAttribute("intent", said.String())
	return name
}

// joinedName makes the parts of a name one operator.
func joinedName(parts []*Node) *Node {
	name := parts[0]
	for _, part := range parts[1:] {
		if part.Name == "mspace" {
			part.SetText(nameSpace)
		}
		name.join(part)
	}
	asMovable(name)
	return name
}

// nameParts are the words and spaces of a row, those of the rows in it among them: \mathop{\arg\max} is a row of two names.
func nameParts(row *Node) []*Node {
	parts := []*Node{}
	for _, part := range row.Elements() {
		if part.Name == "mrow" && len(part.Attrs) == 0 {
			parts = append(parts, nameParts(part)...)
		} else {
			parts = append(parts, part)
		}
	}
	return parts
}

// asMovable makes a name the operator whose limits a browser moves.
func asMovable(name *Node) {
	name.Name = "mo"
	name.SetAttribute("lspace", "0")
	name.SetAttribute("movablelimits", "true")
	name.SetAttribute("rspace", "0")
}

// uprightName is an identifier of several letters, which a browser sets upright.
func uprightName(node *Node) bool {
	text := tokenString(node)
	return node.Name == "mi" && !node.Has("mathvariant") && utf8.RuneCountInString(text) > 1 &&
		strings.IndexFunc(text, func(letter rune) bool { return letter > unicode.MaxASCII || !unicode.IsLetter(letter) }) < 0
}

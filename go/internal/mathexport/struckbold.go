package mathexport

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/mathtokens"
)

// A sign that TeX makes bold by printing it three times with a small shift: \pmb, and \bm for a sign its fonts have no bold
// of. The document has the three copies as they are printed. A reader sees one bold sign, and a voice said it three times.

const (
	struckCopies = 3
	// struckShift is how far, in points, a copy may stand to the right of the one before it: 0.022em.
	struckShift = 0.6
	pointsOfEm  = 10
)

// boldVariants are the alphabets that have a bold one beside them.
var boldVariants = map[string]string{"": "bold", "normal": "bold", "italic": "bold-italic", "sans-serif": "bold-sans-serif",
	"sans-serif-italic": "sans-serif-bold-italic", "script": "bold-script", "fraktur": "bold-fraktur"}

// struckSigns are the signs written once, and the rows that hold nothing else.
type struckSigns map[*Node]bool

// joinStruck leaves one bold copy of each sign printed three times; it reports whether there was one.
func joinStruck(node *Node) bool {
	signs := struckSigns{}
	signs.join(node)
	return len(signs) > 0
}

func (s struckSigns) join(node *Node) {
	for _, child := range node.Elements() {
		s.join(child)
	}
	if slices.Contains(speechRows, node.Name) {
		s.joinRow(node)
		s.giveScripts(node)
	}
}

func (s struckSigns) joinRow(row *Node) {
	elements := row.Elements()
	var result []*Node
	joined := false
	for index := 0; index < len(elements); {
		copied, after := struckAt(elements, index)
		if copied == nil {
			result = append(result, elements[index])
			index++
			continue
		}
		if last := len(result) - 1; last >= 0 && opensStruck(result[last]) {
			result = result[:last]
		}
		makeBold(copied)
		copied = withoutBoxes(copied)
		s[copied] = true
		result = append(result, copied)
		index, joined = after, true
	}
	if joined {
		row.setElements(result)
		s[row] = len(result) == 1 && row.Name == "mrow"
	}
}

// withoutBoxes is the one letter or operator in the boxes of a copy, whose measures kept the copies in place: MathCAT passes
// over an operator in boxes between two spaces. A sign of several parts stays in its box.
func withoutBoxes(node *Node) *Node {
	inside := node
	for slices.Contains(speechWrappers, inside.Name) {
		children := inside.Elements()
		if len(children) != 1 {
			return node
		}
		inside = children[0]
	}
	if !slices.Contains(tokens, inside.Name) {
		return node
	}
	return inside
}

// giveScripts gives a struck sign the script after it. The three copies cannot carry it: it is recorded on an empty box, behind
// the space of an operator where the sign was taken for one (\pmb{\mathsf{Y}}^f, papers2/0245). The PDF has no space there. After a
// true operator it is the prescript of the term behind it (\pmb{+} {}^t A).
func (s struckSigns) giveScripts(row *Node) {
	elements := row.Elements()
	var result []*Node
	for index := 0; index < len(elements); index++ {
		result = append(result, elements[index])
		if !s[elements[index]] || index+2 >= len(elements) || !operatorSpace(elements[index+1]) || !emptyBaseScript(elements[index+2]) {
			continue
		}
		if opensTerm(elements[index]) && index+3 < len(elements) {
			continue
		}
		script := elements[index+2]
		script.setElements(append([]*Node{elements[index]}, script.Elements()[1:]...))
		result[len(result)-1] = script
		index += 2
	}
	if len(result) < len(elements) {
		row.setElements(result)
	}
}

// operatorSpace: the space TeX sets after a binary operator or a relation.
func operatorSpace(node *Node) bool {
	return node.Name == "mspace" && slices.Contains([]string{"0.222em", "0.278em"}, node.Get("width"))
}

// opensStruck: \pmb moves back by twice the shift before its first copy.
func opensStruck(node *Node) bool {
	back := -points(node, "width")
	return node.Name == "mspace" && back > 0 && back <= 2*struckShift
}

// struckAt is the last of three copies of one sign that begin at index, each a little to the right of the one before it and
// the middle one raised, and the index after them; nil where there are none.
func struckAt(elements []*Node, index int) (last *Node, after int) {
	sign := ""
	at := index
	for number := range struckCopies {
		if at >= len(elements) || elements[at].Name != "mpadded" || (boxesRaise(elements[at]) > 0) != (number == 1) {
			return nil, 0
		}
		last = elements[at]
		if number == 0 {
			sign = printedSign(last)
		}
		if sign == "" || printedSign(last) != sign {
			return nil, 0
		}
		at++
		if number == struckCopies-1 {
			break
		}
		shift := points(last, "width")
		for ; at < len(elements) && elements[at].Name == "mspace"; at++ {
			shift += points(elements[at], "width")
		}
		if shift <= 0 || shift > struckShift {
			return nil, 0
		}
	}
	return last, at
}

// boxesRaise is how far the boxes around a sign raise it together.
func boxesRaise(node *Node) float64 {
	height := 0.0
	for slices.Contains(speechWrappers, node.Name) {
		height += points(node, "voffset")
		children := node.Elements()
		if len(children) != 1 {
			break
		}
		node = children[0]
	}
	return height
}

// points is a length of an element in points, an em taken as ten; 0 for none and for one in another unit.
func points(node *Node, name string) float64 {
	value, ok := node.Attribute(name)
	if !ok {
		return 0
	}
	switch length := NewLength(value, false); length.Unit {
	case "pt":
		return length.Value
	case "em":
		return length.Value * pointsOfEm
	}
	return 0
}

// printedSign is what an element prints, without the boxes around it and their measures.
func printedSign(node *Node) string {
	if node.Name == "mspace" {
		return ""
	}
	inside := tokenString(node)
	if children := node.Elements(); len(children) > 0 {
		parts := make([]string, len(children))
		for index, child := range children {
			parts[index] = printedSign(child)
		}
		inside = strings.Join(parts, "")
	}
	inside = strings.TrimSpace(inside)
	if slices.Contains(speechWrappers, node.Name) || inside == "" {
		return inside
	}
	return "<" + node.Name + " " + node.Get("mathvariant") + ">" + inside + "</>"
}

// makeBold writes the letters and digits of a sign in the bold alphabet; what has none there is bold by its style.
func makeBold(node *Node) {
	children := node.Elements()
	for _, child := range children {
		makeBold(child)
	}
	if len(children) > 0 || !slices.Contains(tokens, node.Name) {
		return
	}
	text := tokenString(node)
	letters, ok := boldLetters(text, node.Get("mathvariant"), node.Name)
	if !ok {
		appendStyle(node, "font-weight:bold")
		return
	}
	node.SetText(letters)
}

// boldLetters are the bold characters of a token's text, false when one has none.
func boldLetters(text, variant, name string) (string, bool) {
	plain := []rune(text)
	if name == "mtext" || name == "mi" && len(plain) != 1 {
		return "", false // words, which a voice reads as words
	}
	if name == "mi" && variant == "" {
		variant = "italic"
	}
	var out strings.Builder
	for _, character := range plain {
		base, own, encoded := decode(character, variant, true)
		if strings.Contains(own, "bold") {
			out.WriteRune(character)
			continue
		}
		letter, ok := mathtokens.EncodeAlphabet(base, boldVariants[own])
		if !ok && own == "italic" && !encoded {
			letter, ok = mathtokens.EncodeAlphabet(base, "bold")
		}
		if !ok {
			return "", false
		}
		out.WriteString(letter)
	}
	return out.String(), out.Len() > 0
}

package mathexport

import (
	_ "embed"
	"slices"
	"strconv"
	"strings"
)

// A slanted letter leans over the sign after it. TeX leaves room for that, the italic correction of the letter's font: after the letter
// and before its superscript, but not before its subscript. A browser leaves none: the 2 of T^2 stood on the arm of the T, and T - t
// was closer on the left of the minus than on its right.

// italicCorrections are the letters of the page's math font (Latin Modern Math) that lean by 0.03 em at least (half a pixel), in thousandths of an em.
//
//go:embed italic_corrections.txt
var italicCorrections string

var leaning = readCorrections(italicCorrections)

func readCorrections(table string) map[string]int {
	found := map[string]int{}
	for line := range strings.Lines(table) {
		letter, width, _ := strings.Cut(strings.TrimSpace(line), " ")
		found[letter], _ = strconv.Atoi(width)
	}
	return found
}

// scriptShare is the size of a script in thousandths of that of its letter.
const scriptShare = 700

// leaveItalicRoom gives every leaning letter of a formula its room: the letter itself, or it with its accents, or its superscript.
func leaveItalicRoom(root *Node) {
	for _, letter := range root.Descendants() {
		room := leaningOf(letter)
		if room == 0 {
			continue
		}
		whole, script, below := leaningPlace(letter)
		switch {
		case script != nil:
			appendStyle(script, "padding-left:"+emText(room*1000/scriptShare))
		case !below:
			appendStyle(whole, "padding-right:"+emText(room))
		}
	}
}

func emText(thousandths int) string {
	return strconv.FormatFloat(float64(thousandths)/1000, 'f', -1, 64) + "em"
}

// leaningOf is how far a token leans over the next sign: 0 for one that is no single letter.
func leaningOf(token *Node) int {
	if token.Name != "mi" {
		return 0
	}
	text := tokenString(token)
	if token.Get("mathvariant") != "normal" {
		text = italicForm(text)
	}
	return leaning[text]
}

// italicForm is a single letter as a browser draws it in an mi without a variant.
func italicForm(text string) string {
	letters := []rune(text)
	if len(letters) != 1 || !autoItalic(letters[0]) {
		return text
	}
	switch letter := letters[0]; {
	case letter >= 'a' && letter <= 'z':
		return string('𝑎' + letter - 'a')
	case letter >= 'A' && letter <= 'Z':
		return string('𝐴' + letter - 'A')
	case letter >= 'α' && letter <= 'ω':
		return string('𝛼' + letter - 'α')
	case letter >= 'Α' && letter <= 'Ω':
		return string('𝛢' + letter - 'Α')
	}
	return text
}

// leaningPlace is the letter with the accents over it, the superscript that stands beside them, and whether a subscript alone does. The
// letter may be the last of a row that begins with an accent over an empty box.
func leaningPlace(letter *Node) (whole, script *Node, below bool) {
	whole = letter
	for node := letter; node.Parent != nil; node = node.Parent {
		parent := node.Parent
		parts := parent.Elements()
		first := parts[0] == node
		switch {
		case parent.Name == "mover" && parent.Get("accent") == "true" && first:
			whole = parent
		case (parent.Name == "msup" || parent.Name == "msubsup") && first:
			return whole, parts[len(parts)-1], false
		case parent.Name == "msub" && first:
			return whole, nil, true
		case (parent.Name == "mrow" || parent.Name == "mstyle") && parts[len(parts)-1] == node && !slices.ContainsFunc(parts[:len(parts)-1], inkedBeside):
		default:
			return whole, nil, false
		}
	}
	return whole, nil, false
}

// inkedBeside is whether a part of a row is more than space or an accent over an empty box.
func inkedBeside(part *Node) bool {
	_, accent := accentBox(part)
	return !accent && part.Name != "mspace"
}

package mathexport

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// The mark of an address or a note that an author sets as a formula ("Li$^{1,2}$", "Ning$^{\dagger}$") is read "to the first power" by a
// speech engine, as the formula has nothing the script stands on. Where the text before it shows that it is no power, the page and the
// tagged PDF name the mark by what it prints (decision 215, amendment 2026-12-27).

var (
	// markText is what marks print: numbers, single letters and note signs with commas between them, perhaps in round brackets.
	markText = regexp.MustCompile(`^\(?(?:\d{1,3}|\p{L}|[∗†‡§¶♯★⋆♠♣♡♢✉®])(?:[,∗†‡](?:\d{1,3}|\p{L}|[∗†‡§¶♯★⋆✉])?)*\)?$`)
	// quantityText is a number, perhaps with a power of ten, the upper value in the cell of a table ("$^{2.2 \\times 10^{-3}}$").
	quantityText = regexp.MustCompile(`^\d[\d.,]*(?:×10[−-]?\d+)?%?$`)
	noteSign     = regexp.MustCompile(`^\(?[∗†‡§¶♯★⋆♠♣♡♢✉®]`)
	// lastWords are the last two words of a text, with the space between them.
	lastWords = regexp.MustCompile(`(?:([\p{L}\p{N}.]+)[\s\x{a0}]+)?(\p{L}[\p{L}\p{M}'’-]*)$`)
)

// NameRaisedMark is a formula, its MathML as the tagged PDF holds it, with a name where it is a raised mark on the text before it.
func NameRaisedMark(formula, before string) string { return markFormula(formula, before, nameMark) }

// SetRaisedMark is a formula as the page shows it, without a script where it is a raised mark on the text before it: a screen reader that
// makes its own words from the elements (Orca, VoiceOver) does not see the name, and says "to the eighth power" of a script on nothing.
func SetRaisedMark(formula, before string) string { return markFormula(formula, before, setMark) }

func markFormula(formula, before string, change func(script *Node)) (marked string) {
	defer func() {
		if recover() != nil {
			marked = formula // MathML this parser does not read stays as it is
		}
	}()
	if !strings.Contains(formula, "msup>") || before != "" && strings.Count(formula, "msup") > 2 {
		return formula
	}
	root := ParseRaw(formula)
	script := loneScript(root)
	if script == nil {
		return formula
	}
	// Where nothing at all stands before it in the line or the cell, a quantity is no power.
	printed := strings.TrimSpace(printedText(script.Elements()[1:]))
	if !marksText(before, printed) && (before != "" || !quantityText.MatchString(printed)) {
		return formula
	}
	for _, sign := range withSelf(script.Elements()[1]) {
		if signOf(sign) == "∗" && sign.Name == "mo" && !sign.Has("intent") {
			sign.SetAttribute("intent", "asterisk")
		}
	}
	change(script)
	return root.String()
}

// How far a script stands above the line in the math fonts of the page (superscriptShiftUp), and the room above for it and behind it
// (spaceAfterScript): the formula is as high as with the script, and nothing cuts it.
const (
	markRise = "0.363em"
	markRoom = "padding-top:0.363em;padding-inline-end:0.056em"
)

func setMark(script *Node) {
	raised := script.Elements()[1]
	style := &Node{Name: "mstyle", Prefix: script.Prefix, Parent: script}
	style.SetAttribute("displaystyle", "false")
	style.SetAttribute("scriptlevel", "1")
	style.setElements([]*Node{raised})
	script.Name = "mpadded"
	script.SetAttribute("style", markRoom)
	script.SetAttribute("voffset", markRise)
	script.setElements([]*Node{style})
}

func nameMark(script *Node) {
	raised := script.Elements()[1]
	if raised.Name == "mrow" { // the check takes a row with a name for one the page added
		group := &Node{Name: "mrow", Prefix: raised.Prefix, Parent: script}
		script.setElements([]*Node{script.Elements()[0], group})
		group.setElements([]*Node{raised})
		raised = group
	}
	script.SetAttribute("intent", "$mark")
	raised.SetAttribute("arg", "mark")
}

// loneScript is the script a formula consists of when it stands on nothing, else nil.
func loneScript(node *Node) *Node {
	for node != nil {
		children := node.Elements()
		switch {
		case node.Name == "msup":
			if len(children) == 2 && children[0].Name == "mrow" && len(children[0].Children) == 0 && !node.Has("intent") {
				return node
			}
			return nil
		case len(children) == 0 || node.Name != "semantics" && len(children) != 1:
			return nil
		}
		node = children[0]
	}
	return nil
}

// marksText tells that a raised text is a mark on what is before it, and no power of a number ("10²"), a unit ("cm²", "4 arcsec²"), a quantity
// ("the invariant mass²") or a letter. A 2 or a 3 is a mark only on a name or behind a stop.
func marksText(before, raised string) bool {
	if !markText.MatchString(raised) {
		return false
	}
	text := strings.TrimRightFunc(before, unicode.IsSpace)
	if text == "" {
		return true
	}
	letters := []rune(text)
	last, spaced := letters[len(letters)-1], len(text) < len(before)
	switch {
	case strings.ContainsRune(",.;:!?”’", last):
		return true
	case !unicode.IsLetter(last) && !unicode.IsMark(last):
		return false
	}
	words := lastWords.FindStringSubmatch(text)
	if words == nil {
		return false
	}
	length := len([]rune(words[2]))
	switch {
	case noteSign.MatchString(raised):
		return length > 1 || spaced
	case strings.ContainsFunc(words[1], unicode.IsDigit):
		return false
	case raised == "2" || raised == "3":
		return isName(words[1], words[2]) || spaced && length > 2 && strings.ToUpper(words[2]) == words[2] && !slices.Contains(noNames, words[1])
	}
	return spaced && length > 1 || length > 3 || length > 1 && isName(words[1], words[2])
}

// noNames are words with a capital that are followed by a quantity, and units.
var noNames = []string{"The", "A", "An", "In", "At", "For", "With", "Per", "This", "Its", "Each", "Mpc", "Kpc", "Gpc", "Hz", "Pa", "Bq", "Gy", "Sv", "Wb"}

// isName tells that a word is written as a name is, "Li" behind "Ming" or "Berlin" alone: a capital, then small letters.
func isName(before, word string) bool {
	letters := []rune(word)
	if len(letters) < 2 || !unicode.IsUpper(letters[0]) || slices.Contains(noNames, word) || slices.Contains(noNames, before) {
		return false
	}
	if slices.ContainsFunc(letters[1:], unicode.IsUpper) {
		return false
	}
	return len(letters) > 3 || capitalized(before)
}

func capitalized(word string) bool {
	for _, letter := range word {
		return unicode.IsUpper(letter)
	}
	return false
}

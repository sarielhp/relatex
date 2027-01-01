package mathexport

import (
	"slices"
	"strconv"
	"strings"

	"golang.org/x/text/unicode/norm"
)

// Scripts whose letters are typed one by one but make a word, x_{max} and p^{obs}, or the ending of an ordinal number, i^{th}. A screen
// reader spelled the first and read the second as a power ("i raised to the t Planck constant power").

// shortWords are the words of three letters that authors set in scripts. Shorter runs and other runs of three are indices, products and
// names of points (ijk, nij, abc) as often as words; longer words follow letterWord.
var shortWords = strings.Fields(`abs adv all avg box col cut deg det dim dom eff emb end err est ext fin fix gen hit inf int inv lab lim loc
	log low max mid min mod net new obs old opt out pad par pos ref reg rel ret rot row seq set sim std sub sum sup sym sys tar tot vic win`)

// scriptWord is the word that the letters of a script make, each in an element of its own, and "" for any other script.
func scriptWord(marks []*Node) string {
	var letters strings.Builder
	for _, mark := range marks {
		letter := plainText(mark)
		if mark.Name != "mi" || len(letter) != 1 || !asciiLetter(letter[0]) {
			return ""
		}
		letters.WriteString(letter)
	}
	word := letters.String()
	if slices.Contains(shortWords, word) || isLetterWord(word) {
		return word
	}
	return ""
}

// nameScriptWords sets such a word of three letters in a row of its own that says it, inside the row of the script; nameLetterWords does the longer ones.
func nameScriptWords(node *Node) bool {
	if !slices.Contains([]string{"msub", "msup", "msubsup"}, node.Name) {
		return false
	}
	changed := false
	for _, script := range node.Elements()[1:] {
		word := scriptWord(flatParts(script))
		if len(word) != letterWordLength-1 || script.Name != "mrow" || refersOutside(script) || script.Has("intent") {
			continue
		}
		named := &Node{Name: "mrow", Parent: script}
		named.SetAttribute("intent", "_"+word)
		named.setElements(script.Elements())
		script.setElements([]*Node{named})
		changed = true
	}
	return changed
}

// nameOrdinal reads a raised "th", "st", "nd" or "rd" as the ending of the number it stands on.
func nameOrdinal(node *Node) bool {
	if node.Name != "msup" || node.Has("intent") || slices.ContainsFunc(node.Elements(), refersOutside) {
		return false
	}
	parts := node.Elements()
	marks, bases := flatParts(parts[1]), flatParts(parts[0])
	ending := endingOf(marks)
	if ending == "" || len(bases) > 1 {
		return false
	}
	if len(bases) == 0 {
		node.SetAttribute("intent", "_(_"+ending+")") // the number is in the text before the formula
		return true
	}
	if !takesOrdinal(bases[0], ending, len(marks) == 1) || len(marks) > 1 && bases[0].Name == "mn" && inEquation(node) {
		return false
	}
	nameArgument("base", parts[:1])
	node.SetAttribute("intent", "_($base,_"+ending+")")
	return true
}

// inEquation tells whether the formula of an element has a sign beside punctuation: with n and d typed one by one, 2^{nd} is a power in
// 2^{nd}=16 and the ending of "second" by itself.
func inEquation(node *Node) bool {
	for node.Parent != nil {
		node = node.Parent
	}
	return slices.ContainsFunc(node.Descendants(), func(part *Node) bool {
		return part.Name == "mo" && !invisibleOperator(part) && !among(signOf(part), ",.;:") && strings.TrimSpace(tokenString(part)) != ""
	})
}

// endingOf is the ending of an ordinal number that letters make, "" for anything else.
func endingOf(marks []*Node) string {
	if slices.ContainsFunc(marks, func(mark *Node) bool { return mark.Name != "mi" && mark.Name != "mtext" }) {
		return ""
	}
	ending := norm.NFKC.String(printedText(marks))
	if slices.Contains([]string{"th", "st", "nd", "rd"}, ending) {
		return ending
	}
	return ""
}

// nameOrdinalOfBrackets reads (n+1)^{\rm st} as a whole: a name on the closing bracket alone would leave out what the brackets hold.
func nameOrdinalOfBrackets(row *Node) bool {
	changed := false
	for at := 0; at < len(row.Elements()); at++ {
		children := row.Elements()
		node := children[at]
		if node.Name != "msup" || node.Has("intent") || slices.ContainsFunc(node.Elements(), refersOutside) {
			continue
		}
		marks, open := flatParts(node.Elements()[1]), openingOf(children, at)
		ending := endingOf(marks)
		word := map[string]string{"(": "_paren,", "[": "_bracket,"}
		if ending == "" || len(marks) > 1 || open < 0 || word[signOf(children[open])] == "" ||
			slices.ContainsFunc(children[open:at], refersOutside) || !fixedInside(children[open:at]) {
			continue
		}
		group := wrap(row, children[open], node)
		nameArgument("body", group.Elements()[1:at-open])
		bracket := word[signOf(children[open])]
		group.SetAttribute("intent", "_(_open,"+bracket+"$body,_close,"+bracket+"_"+ending+")")
		at, changed = open, true
	}
	return changed
}

// takesOrdinal: a whole number takes its own ending. Upright letters are an ending on a letter that counts and a label on any other, σ^{th}; letters typed one by one may be a product, x^{st}, and are one only as the "th" of a letter that counts.
func takesOrdinal(base *Node, ending string, upright bool) bool {
	text := plainText(base)
	if base.Name == "mn" {
		number, err := strconv.Atoi(text)
		return err == nil && ordinalEnding(number) == ending
	}
	return labelsNumber(base) && (upright || ending == "th")
}

func ordinalEnding(number int) string {
	if tens := number / 10 % 10; tens != 1 {
		switch number % 10 {
		case 1:
			return "st"
		case 2:
			return "nd"
		case 3:
			return "rd"
		}
	}
	return "th"
}

// nameLowerFoot: k_{_B}, a script set lower or smaller by a script on nothing, was heard as an index of an index. The inner script says what
// it holds; the outer one says where it stands.
func nameLowerFoot(node *Node) bool {
	if node.Name != "msub" || node.Has("intent") || len(flatParts(node.Elements()[0])) > 0 || len(flatParts(node.Elements()[1])) == 0 ||
		!wholeScript(node) || slices.ContainsFunc(node.Elements(), refersOutside) {
		return false
	}
	nameArgument("low", node.Elements()[1:])
	node.SetAttribute("intent", "_($low)")
	return true
}

// wholeScript tells that a script holds nothing but the node.
func wholeScript(node *Node) bool {
	for node.Parent != nil && slices.Contains(speechWrappers, node.Parent.Name) {
		if len(flatParts(node.Parent)) != 1 {
			return false
		}
		node = node.Parent
	}
	script := node.Parent
	return script != nil && slices.Contains([]string{"msub", "msup", "msubsup"}, script.Name) && script.Elements()[0] != node
}

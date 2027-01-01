package mathexport

import (
	"regexp"
	"slices"
	"strings"
)

// Words typed in math mode without \mathit or \text ($source$, $neighbors(v)$) are letters of their own in print and in the document, and a
// screen reader spells them. The page names such a run as the word it is; the letters stay as they are.

// letterWord is a run that may be a word: four letters or more, small ones but for a few, with a small vowel. The others are products,
// indices and names of points: letters in the order of the alphabet (ijkl, aijk), differentials (udxdt), corners (ABCD).
var (
	smallVowel   = regexp.MustCompile(`[aeiou]`)
	productEnd   = regexp.MustCompile(`(?:d[xzt]|d[a-z]d[a-z])$`)
	groupLetters = regexp.MustCompile(`^[abcxyz]+$`)
	oneVowel     = regexp.MustCompile(`^[aeiou][^aeiou]{3,}$`)
	shortWithJ   = regexp.MustCompile(`^[a-z]{0,2}j[a-z]{0,2}$|^[a-z]{3}j[a-z]?$`)
)

const letterWordLength = 4

// lineWords are the shorter names of functions that authors type without their backslash, log|H| and max(a, b).
var lineWords = strings.Fields("arg cos det exp lim log max min sin tan")

func isLetterWord(text string) bool {
	small := 0
	for _, character := range text {
		if character >= 'a' && character <= 'z' {
			small++
		}
	}
	if len(text) < letterWordLength || small < letterWordLength-1 || !smallVowel.MatchString(text) {
		return false
	}
	for _, letters := range []*regexp.Regexp{productEnd, groupLetters, oneVowel, shortWithJ} {
		if letters.MatchString(text) {
			return false
		}
	}
	return !inAlphabet(text)
}

// inAlphabet: the letters go up the alphabet, most of them to the next one or to themselves.
func inAlphabet(text string) bool {
	near := 0
	for index := 1; index < len(text); index++ {
		step := int(text[index]) - int(text[index-1])
		if step < 0 {
			return false
		}
		if step <= 1 {
			near++
		}
	}
	return 3*near >= 2*(len(text)-1)
}

// nameLetterWords sets the words of a row's letters in rows of their own that say them. A word before a parenthesis is a function.
func nameLetterWords(row *Node) {
	if row.Has("intent") || !slices.Contains(speechRows, row.Name) {
		return
	}
	children := row.Elements()
	var result []*Node
	changed := false
	for index := 0; index < len(children); {
		end, word := letterRun(children, index)
		if last, whole := indexedWord(children, end, word); last > 0 {
			result, changed = append(result, nameIndexedWord(row, children[index:last], whole)), true
			result = append(result, applied(row, children, last)...)
			index = last
			continue
		}
		if !isLetterWord(word) && !slices.Contains(lineWords, word) || goesOnInScript(children, end) {
			result = append(result, children[index:max(end, index+1)]...)
			index = max(end, index+1)
			continue
		}
		named := &Node{Name: "mrow", Parent: row}
		named.SetAttribute("intent", "_"+word)
		named.setElements(children[index:end])
		result, changed = append(result, named), true
		result = append(result, applied(row, children, end)...)
		index = end
	}
	if changed {
		row.setElements(result)
	}
}

// applied is the sign of a function behind a word where a parenthesis follows.
func applied(row *Node, children []*Node, end int) []*Node {
	if end < len(children) && strings.HasPrefix(tokenString(edge(children[end])), "(") {
		return []*Node{newToken(row, "mo", functionApplication)}
	}
	return nil
}

// indexedWord is the word whose last letter carries a short index, log_2 and Partition_1 (papers/0157): where it ends, and its letters; 0 for
// any other run.
func indexedWord(children []*Node, end int, word string) (last int, whole string) {
	at := end
	for at < len(children) && children[at].Name == "mo" && tokenString(children[at]) == invisibleTimes {
		at++
	}
	if word == "" || at == len(children) || children[at].Name != "msub" || refersOutside(children[at]) || children[at].Has("intent") {
		return 0, ""
	}
	parts := children[at].Elements()
	letter, index := strings.Map(plainLetter, tokenString(parts[0])), flatParts(parts[1])
	if !bareLetter(parts[0]) || len(letter) != 1 || !asciiLetter(letter[0]) || len(index) != 1 || index[0].Name != "mn" && index[0].Name != "mi" {
		return 0, ""
	}
	if whole = word + letter; !isLetterWord(whole) && !slices.Contains(lineWords, whole) {
		return 0, ""
	}
	return at + 1, whole
}

// nameIndexedWord sets such a word with its index in a row that says both.
func nameIndexedWord(row *Node, letters []*Node, word string) *Node {
	named := &Node{Name: "mrow", Parent: row}
	nameArgument("index", letters[len(letters)-1].Elements()[1:])
	named.SetAttribute("intent", "_(_"+word+",_sub,$index)")
	named.setElements(letters)
	return named
}

// goesOnInScript: the letter after a run is the base of a script (the s of guess_i), so that the run is not the whole word.
func goesOnInScript(children []*Node, end int) bool {
	for _, child := range children[end:] {
		if child.Name != "mo" || tokenString(child) != invisibleTimes {
			return scriptedCharacter(child)
		}
	}
	return false
}

// letterRun is the run of italic letters, each in an element of its own, that starts at an element: where it ends, and its letters.
func letterRun(children []*Node, start int) (end int, word string) {
	end = start
	for index := start; index < len(children); index++ {
		child := children[index]
		if index > start && child.Name == "mo" && tokenString(child) == invisibleTimes {
			continue
		}
		letter := strings.Map(plainLetter, tokenString(child))
		if !bareLetter(child) || len(letter) != 1 || !asciiLetter(letter[0]) {
			break
		}
		word, end = word+letter, index+1
	}
	return end, word
}

// bareLetter: an italic letter without a name or a scripted form of its own.
func bareLetter(node *Node) bool {
	return oneCharacter(node) && !node.Has("intent") && !node.Has("mathvariant")
}

// edge is the first token of an element.
func edge(node *Node) *Node {
	for len(node.Elements()) > 0 && slices.Contains(speechRows, node.Name) {
		node = node.Elements()[0]
	}
	return node
}

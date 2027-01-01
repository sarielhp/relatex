package mathml

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/mathtokens"
)

// letterOperator is one LuaMML operator token: its attributes and its text.
var letterOperator = regexp.MustCompile(`<mo(?: [^<>]*)?>([^<>]+)</mo>`)

// movedLimits marks an operator whose limits stand beside it in a line of text.
const movedLimits = ` movablelimits="true"`

var (
	// roomBefore and roomAfter are the room of the token's class, where it has any.
	roomBefore = regexp.MustCompile(` lspace="([^"]*[1-9][^"]*)"`)
	roomAfter  = regexp.MustCompile(` rspace="([^"]*[1-9][^"]*)"`)
	// scriptOpening is the start of an element with scripts or limits, right before its base.
	scriptOpening = regexp.MustCompile(`<(munderover|msubsup|munder|mover|msub|msup)(?: [^<>]*)?>$`)
)

// LetterIdentifiers writes an operator token whose text is one mathematical letter (𝑝, 𝜇, 𝔼) as
// an identifier. LuaMML writes the nucleus of a \mathop or \mathrel atom as <mo>, so
// \stackrel{\rightarrow}{p} (\mathrel{\mathop{p}\limits^{\rightarrow}}) reads
// <mover><mo lspace="0.278em" ...>𝑝</mo>...: an italic letter in an operator, which no MathML
// reader sets italic. The letter keeps its character, and the room of the atom's class stands as
// spaces around it with its scripts (papers3/0782), and limits that TeX moves are marked on the letter.
// Operators such as ∑, → and + are no letters and stay.
func LetterIdentifiers(source string) string {
	places := letterOperators(source)
	for _, place := range slices.Backward(places) {
		token := source[place[0]:place[1]]
		opening := "<mi>"
		if strings.Contains(token, movedLimits) {
			opening = "<mi" + movedLimits + ">"
		}
		letter := opening + source[place[2]:place[3]] + "</mi>"
		source = source[:place[0]] + letter + source[place[1]:]
		start, end := scriptedPlace(source, place[0], place[0]+len(letter))
		source = source[:start] + spaced(source[start:end], token) + source[end:]
	}
	return source
}

// bareLetterIdentifiers is LetterIdentifiers as it was before 2026-12-26: without the room of the class.
func bareLetterIdentifiers(source string) string {
	for _, place := range slices.Backward(letterOperators(source)) {
		source = source[:place[0]] + "<mi>" + source[place[2]:place[3]] + "</mi>" + source[place[1]:]
	}
	return source
}

// letterOperators are the places of the operator tokens that are one letter, each with the place of its text.
func letterOperators(source string) [][]int {
	return slices.DeleteFunc(letterOperator.FindAllStringSubmatchIndex(source, -1), func(place []int) bool {
		text := source[place[2]:place[3]]
		character, size := utf8.DecodeRuneInString(text)
		if size != len(text) || character == utf8.RuneError {
			return true
		}
		_, _, letter := mathtokens.DecodeAlphabet(character)
		return !letter
	})
}

// scriptedPlace is the place of the largest part with scripts whose base is the element at start to end.
func scriptedPlace(source string, start, end int) (from, to int) {
	for {
		opening := scriptOpening.FindStringSubmatchIndex(source[:start])
		if opening == nil {
			return start, end
		}
		start = opening[0]
		end = elementEnd(source, start, source[opening[2]:opening[3]])
	}
}

// spaced puts the room that an operator token declares around a part of a formula.
func spaced(part, token string) string {
	room := func(side *regexp.Regexp) string {
		if found := side.FindStringSubmatch(token); found != nil {
			return `<mspace width="` + found[1] + `"/>`
		}
		return ""
	}
	before, after := room(roomBefore), room(roomAfter)
	if before+after == "" {
		return part
	}
	return "<mrow>" + before + part + after + "</mrow>"
}

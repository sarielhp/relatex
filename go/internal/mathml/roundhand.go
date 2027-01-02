package mathml

import (
	"regexp"
	"slices"
	"strings"
)

// RoundhandClass marks the script capitals of a formula that TeX set in a roundhand font, the loopy one of \mathscr (rsfs). Unicode has
// one script alphabet for them and the calligraphic capitals of \mathcal, and a paper may name two things with the two Y (papers3/0853).
// The letter stays Unicode's; the page draws it in roundhand shapes.
const RoundhandClass = "roundhand"

var roundhandToken = regexp.MustCompile(`<m(?:i|o|text) [^>]*class="[^"]*\broundhand\b`)

// HasRoundhand is whether a formula has roundhand letters.
func HasRoundhand(source string) bool { return roundhandToken.MatchString(source) }

// scriptCapital is a script capital of a formula: its plain letter, whether TeX printed it in roundhand, and its token in the MathML.
type scriptCapital struct {
	base      string
	roundhand bool
	token     *Node
}

func isCapital(base string) bool { return len(base) == 1 && base >= "A" && base <= "Z" }

func scriptCapitals(letters []styledLetter) []scriptCapital {
	capitals := []scriptCapital{}
	for _, letter := range letters {
		if letter.style.Alphabet == "script" && isCapital(letter.base) {
			capitals = append(capitals, scriptCapital{base: letter.base, token: letter.token})
		}
	}
	return capitals
}

// SeparateScriptLetters sets script letters side by side each in an element of its own, as the bold and the italic ones are: \mathcal{AB} and
// \mathcal{x}\mathcal{A} are products, and a voice passes over "𝓍𝒜" as a word it does not know (books/0014). The element becomes their row, so that a
// script on it and its colour stay.
func SeparateScriptLetters(root *Node) bool {
	changed := false
	for _, token := range rowTokens(root, true) {
		characters := []rune(token.string())
		letters := readLetters(token.string(), LetterStyle{})
		if token.Name != "mi" || len(characters) < 2 || len(letters) != len(characters) ||
			slices.ContainsFunc(letters, func(letter styledLetter) bool { return letter.style.Alphabet != "script" }) {
			continue
		}
		row := make([]*Node, len(characters))
		for index, character := range characters {
			row[index] = &Node{Name: "mi", Prefix: token.Prefix, Namespace: token.Namespace, Attrs: slices.Clone(token.Attrs),
				Children: []*Node{{Text: string(character), text: true}}}
		}
		token.Name, token.Attrs, token.Children, changed = "mrow", nil, row, true
	}
	return changed
}

// MarkRoundhand gives the script capitals of a formula their class. It comes after StyleLetters, which writes the capitals. lost are
// the letters TeX printed in both shapes where the formula and the page have different script capitals, and those of a token in both.
func MarkRoundhand(root *Node, printed []PrintedLetter) (changed bool, lost []string) {
	if !slices.ContainsFunc(printed, func(letter PrintedLetter) bool { return letter.Roundhand }) {
		return false, nil
	}
	shipped := []scriptCapital{}
	for _, letter := range printed {
		for _, capital := range scriptCapitals(readLetters(letter.Text, letter.Style)) {
			capital.roundhand = letter.Roundhand
			shipped = append(shipped, capital)
		}
	}
	written := scriptCapitals(writtenLetters(root, true))
	lost = pairCapitals(shipped, written)
	for start := 0; start < len(written); {
		end := start
		for end < len(written) && written[end].token == written[start].token {
			end++
		}
		marked, mixed := markToken(written[start].token, written[start:end])
		changed, lost = changed || marked, append(lost, mixed...)
		start = end
	}
	return changed, lost
}

// markToken gives a token its class when all its capitals were printed in roundhand. Where only some were, it returns those as mixed.
func markToken(token *Node, capitals []scriptCapital) (marked bool, mixed []string) {
	var round []string
	for _, capital := range capitals {
		if capital.roundhand {
			round = append(round, capital.base)
		}
	}
	if len(round) < len(capitals) {
		return false, round
	}
	if strings.Contains(token.Attr("class"), RoundhandClass) {
		return false, nil
	}
	token.addClass(RoundhandClass)
	return true, nil
}

// pairCapitals says for each written capital whether it was printed in roundhand: by its place, or, where the formula has other script
// capitals than the page, when all prints of the letter are alike.
func pairCapitals(shipped, written []scriptCapital) (lost []string) {
	if slices.EqualFunc(shipped, written, func(a, b scriptCapital) bool { return a.base == b.base }) {
		for index := range written {
			written[index].roundhand = shipped[index].roundhand
		}
		return nil
	}
	round, other := map[string]bool{}, map[string]bool{}
	for _, capital := range shipped {
		if capital.roundhand {
			round[capital.base] = true
		} else {
			other[capital.base] = true
		}
	}
	for index, capital := range written {
		switch {
		case !round[capital.base]:
		case other[capital.base]:
			lost = append(lost, capital.base)
		default:
			written[index].roundhand = true
		}
	}
	return lost
}

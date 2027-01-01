package mathml

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/sarielhp/relatex/internal/mathtokens"
)

// The styles of a formula's letters (bold, calligraphic, blackboard, ...), written from the fonts TeX printed them in. LuaMML
// knows the style of a letter only where it knows its font; a letter of any other font (\let\vec\mathbf with a Times text
// font) comes as a plain one, and a reader hears "r" for the bold r. The styled letters are Unicode's mathematical
// alphabets, as everywhere in the document's formulas.

// The classes of an mtext whose words TeX set in bold, in a sans-serif font or in a typewriter font: a word in the mathematical
// alphabets is silent in a screen reader, so its letters stay and the page's style sheet sets them.
const (
	BoldClass = "bold"
	SansClass = "sans"
	MonoClass = "mono"
)

// wordClasses are the classes for the words of an alphabet.
var wordClasses = map[string]string{"sans-serif": SansClass, "monospace": MonoClass}

// LetterStyleCSS renders the classes of StyleLetters and SlantWords, of a word that is a function of its own too (the mi of lcm).
const LetterStyleCSS = "mtext.bold,mi.bold{font-weight:bold}mtext.sans,mi.sans{font-family:sans-serif}" +
	"mtext.mono,mi.mono{font-family:monospace}mtext.italic,mi.italic{font-style:italic}"

// HasStyledWords is whether a formula has words in one of these classes.
func HasStyledWords(source string) bool { return styledWords.MatchString(source) }

var styledWords = regexp.MustCompile(`<mtext class="[^"]*\b(?:bold|sans|mono|italic)\b`)

// LetterStyle is the style a font gives its letters; the zero value is a plain letter, upright or italic.
type LetterStyle struct {
	// Alphabet is "script", "fraktur", "double-struck", "sans-serif", "monospace" or "" for roman and italic letters.
	Alphabet     string
	Bold, Italic bool
}

// Plain is whether the style tells the letter from no other: roman or italic.
func (s LetterStyle) Plain() bool { return s.Alphabet == "" && !s.Bold }

// ofWords is whether a class sets words in the style.
func (s LetterStyle) ofWords() bool { return s.Alphabet == "" || wordClasses[s.Alphabet] != "" }

// variants are the names of the style's mathematical alphabet, the best one first: Unicode has no bold blackboard letters, no slanted
// typewriter and no upright bold Greek sans.
func (s LetterStyle) variants() []string {
	names := []string{}
	bold := ""
	if s.Bold {
		bold = "bold-"
	}
	switch s.Alphabet {
	case "":
		names = append(names, "bold", "bold-italic")
	case "sans-serif":
		names = append(names, bold+"sans-serif")
		if s.Bold {
			names = append(names, "sans-serif-bold-italic")
		} else {
			names = append(names, "sans-serif-italic")
		}
	default:
		return []string{bold + s.Alphabet}
	}
	if s.Italic {
		slices.Reverse(names)
	}
	return names
}

// PrintedLetter is a character TeX printed in a formula, with the style of its font.
type PrintedLetter struct {
	Text  string
	Style LetterStyle
	// Roundhand is whether a script capital has the loopy shape of \mathscr.
	Roundhand bool
}

// Styled is whether the letter tells itself from a plain one.
func (l PrintedLetter) Styled() bool {
	return slices.ContainsFunc(readLetters(l.Text, l.Style), func(letter styledLetter) bool { return !letter.style.Plain() })
}

// styledLetter is one letter, digit or sign of the alphabets (∇, ∂) without its style, and the style.
type styledLetter struct {
	// base compares letters, own is the character as it is written.
	base, own string
	style     LetterStyle
	// token and place are where a letter of a formula's MathML stands.
	token *Node
	place int
}

// sameLetters are the characters that are one letter in different fonts and Unicode blocks.
var sameLetters = map[string]string{"ϕ": "φ", "ϵ": "ε", "ϑ": "θ", "ϰ": "κ", "ϱ": "ρ", "ϖ": "π", "∆": "Δ", "ς": "σ"}

// ownLetters are signs of no alphabet but the plain and the bold one; Unicode has only ∇ and ∂ in bold.
const ownLetters = "∇∂℘ℏℵℶℷℸıȷ"

// readLetters are the letters and digits of a text, given the style of the font or the token around it.
func readLetters(text string, outer LetterStyle) []styledLetter {
	letters := []styledLetter{}
	for place, character := range []rune(text) {
		if strings.ContainsRune(ownLetters, character) {
			letters = append(letters, styledLetter{base: string(character), own: string(character), style: LetterStyle{Bold: outer.Bold}, place: place})
			continue
		}
		own, variant, styled := mathtokens.DecodeAlphabet(character)
		style := outer
		if styled {
			style = styleOfVariant(variant)
			style.Bold = style.Bold || outer.Bold
		}
		for _, letter := range norm.NFKC.String(own) {
			if isLetter(letter) {
				letters = append(letters, styledLetter{base: cmp.Or(sameLetters[string(letter)], string(letter)), own: own, style: style, place: place})
			}
		}
	}
	return letters
}

// isLetter is whether a character is a letter or a digit, and no accent (the ˆ of a wide hat is a letter to Unicode).
func isLetter(character rune) bool {
	return unicode.IsDigit(character) || unicode.IsLetter(character) && !unicode.Is(unicode.Lm, character) || character == '∇' || character == '∂' || character == '∆'
}

// styleOfVariant reads the name of a mathematical alphabet.
func styleOfVariant(variant string) LetterStyle {
	style := LetterStyle{Bold: strings.Contains(variant, "bold"), Italic: strings.Contains(variant, "italic")}
	for _, alphabet := range []string{"script", "fraktur", "double-struck", "sans-serif", "monospace"} {
		if strings.Contains(variant, alphabet) {
			style.Alphabet = alphabet
		}
	}
	return style
}

// StyleLetters gives the letters of a formula the styles TeX printed them in. printed are the characters of the formula in
// the order TeX shipped them. lost are the letters whose printed style the formula cannot show, or that are in the formula in another number
// than on the page. The tree changes in place; changed is false when it had every style.
func StyleLetters(root *Node, printed []PrintedLetter) (changed bool, lost []string) {
	shipped := []styledLetter{}
	for _, letter := range printed {
		shipped = append(shipped, readLetters(letter.Text, letter.Style)...)
	}
	if !slices.ContainsFunc(shipped, func(letter styledLetter) bool { return !letter.style.Plain() }) {
		return false, nil
	}
	written := writtenLetters(root, true)
	if !sameSequence(shipped, written) {
		// Some classes set the number of an equation on its left.
		if left := writtenLetters(root, false); sameSequence(shipped, left) {
			written = left
		}
		shipped = withoutNumber(shipped, written)
	}
	wanted, lost := pairLetters(shipped, written)
	words := letterWords(root)
	for start := 0; start < len(written); {
		end := start + 1
		for end < len(written) && written[end].token == written[start].token {
			end++
		}
		text := end-start > 1 || words[written[start].token] && wanted[start].ofWords()
		styled, missed := styleToken(written[start:end], wanted[start:end], text)
		changed, lost = changed || styled, append(lost, missed...)
		start = end
	}
	return changed, lost
}

// tokenStyle is the style of a token's own letters: its mathvariant, or the classes of its words.
func tokenStyle(token *Node) LetterStyle {
	style, classes := styleOfVariant(token.Attr("mathvariant")), strings.Fields(token.Attr("class"))
	style.Bold = style.Bold || slices.Contains(classes, BoldClass)
	for alphabet, class := range wordClasses {
		if slices.Contains(classes, class) {
			style.Alphabet = alphabet
		}
	}
	return style
}

// sameSequence is whether two lists have the same letters in the same order.
func sameSequence(shipped, written []styledLetter) bool {
	return slices.EqualFunc(shipped, written, func(a, b styledLetter) bool { return a.base == b.base })
}

// withoutNumber are the printed letters without the number of the equation, where it is printed with the formula and not in its
// MathML: a display in a box of its own (papers5/1354). It is before or after all others and plain; elsewhere nothing is left out.
func withoutNumber(shipped, written []styledLetter) []styledLetter {
	more := len(shipped) - len(written)
	if more <= 0 || len(written) == 0 {
		return shipped
	}
	plain := func(letters []styledLetter) bool {
		return !slices.ContainsFunc(letters, func(letter styledLetter) bool { return !letter.style.Plain() })
	}
	if own, number := shipped[:len(written)], shipped[len(written):]; sameSequence(own, written) && plain(number) {
		return own
	}
	if number, own := shipped[:more], shipped[more:]; sameSequence(own, written) && plain(number) {
		return own
	}
	return shipped
}

// writtenLetters are the letters of a formula's MathML in the order TeX ships them, with the numbers of its equations after their rows
// or before them.
func writtenLetters(root *Node, labelsLast bool) []styledLetter {
	written := []styledLetter{}
	for _, token := range rowTokens(root, labelsLast) {
		for _, letter := range readLetters(token.string(), tokenStyle(token)) {
			letter.token = token
			written = append(written, letter)
		}
	}
	return written
}

// rowTokens are shippedTokens with the labels of the rows where they are printed.
func rowTokens(node *Node, labelsLast bool) []*Node {
	children := shippedChildren(node)
	if len(children) == 0 {
		return []*Node{node}
	}
	if labelsLast && node.Name == "mtr" && children[0].Attr("intent") == ":equation-label" {
		children = append(slices.Clone(children[1:]), children[0])
	}
	tokens := []*Node{}
	for _, child := range children {
		tokens = append(tokens, rowTokens(child, labelsLast)...)
	}
	return tokens
}

// pairLetters says for each written letter the style it was printed in. Where the letters of the formula are not those of the page
// (an accent or an operator is a letter on one side only), a letter's style is known when all its prints have the same.
func pairLetters(shipped, written []styledLetter) (wanted []LetterStyle, lost []string) {
	wanted = make([]LetterStyle, len(written))
	if sameSequence(shipped, written) {
		for index := range written {
			wanted[index] = shipped[index].style
		}
		return wanted, nil
	}
	prints, places := map[string][]LetterStyle{}, map[string][]int{}
	bases := []string{}
	for _, letter := range shipped {
		if prints[letter.base] == nil {
			bases = append(bases, letter.base)
		}
		prints[letter.base] = append(prints[letter.base], letter.style)
	}
	for index, letter := range written {
		wanted[index] = letter.style
		places[letter.base] = append(places[letter.base], index)
	}
	for _, base := range bases {
		lost = append(lost, pairLetter(base, prints[base], places[base], wanted)...)
	}
	return wanted, lost
}

// pairLetter gives the places of one letter the one style all its prints have. With several styles, or with a place more than prints,
// only the order would tell them apart: the letter keeps the styles it is written in, and is lost when those are not the printed ones.
func pairLetter(base string, prints []LetterStyle, places []int, wanted []LetterStyle) []string {
	differs := func(style LetterStyle) bool { return !sameStyle(style, prints[0]) }
	if !slices.ContainsFunc(prints, differs) && len(places) > 0 && len(places) <= len(prints) {
		for _, place := range places {
			wanted[place] = prints[0]
		}
		return nil
	}
	left := []LetterStyle{}
	for _, place := range places {
		left = append(left, wanted[place])
	}
	lost := []string{}
	for _, style := range prints {
		at := slices.IndexFunc(left, func(other LetterStyle) bool { return sameStyle(style, other) })
		if at >= 0 {
			left = slices.Delete(left, at, at+1)
		} else if !style.Plain() {
			lost = append(lost, base)
		}
	}
	return lost
}

// sameStyle is whether two styles tell a letter from others in the same way.
func sameStyle(a, b LetterStyle) bool { return a.Alphabet == b.Alphabet && a.Bold == b.Bold }

// styleToken writes the letters of one token in their styles. words says an mtext is text and no symbol. lost are those it cannot write.
func styleToken(letters []styledLetter, wanted []LetterStyle, words bool) (changed bool, lost []string) {
	token := letters[0].token
	words = words && token.Name == "mtext"
	differ := false
	for index, letter := range letters {
		differ = differ || !wanted[index].Plain() && !sameStyle(letter.style, wanted[index])
	}
	// LuaMML writes the words of a typewriter font it knows in the mathematical alphabet, which a reader leaves out.
	differ = differ || words && plainText(token) != token.string()
	if !differ {
		return false, nil
	}
	if words && !alphabetText(token, letters, wanted) {
		return styleWords(token, letters, wanted)
	}
	text, plain := []rune(token.string()), false
	for index, letter := range letters {
		style := wanted[index]
		if style.Plain() || sameStyle(letter.style, style) {
			plain = plain || letter.style.Plain()
			continue
		}
		character, ok := encodeLetter(letter, style)
		if !ok {
			lost, plain = append(lost, letter.base), true
			continue
		}
		text[letter.place], changed = character, true
	}
	if !changed {
		return false, lost
	}
	token.setText(string(text))
	if token.Name == "mtext" && len(letters) > 1 {
		token.Name = "mi"
	}
	if !plain {
		token.dropAttr("mathvariant")
	}
	return true, lost
}

// encodeLetter is the character of a letter in the mathematical alphabet of a style.
func encodeLetter(letter styledLetter, style LetterStyle) (rune, bool) {
	for _, variant := range style.variants() {
		for _, base := range []string{letter.own, letter.base} {
			if character, ok := mathtokens.EncodeAlphabet(base, variant); ok {
				return []rune(character)[0], true
			}
		}
	}
	return 0, false
}

// alphabetText is whether an mtext is a symbol and no words: a few letters of a script, fraktur or blackboard alphabet
// (\textfrak{gl}). It becomes an identifier.
func alphabetText(token *Node, letters []styledLetter, wanted []LetterStyle) bool {
	if len([]rune(token.string())) != len(letters) {
		return false
	}
	return !slices.ContainsFunc(wanted, LetterStyle.ofWords)
}

// styleWords marks the words of an mtext that are all in one style.
func styleWords(token *Node, letters []styledLetter, wanted []LetterStyle) (changed bool, lost []string) {
	style := wanted[0]
	if slices.ContainsFunc(wanted, func(other LetterStyle) bool { return !sameStyle(style, other) }) || !style.ofWords() {
		for index, letter := range letters {
			if !wanted[index].Plain() {
				lost = append(lost, letter.base)
			}
		}
		return false, lost
	}
	token.setText(plainText(token))
	if style.Bold {
		token.addClass(BoldClass)
	}
	if class := wordClasses[style.Alphabet]; class != "" {
		token.addClass(class)
	}
	return true, nil
}

// plainText is the text of a token without the mathematical alphabets.
func plainText(token *Node) string { return PlainLetters(token.string()) }

// PlainLetters is a text with the letters of the mathematical alphabets as plain ones.
func PlainLetters(text string) string {
	var builder strings.Builder
	for _, character := range text {
		base, _, _ := mathtokens.DecodeAlphabet(character)
		builder.WriteString(base)
	}
	return builder.String()
}

func (n *Node) setText(text string) { n.Children = []*Node{{Text: text, text: true}} }

func (n *Node) dropAttr(name string) {
	n.Attrs = slices.DeleteFunc(n.Attrs, func(attribute Attribute) bool { return attribute.Prefix == "" && attribute.Name == name })
}

// addClass adds a class to those an element has.
func (n *Node) addClass(class string) {
	classes := strings.Fields(n.Attr("class"))
	if slices.Contains(classes, class) {
		return
	}
	n.dropAttr("class")
	n.Attrs = append(n.Attrs, Attribute{Name: "class", Value: strings.Join(append(classes, class), " ")})
}

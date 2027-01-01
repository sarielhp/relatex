package mathexport

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The speech fixes of tokens and juxtaposed identifiers (plan accessibility_completion M4, decision
// 114), found by MathCAT (the engine of NVDA and JAWS) on the reviewed speech sample. Like decision
// 100's pass they change no glyph, space or stretch: an invisible operator, a literal intent on a
// token, or an h the math-auto transform shows as the ℎ it replaces.

const (
	// invisibleTimes is U+2062 INVISIBLE TIMES.
	invisibleTimes = "\u2062"
	// invisibleSeparator is U+2063 INVISIBLE SEPARATOR.
	invisibleSeparator = "\u2063"
	// planck is U+210E, the italic h of the letterlike block.
	planck = "ℎ"
)

// speechScriptIntents are the symbols a speech engine reads as operators where they stand in a
// script (d^∗ "d super times", t^⊥ "t to the is perpendicular to-th power", A^⊤ "a to the top-th
// power", P^♯ "p to the sharp-th power"), with the word a reader says.
var speechScriptIntents = map[string]string{"∗": "star", "⊥": "perp", "⟂": "perp", "⊤": "top", "♯": "sharp", "♭": "flat", "∧": "wedge"}

// speechSignIntents are the signs a speech engine reads with a sense of their own: MathCAT says ⊨ "is true" and ⊭ "is not true",
// so that "I ⊨ C" is "I is true C". It reads ⊧, the other form of \models, as "models". "a ⊞ b" is "a squared plus b" to it, f ⋆ g
// "f times g", ⪯ "precedes above single line equals sign" and ⋊ "is the right normal factor semidirect product of".
var speechSignIntents = map[string]string{"⊨": "models", "⊭": "does-not-model", "⊧̸": "does-not-model",
	"⊞": "box-plus", "⊟": "box-minus", "⊠": "box-times", "⊡": "box-dot", "⋆": "star", "⋊": "semidirect-product",
	"⪯": "precedes-or-is-equal-to", "⪰": "succeeds-or-is-equal-to"}

// speechToken fixes one token: an italic h as h, \models and its negation as verbs, a sign with a slash through it by its words, a word of styled letters as a literal, a symbol in
// a script as its name, the double-struck one of a subscript as the indicator.
func speechToken(node *Node) {
	doubleBar(node)
	text := tokenString(node)
	// TeX writes \| and \lVert as ordinary symbols (an mi); a norm bar is an operator, never an
	// identifier (brief a11y-norm-fences). The norm pass then pairs the matched ones. A bare
	// operator would stretch, so the token keeps it fixed as the mi drew it.
	if node.Name == "mi" && text == normBar {
		node.Name = "mo"
		node.RemoveAttribute("mathvariant")
		node.SetAttribute("stretchy", "false")
		return
	}
	if plainH(node) {
		return
	}
	if literal, ok := speechSignIntents[text]; ok {
		setIntent(node, literal)
		return
	}
	if literal, ok := paintedPairs[text]; ok {
		setIntent(node, literal)
		return
	}
	if literal, ok := struckIntent(text); ok {
		setIntent(node, literal)
		return
	}
	if literal, ok := styledWord(node, text); ok {
		setIntent(node, literal)
		return
	}
	if word, ok := speechScriptIntents[text]; ok && inScript(node) {
		setIntent(node, word)
	}
	speechIndicator(node)
}

// parallelSign is U+2225 PARALLEL TO.
const parallelSign = "∥"

// doubleBar gives a double bar the character of what it is. TeX has one glyph for \| and \parallel, which some fonts call ‖ (cmsy) and others
// ∥ (newtxmath), so that a norm was heard as "is parallel to x is parallel to". A relation has room on both sides; any other, also ‖y‖ behind a plus, is a bar.
func doubleBar(node *Node) {
	text := tokenString(node)
	if text != normBar && text != parallelSign || node.Name != "mi" && node.Name != "mo" {
		return
	}
	left, right := node.Get("lspace"), node.Get("rspace")
	switch {
	case node.Name == "mo" && node.Get("fence") != "true" && hasRoom(left) && hasRoom(right):
		node.SetText(parallelSign)
	case node.Name == "mi", node.Get("fence") == "true", left != "" && right != "":
		node.SetText(normBar)
	}
}

func hasRoom(length string) bool {
	value, err := strconv.ParseFloat(strings.TrimSuffix(length, "em"), 64)
	return err == nil && value > 0
}

// bareIdentifier: an mi that says nothing of itself but the room around it (the h of ∫_0^h).
func bareIdentifier(node *Node) bool {
	return node.Name == "mi" && (len(node.Attrs) == 0 || len(node.Attrs) == 1 && node.Has("style"))
}

// plainH writes an identifier ℎ, which a reader calls the Planck constant, as the h a browser and MathCAT show and read
// as the same italic letter; it reports whether the node was one.
func plainH(node *Node) bool {
	if !bareIdentifier(node) || tokenString(node) != planck {
		return false
	}
	node.SetText("h")
	return true
}

// italicWord is an italic name that can be said as a word: small letters, the first perhaps a capital, and a vowel among them.
var italicWord = regexp.MustCompile(`^(?:[A-Za-z][a-z]*[aeiou][a-z]*|[AEIOUaeiou][a-z]+)$`)

// styledWord: an mi of several letters of one mathematical alphabet (TeX's 𝑝𝑦, \mathsf{refl},
// \mathbf{SRW}) as the literal a speech engine reads: italic letters one by one (p-y: "p y", as
// TeX's italic juxtaposes variables) unless they are a word (\mathit{breakfast}), the other alphabets
// as the word they spell (refl, SRW, as decision 100 reads an upright word). MathCAT leaves such an
// identifier unread.
func styledWord(node *Node, text string) (string, bool) {
	if !bareIdentifier(node) || utf8.RuneCountInString(text) < 2 {
		return "", false
	}
	letters, alphabet := []string{}, ""
	for _, character := range text {
		base, variant, ok := decode(character, "", false)
		if !ok || len(base) != 1 || !asciiLetter(base[0]) || alphabet != "" && variant != alphabet {
			return "", false
		}
		letters, alphabet = append(letters, base), variant
	}
	if strings.Contains(alphabet, "italic") && !italicWord.MatchString(strings.Join(letters, "")) {
		return strings.Join(letters, "-"), true
	}
	return strings.Join(letters, ""), true
}

func asciiLetter(character byte) bool {
	return character >= 'A' && character <= 'Z' || character >= 'a' && character <= 'z'
}

// inScript: the token is a script (not the base) of a script element, alone or as the only
// element of a row there.
func inScript(node *Node) bool {
	for node.Parent != nil && node.Parent.Name == "mrow" && len(node.Parent.Elements()) == 1 {
		node = node.Parent
	}
	parent := node.Parent
	return parent != nil && slices.Contains(speechScripts, parent.Name) && slices.Index(parent.Elements(), node) > 0
}

// oneCharacter: an mi of one letter (any alphabet), or of ∇ or ∂, which speech engines join to
// a letter beside them.
func oneCharacter(node *Node) bool {
	if node == nil || node.Name != "mi" {
		return false
	}
	text := tokenString(node)
	character, size := utf8.DecodeRuneInString(text)
	return size > 0 && size == len(text) && (unicode.IsLetter(character) || character == 0x2207 || character == 0x2202)
}

// letterLikeSigns are the signs beyond the geometric shapes that MathCAT joins as an operator with the letters around them.
const letterLikeSigns = "∞…⋯"

// signBetweenLetters: the sign (\Box, \triangleleft, ∞, ⋯) that MathCAT joins with an italic letter on each side of it into one
// word it cannot speak: 𝐺□𝐻, 𝑎∞𝑏, 𝑎⋯𝑏, 𝑃∥𝑃₀, 𝐾#𝐾′. After an invisible operator it reads all three.
func signBetweenLetters(sign, right *Node) bool {
	text := tokenString(sign)
	character, size := utf8.DecodeRuneInString(text)
	if size == 0 || size != len(text) || !scriptedCharacter(right) {
		return false
	}
	shape := character >= 0x25A0 && character <= 0x25FF || strings.ContainsRune(letterLikeSigns, character)
	return shape && sign.Name == "mo" || sign.Name == "mi" && (unicode.IsSymbol(character) || unicode.IsPunct(character)) && !oneCharacter(sign)
}

// scriptedCharacter: an mi of one character, or a script element whose base is one.
func scriptedCharacter(node *Node) bool {
	if slices.Contains([]string{"msub", "msup", "msubsup"}, node.Name) && len(node.Elements()) > 0 {
		return oneCharacter(leaf(node.Elements()[0]))
	}
	return oneCharacter(node)
}

// separateIdentifiers puts U+2062 between an identifier of one character and the identifier (or
// scripted identifier) after it: the MathML for juxtaposed factors. Without it MathCAT reads a run
// of three or more such letters as one word it cannot speak (𝑓𝑑𝑡, 𝑛𝑚𝑘), and ∇ or ∂ beside a
// letter likewise. A d (italic or upright) is left joined to what follows: it is a differential as
// often as a factor, and Speech Rule Engine reads "f times d t" when U+2062 stands after it, while
// a pair of letters is never a word MathCAT garbles. A sign between two letters is parted from the first (signBetweenLetters).
func separateIdentifiers(row *Node, symbols map[string]string) {
	children := row.Elements()
	result := []*Node{}
	for index, child := range children {
		result = append(result, child)
		if index+2 < len(children) && oneCharacter(child) && signBetweenLetters(children[index+1], children[index+2]) {
			result = append(result, newToken(row, "mo", invisibleTimes))
		}
		if index+1 < len(children) && oneCharacter(child) && !differential(child) && scriptedCharacter(children[index+1]) &&
			(len(symbols) == 0 || symbols[tokenString(child)] == "") {
			result = append(result, newToken(row, "mo", invisibleTimes))
		}
	}
	row.setElements(result)
}

// differential: an italic or upright d.
func differential(node *Node) bool {
	text := tokenString(node)
	return text == "𝑑" || text == "d" && node.Get("mathvariant") == "normal"
}

// invisibleOperator: an mo of U+2061–U+2064, which shows nothing.
func invisibleOperator(node *Node) bool {
	if node.Name != "mo" {
		return false
	}
	character, size := utf8.DecodeRuneInString(tokenString(node))
	return size > 0 && size == len(tokenString(node)) && character >= 0x2061 && character <= 0x2064
}

// dropEmptyLabel removes the label intent from an equation-label cell with no text that stays in its table
// (dropEmptyLabels): MathCAT reads every label cell "with label", also an empty one (papers4 1126).
func dropEmptyLabel(cell *Node) {
	if cell.Get("intent") == ":equation-label" && strings.TrimSpace(strings.Join(textsOf(cell), "")) == "" {
		cell.RemoveAttribute("intent")
	}
}

func textsOf(node *Node) []string {
	texts := node.Texts()
	for _, child := range node.Descendants() {
		texts = append(texts, child.Texts()...)
	}
	return texts
}

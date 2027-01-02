package mathexport

import (
	stdhtml "html"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/mathml"
)

// unreadableSign is what a reader hears for signs without a Unicode character (U+FFFD, declared math.unmapped_glyph): a
// name that says one is there, where the character itself is silent or "replacement character".
const unreadableSign = "unreadable sign"

var unreadable = regexp.MustCompile("\ufffd+")

// namedSign is the name of a sign without a Unicode character, which the collector writes as the literal intent of its U+FFFD
// (tex/relatex-math-sign-words.txt); "" for any other node.
func namedSign(node *Node) string {
	if !slices.Contains(altTokens, node.Name) || !unreadable.MatchString(tokenString(node)) {
		return ""
	}
	return strings.ReplaceAll(node.Get("intent"), "-", " ")
}

// AltText is a formula's text alternative (decision 088): a linear form of its cleaned
// presentation MathML for software without MathML, in the notation of LaTeX and UnicodeMath
// (x_i^2, (a + 1)/b, √(x), dot(x), _6^14 C). Math italic letters read as plain letters; other
// alphabets (bold, script, double-struck) keep their characters, which carry meaning.
func AltText(root *Node) string { return altText(root, false) }

// EnglishAltText is AltText for a reader known to hear English: a stack without a line is "n over k", not UnicodeMath's n¦k.
func EnglishAltText(root *Node) string { return altText(root, true) }

func altText(root *Node, english bool) string {
	if root == nil {
		return ""
	}
	prepared := prepareForAltText(root)
	if english {
		for _, node := range prepared.Descendants() {
			if node.Name == "mfrac" && noLine(node) {
				node.SetAttribute(stackWord, "over")
			}
		}
	}
	text := unreadable.ReplaceAllString(strings.Map(plainLetter, linear(prepared)), "["+unreadableSign+"]")
	return strings.Join(strings.FieldsFunc(text, unicode.IsSpace), " ")
}

func prepareForAltText(root *Node) *Node {
	copied := root.Clone()
	if hasProjectedAccent(copied) {
		return copied
	}
	joinStruck(copied)
	joinArrows(copied)
	applyVariant(copied, "", false)
	cleanSpeech(copied)
	return copied
}

func hasProjectedAccent(node *Node) bool {
	if strings.HasPrefix(node.Get("arg"), "speech-a") || strings.Contains(node.Get("intent"), ":postfix(") {
		return true
	}
	return slices.ContainsFunc(node.Elements(), hasProjectedAccent)
}

var (
	altTokens  = []string{"mi", "mn", "mo", "mtext", "ms"}
	altSilent  = []string{"mphantom", "none", "mprescripts", "annotation", "annotation-xml"}
	altWrapper = []string{"mrow", "mstyle", "mpadded"}
)

// stackWord is the attribute altText marks a stack with whose parts a word joins.
const stackWord = "data-stack-word"

// altScripts are the script elements: the marks before each child after the base.
var altScripts = map[string][]string{"msub": {"_"}, "msup": {"^"}, "msubsup": {"_", "^"},
	"munder": {"_"}, "mover": {"^"}, "munderover": {"_", "^"}}

// altModifierAccents covers spacing and modifier marks that may appear inside mover/munder beyond
// speechAccents.
var altModifierAccents = map[string]string{
	"\u005E": "hat",
	"\u007E": "tilde",
	"\u00AF": "bar",
	"\u02C6": "hat",
	"\u02C7": "check",
	"\u02D8": "breve",
	"\u02D9": "dot",
	"\u02DC": "tilde",
	"\u203E": "bar",
	"\u2192": "vector",
}

// altCombiningAccents covers combining diacritical marks that may appear inside mover/munder beyond
// speechAccents.
var altCombiningAccents = map[string]string{
	"\u0300": "grave",
	"\u0301": "acute",
	"\u0302": "hat",
	"\u0303": "tilde",
	"\u0304": "bar",
	"\u0306": "breve",
	"\u0307": "dot",
	"\u0308": "double-dot",
	"\u030A": "ring",
	"\u030C": "check",
	"\u20D7": "vector",
}

// altSpacedOps are binary and relation operators surrounded by spaces in linear text.
var altSpacedOps = map[string]bool{
	"=": true, "≠": true, "≤": true, "≥": true, "<": true, ">": true,
	"≈": true, "≡": true, "≜": true, "∼": true, "≃": true, "≅": true, "∝": true,
	"∈": true, "∉": true, "⊂": true, "⊆": true, "⊃": true, "⊇": true,
	"→": true, "↦": true, "⇒": true, "⇔": true, "↔": true, "←": true, "⇐": true,
	"⟶": true, "⟵": true, "⟷": true, "⟹": true, "⟸": true, "⟺": true,
	"±": true, "∓": true, "×": true, "÷": true, "⊕": true, "⊗": true,
	"∪": true, "∩": true, "∧": true, "∨": true, "≪": true, "≫": true,
	"⊥": true, "∥": true, ":=": true, "+": true, "−": true, "-": true,
}

// AltHTML is a formula's inline HTML form for contexts like a table of contents where MathML
// would break link names or require a MathML manifest property: subscripts and superscripts are
// emitted as <sub> and <sup> in the surrounding font and an accent of one letter as its mark, while
// fractions, roots and wide accents stay in linear form as in AltText. All text leaves are HTML-escaped and math italic letters read as
// plain letters.
func AltHTML(root *Node) string {
	if root == nil {
		return ""
	}
	return strings.Join(strings.FieldsFunc((altMode{html: true}).node(prepareForAltText(root)), unicode.IsSpace), " ")
}

type altMode struct{ html bool }

func (m altMode) text(s string) string {
	if !m.html {
		return s
	}
	return stdhtml.EscapeString(unreadable.ReplaceAllString(strings.Map(plainLetter, s), "["+unreadableSign+"]"))
}

func (m altMode) script(mark string, node *Node) string {
	if !m.html {
		return mark + group(node)
	}
	trimmed := strings.TrimSpace(m.node(node))
	if trimmed == "" {
		return ""
	}
	tag := "sup"
	if mark == "_" {
		tag = "sub"
	}
	return "<" + tag + ">" + trimmed + "</" + tag + ">"
}

func (m altMode) group(node *Node) string {
	if !m.html {
		return group(node)
	}
	for slices.Contains(altWrapper, node.Name) && len(node.Elements()) == 1 {
		node = node.Elements()[0]
	}
	rendered := m.node(node)
	plain := strings.Join(strings.FieldsFunc(strings.Map(plainLetter, linear(node)), unicode.IsSpace), " ")
	if slices.Contains(altTokens, node.Name) || len([]rune(plain)) <= 1 {
		return rendered
	}
	return "(" + rendered + ")"
}

func linear(node *Node) string { return (altMode{}).node(node) }

func (m altMode) node(node *Node) string {
	if node.Text {
		return m.text(node.Value())
	}
	if words := namedSign(node); words != "" {
		return m.text("[" + words + "]")
	}
	if slices.Contains(altTokens, node.Name) || slices.Contains(altSilent, node.Name) {
		return m.tokenText(node)
	}
	children := node.Elements()
	if isCancelTo(node) {
		return m.node(children[0]) + m.text(" goes to ") + m.group(children[1])
	}
	if text, ok := m.accentIntent(node, children); ok {
		return text
	}
	if text, ok := tableauText(node, ", ", m.node); ok {
		return text
	}
	if node.Name == "mmultiscripts" {
		return m.multiscriptsText(children)
	}
	if text, ok := m.scriptAccent(node, children); ok {
		return text
	}
	if marks, ok := altScripts[node.Name]; ok && len(children) == len(marks)+1 {
		return m.scriptText(children, marks)
	}
	return m.structureText(node, children)
}

func (m altMode) scriptText(children []*Node, marks []string) string {
	var builder strings.Builder
	builder.WriteString(m.scriptedBase(children[0]))
	for index, mark := range marks {
		builder.WriteString(m.script(mark, children[index+1]))
	}
	return builder.String()
}

// accentIntent formats cleanSpeech's postfix accent groups (e.g. intent="dot:postfix($speech-a1)").
func (m altMode) accentIntent(node *Node, children []*Node) (string, bool) {
	intent := node.Get("intent")
	name, rest, ok := strings.Cut(intent, ":postfix(")
	if !ok || name == "" || !strings.HasSuffix(rest, ")") {
		return "", false
	}
	arg := strings.TrimPrefix(strings.TrimSuffix(rest, ")"), "$")
	for _, child := range children {
		if child.Get("arg") == arg {
			return m.accented(name, m.node(child)), true
		}
	}
	return "", false
}

// scriptAccent formats direct mover/munder accent constructions as name(base).
func (m altMode) scriptAccent(node *Node, children []*Node) (string, bool) {
	if len(children) != 2 || (node.Name != "mover" && node.Name != "munder") {
		return "", false
	}
	mark := children[1]
	name, ok := accentName(node.Name, mark)
	if !ok {
		return "", false
	}
	base := strings.TrimSpace(m.node(children[0]))
	if base == "" {
		return name, true
	}
	return m.accented(name, base), true
}

func accentName(element string, mark *Node) (string, bool) {
	if mark.Name != "mo" && mark.Name != "mi" && mark.Name != "mtext" {
		return "", false
	}
	text := strings.TrimSpace(tokenString(mark))
	if text == "" {
		return "", false
	}
	if name := stretchedNames[element+text]; name != "" && mark.Get("stretchy") == "true" {
		return name, true
	}
	if element == "munder" {
		if text == "_" || text == "̲" || text == "¯" || text == "‾" {
			return "underline", true
		}
		return "", false
	}
	if name, ok := speechAccents[text]; ok {
		return name, true
	}
	if name, ok := altModifierAccents[text]; ok {
		return name, true
	}
	name, ok := altCombiningAccents[text]
	return name, ok
}

// multiscriptsText renders <mmultiscripts> prescripts and postscripts with _ and ^ (or <sub>/<sup>).
func (m altMode) multiscriptsText(children []*Node) string {
	if len(children) == 0 {
		return ""
	}
	base := children[0]
	splitAt := slices.IndexFunc(children[1:], func(child *Node) bool { return child.Name == "mprescripts" })
	var post, pre []*Node
	if splitAt >= 0 {
		post = children[1 : splitAt+1]
		pre = children[splitAt+2:]
	} else {
		post = children[1:]
	}
	preText := m.scriptPairs(pre)
	baseText := m.node(base)
	postText := m.scriptPairs(post)
	if preText != "" && baseText != "" {
		return preText + " " + baseText + postText
	}
	return preText + baseText + postText
}

func (m altMode) scriptPairs(nodes []*Node) string {
	var builder strings.Builder
	for index := 0; index+1 < len(nodes); index += 2 {
		if nodes[index].Name != "none" {
			if sub := strings.TrimSpace(m.script("_", nodes[index])); sub != "" {
				builder.WriteString(sub)
			}
		}
		if nodes[index+1].Name != "none" {
			if sup := strings.TrimSpace(m.script("^", nodes[index+1])); sup != "" {
				builder.WriteString(sup)
			}
		}
	}
	return builder.String()
}

// tokenText is a token's characters, and nothing for an element that shows nothing.
func tokenText(node *Node) string { return (altMode{}).tokenText(node) }

func (m altMode) tokenText(node *Node) string {
	if slices.Contains(altSilent, node.Name) {
		return ""
	}
	var builder strings.Builder
	for _, child := range node.Children {
		builder.WriteString(m.node(child))
	}
	return builder.String()
}

// structureText reads fractions, roots, tables and space; any other element is its children in
// order with operator and function spacing (semantics by its first child, the presentation).
func (m altMode) structureText(node *Node, children []*Node) string {
	switch {
	case node.Name == "mfrac" && len(children) == 2:
		return m.group(children[0]) + fractionMark(node) + m.group(children[1])
	case node.Name == "msqrt":
		return "√(" + m.linearChildren(children) + ")"
	case node.Name == "mroot" && len(children) == 2:
		return "√[" + m.node(children[1]) + "](" + m.node(children[0]) + ")"
	case node.Name == mathml.StrikeElement:
		return "cancel(" + m.linearChildren(children) + ")"
	case node.Name == "mspace":
		return " "
	case node.Name == "mtable":
		return m.linearJoined(children, "; ")
	case node.Name == "mtr" || node.Name == "mlabeledtr":
		return m.cellsText(node, children)
	case node.Name == "semantics" && len(children) > 0:
		return m.node(children[0])
	}
	return m.linearChildren(children)
}

// fractionMark stands between the parts of a fraction. A stack (\atop, \binom) has no line and is no quotient:
// UnicodeMath writes it n¦k.
func fractionMark(node *Node) string {
	switch {
	case !noLine(node):
		return "/"
	case node.Get(stackWord) != "":
		return " " + node.Get(stackWord) + " "
	}
	return "¦"
}

func (m altMode) linearChildren(children []*Node) string {
	parts := make([]string, len(children))
	for index, child := range children {
		switch {
		case isFunctionApplication(child):
		case child.Name == "mo" && namedSign(child) == "":
			parts[index] = m.text(spacedOperator(children, index, tokenString(child)))
		default:
			parts[index] = m.node(child)
		}
	}
	var builder strings.Builder
	for index, child := range children {
		if isFunctionApplication(child) {
			if needsFunctionSpace(parts[index+1:]) {
				builder.WriteByte(' ')
			}
			continue
		}
		part := parts[index]
		if runTogether(children, parts, index, builder.String()) {
			part = " " + part
		}
		if index > 0 && children[index-1].Name != "mo" && emptyBaseScript(child) {
			part = " " + part // a prescript: A ^tB is not A^t B
		}
		if index > 0 && startsLine(children[index-1], child) {
			part = " " + part
		}
		builder.WriteString(part)
		if hasPrintedRoom(child) {
			builder.WriteByte(' ')
		}
	}
	return builder.String()
}

func isFunctionApplication(node *Node) bool {
	return node.Name == "mo" && tokenString(node) == functionApplication
}

// needsFunctionSpace tells whether what follows a function's name, as it is written, needs a space: sin x, but sin(x).
func needsFunctionSpace(after []string) bool {
	for _, part := range after {
		if text := strings.TrimSpace(part); text != "" {
			return !strings.ContainsRune("([{⟨⌊⌈", []rune(text)[0])
		}
	}
	return false
}

func spacedOperator(children []*Node, index int, text string) string {
	trimmed := strings.TrimSpace(text)
	if trimmed == "," || trimmed == ";" {
		if nextVisible(children, index+1, 1) != nil {
			return trimmed + " "
		}
		return trimmed
	}
	if !altSpacedOps[trimmed] && (utf8.RuneCountInString(trimmed) < 2 || !altSpacedOps[struckSign(trimmed)]) {
		return text
	}
	if isUnarySign(trimmed, children, index) {
		return trimmed
	}
	return " " + trimmed + " "
}

func isUnarySign(op string, children []*Node, index int) bool {
	if op != "+" && op != "-" && op != "−" {
		return false
	}
	prev := nextVisible(children, index-1, -1)
	if prev == nil {
		return true
	}
	if prev.Name == "mo" {
		prevText := strings.TrimSpace(tokenString(prev))
		if prevText == "" {
			return true
		}
		if strings.ContainsRune("([{⟨⌊⌈,;", []rune(prevText)[0]) || altSpacedOps[prevText] {
			return true
		}
	}
	return false
}

func nextVisible(children []*Node, start, step int) *Node {
	for index := start; index >= 0 && index < len(children); index += step {
		child := children[index]
		if child.Name == "mspace" || slices.Contains(altSilent, child.Name) || isFunctionApplication(child) {
			continue
		}
		return child
	}
	return nil
}

func (m altMode) linearJoined(children []*Node, separator string) string {
	parts := make([]string, len(children))
	for index, child := range children {
		parts[index] = m.node(child)
	}
	return strings.Join(parts, separator)
}

// group is an operand of a fraction or a script: bare when it is one token or one character,
// in parentheses otherwise.
func group(node *Node) string {
	for slices.Contains(altWrapper, node.Name) && len(node.Elements()) == 1 {
		node = node.Elements()[0]
	}
	text := strings.Join(strings.FieldsFunc(linear(node), unicode.IsSpace), " ")
	if slices.Contains(altTokens, node.Name) || len([]rune(text)) <= 1 {
		return text
	}
	return "(" + text + ")"
}

// plainLetter reads a math italic letter (U+1D434–U+1D467, U+210E, U+1D6E2–U+1D71B) as its
// plain letter, and drops the invisible operators (U+2061–U+2064) and the zero-width space.
func plainLetter(character rune) rune {
	switch {
	case character == 0x200B || character >= 0x2061 && character <= 0x2064:
		return -1
	case character == 0x210E:
		return 'h'
	case character >= 0x1D434 && character <= 0x1D467:
		offset := character - 0x1D434
		if offset < 26 {
			return 'A' + offset
		}
		return 'a' + offset - 26
	case character >= 0x1D6E2 && character <= 0x1D71B:
		return italicGreek[character-0x1D6E2]
	}
	return character
}

// italicGreek are the plain letters of U+1D6E2–U+1D71B, in order.
var italicGreek = []rune("ΑΒΓΔΕΖΗΘΙΚΛΜΝΞΟΠΡϴΣΤΥΦΧΨΩ∇αβγδεζηθικλμνξοπρςστυφχψω∂ϵϑϰϕϱϖ")

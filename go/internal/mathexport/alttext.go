package mathexport

import (
	"slices"
	"strings"
	"unicode"
)

// AltText is a formula's text alternative (decision 088): a linear form of its cleaned
// presentation MathML for software without MathML, in the notation of LaTeX and UnicodeMath
// (x_i^2, (a + 1)/b, √(x), dot(x), _6^14 C). Math italic letters read as plain letters; other
// alphabets (bold, script, double-struck) keep their characters, which carry meaning.
func AltText(root *Node) string {
	if root == nil {
		return ""
	}
	prepared := prepareForAltText(root)
	text := strings.Map(plainLetter, linear(prepared))
	return strings.Join(strings.FieldsFunc(text, unicode.IsSpace), " ")
}

func prepareForAltText(root *Node) *Node {
	copied := root.Clone()
	if hasProjectedAccent(copied) {
		return copied
	}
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
	"\u030C": "check",
	"\u20D7": "vector",
}

// altSpacedOps are binary and relation operators surrounded by spaces in linear text.
var altSpacedOps = map[string]bool{
	"=": true, "≠": true, "≤": true, "≥": true, "<": true, ">": true,
	"≈": true, "≡": true, "≜": true, "∼": true, "≃": true, "≅": true, "∝": true,
	"∈": true, "∉": true, "⊂": true, "⊆": true, "⊃": true, "⊇": true,
	"→": true, "↦": true, "⇒": true, "⇔": true, "↔": true, "←": true, "⇐": true,
	"±": true, "∓": true, "×": true, "÷": true, "⊕": true, "⊗": true,
	"∪": true, "∩": true, "∧": true, "∨": true, "≪": true, "≫": true,
	"⊥": true, "∥": true, ":=": true, "+": true, "−": true, "-": true,
}

func linear(node *Node) string {
	if node.Text {
		return node.Value()
	}
	if slices.Contains(altTokens, node.Name) || slices.Contains(altSilent, node.Name) {
		return tokenText(node)
	}
	children := node.Elements()
	if text, ok := accentIntentText(node, children); ok {
		return text
	}
	if node.Name == "mmultiscripts" {
		return multiscriptsText(children)
	}
	if text, ok := scriptAccentText(node, children); ok {
		return text
	}
	if marks, ok := altScripts[node.Name]; ok && len(children) == len(marks)+1 {
		return scriptText(children, marks)
	}
	return structureText(node, children)
}

func scriptText(children []*Node, marks []string) string {
	var builder strings.Builder
	builder.WriteString(linear(children[0]))
	for index, mark := range marks {
		builder.WriteString(mark + group(children[index+1]))
	}
	return builder.String()
}

// accentIntentText formats cleanSpeech's postfix accent groups (e.g. intent="dot:postfix($speech-a1)").
func accentIntentText(node *Node, children []*Node) (string, bool) {
	intent := node.Get("intent")
	name, rest, ok := strings.Cut(intent, ":postfix(")
	if !ok || name == "" || !strings.HasSuffix(rest, ")") {
		return "", false
	}
	arg := strings.TrimPrefix(strings.TrimSuffix(rest, ")"), "$")
	for _, child := range children {
		if child.Get("arg") == arg {
			return name + "(" + linear(child) + ")", true
		}
	}
	return "", false
}

// scriptAccentText formats direct mover/munder accent constructions as name(base).
func scriptAccentText(node *Node, children []*Node) (string, bool) {
	if len(children) != 2 || (node.Name != "mover" && node.Name != "munder") {
		return "", false
	}
	mark := children[1]
	name, ok := accentName(node.Name, mark)
	if !ok {
		return "", false
	}
	base := strings.TrimSpace(linear(children[0]))
	if base == "" {
		return name, true
	}
	return name + "(" + base + ")", true
}

func accentName(element string, mark *Node) (string, bool) {
	if mark.Name != "mo" && mark.Name != "mi" && mark.Name != "mtext" {
		return "", false
	}
	text := strings.TrimSpace(tokenString(mark))
	if text == "" {
		return "", false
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

// multiscriptsText renders <mmultiscripts> prescripts and postscripts with _ and ^.
func multiscriptsText(children []*Node) string {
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
	preText := scriptPairs(pre)
	baseText := linear(base)
	postText := scriptPairs(post)
	if preText != "" && baseText != "" {
		return preText + " " + baseText + postText
	}
	return preText + baseText + postText
}

func scriptPairs(nodes []*Node) string {
	var builder strings.Builder
	for index := 0; index+1 < len(nodes); index += 2 {
		if nodes[index].Name != "none" {
			if sub := strings.TrimSpace(group(nodes[index])); sub != "" {
				builder.WriteString("_" + sub)
			}
		}
		if nodes[index+1].Name != "none" {
			if sup := strings.TrimSpace(group(nodes[index+1])); sup != "" {
				builder.WriteString("^" + sup)
			}
		}
	}
	return builder.String()
}

// tokenText is a token's characters, and nothing for an element that shows nothing.
func tokenText(node *Node) string {
	if slices.Contains(altSilent, node.Name) {
		return ""
	}
	var builder strings.Builder
	for _, child := range node.Children {
		builder.WriteString(linear(child))
	}
	return builder.String()
}

// structureText reads fractions, roots, tables and space; any other element is its children in
// order with operator and function spacing (semantics by its first child, the presentation).
func structureText(node *Node, children []*Node) string {
	switch {
	case node.Name == "mfrac" && len(children) == 2:
		return group(children[0]) + "/" + group(children[1])
	case node.Name == "msqrt":
		return "√(" + linearChildren(children) + ")"
	case node.Name == "mroot" && len(children) == 2:
		return "√[" + linear(children[1]) + "](" + linear(children[0]) + ")"
	case node.Name == "mspace":
		return " "
	case node.Name == "mtable":
		return linearJoined(children, "; ")
	case node.Name == "mtr" || node.Name == "mlabeledtr":
		return linearJoined(children, " ")
	case node.Name == "semantics" && len(children) > 0:
		return linear(children[0])
	}
	return linearChildren(children)
}

func linearChildren(children []*Node) string {
	var builder strings.Builder
	for index, child := range children {
		if isFunctionApplication(child) {
			if needsFunctionSpace(children, index) {
				builder.WriteByte(' ')
			}
			continue
		}
		part := linear(child)
		if child.Name == "mo" {
			part = spacedOperator(children, index, part)
		}
		builder.WriteString(part)
	}
	return builder.String()
}

func isFunctionApplication(node *Node) bool {
	return node.Name == "mo" && tokenString(node) == functionApplication
}

func needsFunctionSpace(children []*Node, index int) bool {
	next := nextVisible(children, index+1, 1)
	if next == nil {
		return false
	}
	text := strings.TrimSpace(linear(next))
	if text == "" {
		return false
	}
	return !strings.ContainsRune("([{⟨⌊⌈", []rune(text)[0])
}

func spacedOperator(children []*Node, index int, text string) string {
	trimmed := strings.TrimSpace(text)
	if trimmed == "," || trimmed == ";" {
		if nextVisible(children, index+1, 1) != nil {
			return trimmed + " "
		}
		return trimmed
	}
	if !altSpacedOps[trimmed] {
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

func linearJoined(children []*Node, separator string) string {
	parts := make([]string, len(children))
	for index, child := range children {
		parts[index] = linear(child)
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

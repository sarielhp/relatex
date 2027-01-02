package typstmath

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/mathml"
	"github.com/sarielhp/relatex/internal/mathtokens"
	"github.com/sarielhp/relatex/internal/stagefail"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
	"github.com/sarielhp/relatex/internal/xmltree"
)

// Math operators, lengths, scripts, limits, accents and grouping helpers.

func operator(text string) string {
	text = strtext.Strip(text)
	if text == "" {
		return ""
	}
	if text == "′" {
		return "prime"
	}
	if name, ok := mathNames[text]; ok {
		return name
	}
	if radicalSigns[text] || (multiLetterWord(text) && !slices.Contains(operators, text)) {
		return Quote(text)
	}
	return mathEscape(text)
}

// multiLetterWord reports whether text is two or more letters, or a letter and digits behind it (the operator H2): Typst math
// reads an unquoted one as variables or a symbol name (diag fails, in is ∈), never as a word.
func multiLetterWord(text string) bool {
	count := 0
	for _, char := range text {
		if !unicode.IsLetter(char) && (count == 0 || !unicode.IsDigit(char)) {
			return false
		}
		count++
	}
	return count > 1
}

// radicalSigns are the characters Typst math reads as root functions, which need an argument: a
// radical sign as a token of its own (a check mark in a table, papers6/0641) is quoted, the character.
var radicalSigns = map[string]bool{"√": true, "∛": true, "∜": true}

// mathText is TypstSourceMath#text.
func mathText(value string) string {
	value = strings.ReplaceAll(value, "\u00A0", " ")
	if strtext.Strip(value) == "" {
		return ""
	}
	if value == "*" {
		// \text{*} prints ASCII U+002A; a raw `*` in Typst math is U+2217.
		return `\*`
	}
	return Quote(value)
}

// styledWords is the text of an mtext in the font of its classes.
func styledWords(element *xmltree.Node, text string) string {
	if text == "" {
		return ""
	}
	classes := strings.Fields(element.Attrs["class"])
	if slices.Contains(classes, mathml.ItalicClass) {
		text = "italic(" + text + ")"
	}
	if slices.Contains(classes, mathml.MonoClass) {
		text = "mono(" + text + ")"
	}
	if slices.Contains(classes, mathml.SansClass) {
		text = "sans(" + text + ")"
	}
	if element.Attrs["mathvariant"] == "bold" || slices.Contains(classes, mathml.BoldClass) {
		text = "bold(" + text + ")"
	}
	return text
}

// Quote quotes value as a Typst math string literal.
func Quote(value string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(value) + `"`
}

// mathEscape: bracket pieces (an underbrace LuaMML drew from ⎰ ⎱) and corners (⌜ ⌝ ⌞ ⌟,
// used as operators like measure restriction 𝜇 ⌞ 𝐻) are delimiters to Typst too.
func mathEscape(value string) string {
	var builder strings.Builder
	for _, char := range value {
		if strings.ContainsRune(mathEscaped, char) || (char >= 0x239B && char <= 0x23B3) || (char >= 0x231C && char <= 0x231F) {
			builder.WriteByte('\\')
		}
		builder.WriteRune(char)
	}
	return builder.String()
}

// lineInRow is a rule set as a sign of the row (\rule{1cm}{0.4pt}): a line to write on. A shorter or thicker rule is part of a sign.
func lineInRow(element *xmltree.Node, fill string) string {
	height, depth := Length(element.Attrs["height"]), Length(element.Attrs["depth"])
	rule := drawnRule{width: Length(element.Attrs["width"]), height: height + depth}
	if rule.height <= 0 || !lineAlone(rule) {
		return ""
	}
	return "#box(width: " + drawnLength(rule.width) + ", height: " + drawnLength(rule.height) + ", baseline: " + drawnLength(depth) +
		", fill: " + drawnFill(fill) + ")"
}

// space: Typst's named spaces by width, in points at a 10pt size.
func space(element *xmltree.Node) string {
	if fill, ok := element.Attrs["mathbackground"]; ok {
		return lineInRow(element, fill)
	}
	width := Length(element.Attrs["width"])
	switch {
	case width < 1.2:
		return ""
	case width < 2.0:
		return "thin"
	case width < 2.5:
		return "med"
	case width < 6.0:
		return "thick"
	case width < 15:
		return "quad"
	}
	return "wide"
}

var ten = 10.0

// Length is TypstSourceMath#length: a recorded length in points, em at 10pt.
func Length(text string) float64 {
	number := rubyToF(text)
	if strings.HasSuffix(text, "em") {
		return float64(number * ten)
	}
	return number
}

var floatPrefix = regexp.MustCompile(`\A[ \t\n\v\f\r]*[+-]?(?:[0-9]+(?:_[0-9]+)*)?(?:\.[0-9]+(?:_[0-9]+)*)?(?:[eE][+-]?[0-9]+)?`)

// rubyToF is String#to_f: the leading decimal number, 0.0 without one.
func rubyToF(text string) float64 {
	match := strings.ReplaceAll(strtext.Strip(floatPrefix.FindString(text)), "_", "")
	if number, err := strconv.ParseFloat(match, 64); err == nil {
		return number
	}
	// A mantissa without digits before its exponent ("e5", ".e1") is no number.
	for end := len(match); end > 0; end-- {
		if number, err := strconv.ParseFloat(match[:end], 64); err == nil {
			return number
		}
	}
	return 0
}

func (m *MathWriter) scripts(element *xmltree.Node) string {
	children := element.Elements()
	expected := 1
	if element.Name == "msubsup" {
		expected = 2
	}
	if len(children) == 0 || len(children)-1 != expected {
		stagefail.Fail("Incomplete MathML %s", element.Name)
	}
	base, rest := children[0], children[1:]
	var sub, sup string
	if element.Name != "msup" {
		sub = m.script(rest[0])
	}
	if element.Name != "msub" {
		sup = m.script(rest[len(rest)-1])
	}
	if count, isPrime := primeCount(sup); isPrime {
		// M'_0 is msubsup(M, 0, ′): the subscript is not lost under the prime.
		var baseText string // written once: a base holds bases of its own
		if sub != "" {
			baseText, _ = m.besideBase(base)
		} else {
			baseText = m.node(base)
		}
		if baseText == "" && sub == "" {
			// A bare prime run: mergeEmptyScripts hangs it on a positioned token before it.
			return strings.Repeat("'", count)
		}
		return primed(baseText, sub, count)
	}
	text, told := m.besideBase(base)
	if m.size == displaySize && slices.Contains(limitNames, text) {
		text = "scripts(" + text + ")" // \lim\nolimits_i
	}
	if told {
		return attachLimits(text, sub, sup)
	}
	if scriptedBase(base) && !atom(text) {
		// {\sum_i}^2, {T_{ij}}^k: the outer script stands behind the inner ones, where Typst would join the two.
		return attachLimits(`class("normal", `+argument(text)+")", sub, sup)
	}
	return attach(text, sub, sup)
}

// scriptedBase: the base of a script has scripts or limits of its own.
func scriptedBase(base *xmltree.Node) bool {
	return slices.Contains([]string{"msub", "msup", "msubsup", "munder", "munderover"}, unwrapSole(base).Name)
}

// multiScripts: mmultiscripts (prescripts {}_a^b X and nested script levels): Typst's
// attach with bl:/tl: for the prescripts after the mprescripts marker and br:/tr: for
// the base's own postscript pair before it. More than one pair on a side fails, as before.
func (m *MathWriter) multiScripts(element *xmltree.Node) string {
	children := element.Elements()
	if len(children) < 1 {
		stagefail.Fail("Incomplete MathML mmultiscripts")
	}
	pre, post := m.scriptSides(children[1:])
	baseText := m.node(children[0])
	if len(pre) == 0 && len(post) == 2 {
		if text, ok := primedScripts(baseText, post[0], post[1]); ok {
			return text
		}
	}
	parts := appendScriptPair(appendScriptPair([]string{}, "bl", "tl", pre), "br", "tr", post)
	if baseText == "" {
		baseText = `""`
	}
	if len(parts) == 0 {
		return baseText
	}
	return "attach(" + argument(baseText) + ", " + strings.Join(parts, ", ") + ")"
}

// scriptSides: an mmultiscripts tail as its prescript pair (after the marker: MathML's
// prescripts) and its postscript pair (before the marker: the base's own scripts); any
// other shape refuses the formula, as before.
func (m *MathWriter) scriptSides(tail []*xmltree.Node) (pre, post []string) {
	seenMarker := false
	for _, child := range tail {
		if child.Name == "mprescripts" {
			seenMarker = true
			continue
		}
		if seenMarker {
			pre = append(pre, m.script(child))
		} else {
			post = append(post, m.script(child))
		}
	}
	if len(pre)%2 != 0 || len(post)%2 != 0 || len(pre) > 2 || len(post) > 2 {
		stagefail.Fail("Unsupported MathML mmultiscripts")
	}
	return pre, post
}

// primedScripts: a base with a prime superscript (and its subscript) as scripts writes it.
func primedScripts(baseText, sub, sup string) (string, bool) {
	count, isPrime := primeCount(sup)
	if !isPrime {
		return "", false
	}
	return primed(baseText, sub, count), true
}

// primed: a base with count primes and an optional subscript. Typst takes primes straight
// after an atom or a fenced group, and after a base that already ends in primes ({x'}' is
// one prime run); an empty base is "" ({}'_λ, papers3/0768, printed ()' before). Any other
// base of several tokens or with scripts ({2^*}' in papers4/1172, {x_0}', a row a + b) is one ordinary
// atom, class("normal", ...), which keeps the base's own scripts, sets the primes after them
// as TeX does, and draws no parentheses the model does not record: x_0' would put the
// prime in the subscript and 2^(ast.op)' prints (∗)′. A single symbol (≤′, ⊕′) keeps its class:
// it takes the primes straight, as before.
func primed(baseText, sub string, count int) string {
	if baseText == "" {
		baseText = `""`
	}
	core := strings.TrimRight(baseText, "'")
	if !atom(baseText) && !fenced(baseText) && !atom(core) && !fenced(core) && strings.ContainsAny(core, " _^") {
		baseText = `class("normal", ` + argument(baseText) + ")"
	}
	text := baseText + strings.Repeat("'", count)
	if sub != "" {
		text += "_" + group(sub)
	}
	return text
}

// fenced: a text that is one bracketed group, its opening bracket closed by its last
// character ((a + b), [x y]): Typst attaches scripts to the whole group.
func fenced(text string) bool {
	runes := []rune(text)
	if len(runes) < 2 || !strings.ContainsRune("([{", runes[0]) {
		return false
	}
	depth := 0
	quoted := false
	for index, char := range runes {
		if escapedAt(runes, index) {
			continue
		}
		switch {
		case char == '"':
			quoted = !quoted
		case quoted:
		case strings.ContainsRune("([{", char):
			depth++
		case strings.ContainsRune(")]}", char):
			depth--
			if depth == 0 && index < len(runes)-1 {
				return false
			}
		}
	}
	return depth == 0 && !quoted
}

// appendScriptPair: one (sub, sup) pair as attach arguments under the given names.
func appendScriptPair(parts []string, subName, supName string, pair []string) []string {
	if len(pair) == 2 {
		if pair[0] != "" {
			parts = append(parts, subName+": "+argument(pair[0]))
		}
		if pair[1] != "" {
			parts = append(parts, supName+": "+argument(pair[1]))
		}
	}
	return parts
}

func attach(base, sub, sup string) string {
	if base == "" {
		base = `""`
	}
	if !atom(base) {
		parts := []string{}
		if sub != "" {
			parts = append(parts, "b: "+argument(sub))
		}
		if sup != "" {
			parts = append(parts, "t: "+argument(sup))
		}
		return "attach(" + argument(base) + ", " + strings.Join(parts, ", ") + ")"
	}
	return attachLimits(base, sub, sup)
}

func (m *MathWriter) limits(element *xmltree.Node) string {
	children := element.Elements()
	expected := 1
	if element.Name == "munderover" {
		expected = 2
	}
	if len(children) == 0 || len(children)-1 != expected {
		stagefail.Fail("Incomplete MathML %s", element.Name)
	}
	base, rest := children[0], children[1:]
	var under, over *xmltree.Node
	if element.Name != "mover" {
		under = rest[0]
	}
	if element.Name != "munder" {
		over = rest[len(rest)-1]
	}
	if accent, ok := m.accented(element, base, under, over); ok {
		return accent
	}
	if text, ok := m.braceLimits(base, under, over); ok {
		return text
	}
	inner := m.limitsBase(base)
	if m.size != displaySize && over == nil && under.Name == "mo" && under.Attrs["stretchy"] == "true" {
		inner = "limits(" + argument(m.node(base)) + ")" // the arrow of \varprojlim is part of the name, and under it everywhere
	}
	var underText, overText string
	if under != nil {
		underText = m.script(under)
	}
	if over != nil {
		overText = m.script(over)
	}
	return attachLimits(inner, underText, overText)
}

// limitNames are Typst's own names whose limits it sets under and over them in a display.
var limitNames = []string{"det", "gcd", "inf", "lim", "liminf", "limsup", "max", "min", "sup"}

// movingNames are operators whose limits move beside them in a line of text, and which the model does not say so of:
// \varprojlim, \varinjlim and \varliminf.
var movingNames = []string{"lim←−", "lim−→", "lim_"}

// limitsMove reports whether the limits of a base stand under and over it in a display only, and beside it elsewhere.
func limitsMove(base *xmltree.Node) bool {
	name := strtext.Strip(base.Content())
	switch unwrapSole(base).Attrs["movablelimits"] {
	case "true":
		return true
	case "false":
		return false
	}
	return slices.Contains(operators, name) || slices.Contains(movingNames, name) || uprightName(base)
}

// typstLimits reports whether Typst moves the limits of a base beside it in a line of text, whatever the formula says.
func typstLimits(base *xmltree.Node) bool {
	return slices.Contains(limitNames, strtext.Strip(base.Content()))
}

// uprightName: upright letters of a word, \operatorname*{ess}, or of several in rows, \mathop{\arg\max}, or bold ones, \mathop{\mathbf{Pr}};
// one with \limits is marked in the model.
func uprightName(base *xmltree.Node) bool {
	return utf8.RuneCountInString(strtext.Strip(base.Content())) > 1 && uprightLetters(base)
}

func uprightLetters(node *xmltree.Node) bool {
	switch node.Name {
	case "mspace":
		return true
	case "mi":
		letter, _ := utf8.DecodeRuneInString(node.Content())
		_, variant, _ := mathtokens.DecodeAlphabet(letter)
		return node.Attrs["mathvariant"] == "normal" || utf8.RuneCountInString(node.Content()) > 1 || variant == "bold"
	case "mrow":
		return !slices.ContainsFunc(node.Elements(), func(part *xmltree.Node) bool { return !uprightLetters(part) })
	}
	return false
}

// limitsBase writes the base of limits so that Typst sets them where TeX does. Typst itself sets those of its own
// operators under and over them in a display and beside them elsewhere, and all others beside.
func (m *MathWriter) limitsBase(base *xmltree.Node) string {
	text := m.node(base)
	alone, sign := atom(text) || strtext.Size(text) == 1, strtext.Strip(base.Content())
	switch {
	case m.size != displaySize && limitsMove(base):
		if !alone || stacksMarks(sign) && !slices.Contains(large, sign) {
			return "scripts(" + argument(text) + ")"
		}
		return text
	case m.size == displaySize && atom(text) &&
		(slices.Contains(large, strtext.Strip(base.Content())) || slices.Contains(operators, text)):
		return text
	}
	return "limits(" + argument(text) + ")"
}

// unwrapSole is the innermost element of one that holds a single one.
func unwrapSole(node *xmltree.Node) *xmltree.Node {
	for len(node.Elements()) == 1 {
		node = node.Elements()[0]
	}
	return node
}

func attachLimits(base, under, over string) string {
	result := base
	if under != "" {
		result += "_" + group(under)
	}
	if over != "" {
		result += "^" + group(over)
	}
	return result
}

func (m *MathWriter) accented(element, base, under, over *xmltree.Node) (string, bool) {
	mark := over
	if mark == nil {
		mark = under
	}
	if mark == nil || (under != nil && over != nil) {
		return "", false
	}
	text := strtext.Strip(mark.Content())
	if over != nil && text == shortStroke {
		return m.barredLetter(base), true
	}
	if over != nil {
		if arrow, ok := m.fixedArrow(element, base, mark); ok {
			return arrow, true
		}
	}
	name, ok := accentName(mark, over != nil)
	if !ok {
		return "", false
	}
	if room, blank := blankRoom(base); blank && room >= minBlankLine && strings.HasSuffix(name, "line") {
		return name + "(#h(" + drawnLength(room) + "))", true // a line to write on, as long as printed
	}
	return m.drawnAccent(name, base), true
}

// blankRoom is the width of a base that is nothing but room (\underline{\hspace{2cm}}).
func blankRoom(base *xmltree.Node) (float64, bool) {
	if base.Name == "mspace" {
		_, drawn := base.Attrs["mathbackground"]
		width := Length(base.Attrs["width"])
		return width, !drawn && width > 0
	}
	if base.Name != "mrow" || len(base.Elements()) == 0 {
		return 0, false
	}
	room := 0.0
	for _, part := range base.Elements() {
		width, blank := blankRoom(part)
		if !blank {
			return 0, false
		}
		room += width
	}
	return room, true
}

// accentName is the Typst accent or line a mark over or under a base is; false for any other mark.
func accentName(mark *xmltree.Node, over bool) (string, bool) {
	if mark.Name != "mo" && mark.Name != "mi" {
		return "", false
	}
	table := underAccents
	if over {
		table = accents
	}
	name, ok := table[strtext.Strip(mark.Content())]
	return name, ok
}

// fixedArrowAccent reports whether the accent table names mark as an arrow accent:
// a fixed arrow over a base is \overset, while other non-accent marks (!, ∼) stay
// on the limits path.
func fixedArrowAccent(text string) bool {
	name, ok := accents[text]
	return ok && strings.HasPrefix(name, "arrow")
}

func atom(text string) bool {
	return text == `""` || closer.MatchString(text) || atomText.MatchString(text) || balancedGroup(text)
}

// balancedGroup: one call from its name to the bracket that closes it; escaped and quoted brackets are signs of the paper.
func balancedGroup(text string) bool {
	if !callStart.MatchString(text) {
		return false
	}
	depth, quoted := 0, false
	runes := []rune(text)
	for index, char := range runes {
		switch {
		case escapedAt(runes, index):
		case char == '"':
			quoted = !quoted
		case quoted:
		case char == '(':
			depth++
		case char == ')':
			depth--
			if depth == 0 {
				return index == len(runes)-1
			}
		}
	}
	return false
}

func group(text string) string {
	if single.MatchString(text) || balancedGroup(text) {
		return text
	}
	return "(" + balance(text) + ")"
}

// escapedAt: a backslash stands before the rune that is none itself: the quote after "C:\\" ends the words.
func escapedAt(runes []rune, at int) bool {
	first := at
	for first > 0 && runes[first-1] == '\\' {
		first--
	}
	return (at-first)%2 == 1
}

// argument: a function argument: its top-level commas and semicolons are content, not
// separators.
func argument(text string) string {
	runes := []rune(balance(text))
	if len(runes) == 0 {
		return `""`
	}
	var builder strings.Builder
	depth := 0
	quoted := false
	for index, char := range runes {
		escaped := escapedAt(runes, index)
		if char == '"' && !escaped {
			quoted = !quoted
		}
		if !quoted && !escaped && strings.ContainsRune("([{", char) {
			depth++
		}
		if !quoted && !escaped && strings.ContainsRune(")]}", char) {
			depth--
		}
		if depth == 0 && !quoted && strings.ContainsRune(",;", char) && !escaped {
			builder.WriteByte('\\')
		}
		builder.WriteRune(char)
	}
	return builder.String()
}

// opening and closing are the signs Typst reads as the two ends of a group, any of the one with any of the other.
const (
	opening = "([{⌈⌊⟅⟦⟨⟪⟬⟮⦃⦅⦇⦉⦋⦍⦏⦑⦓⦕⦗⧘⧚⧼"
	closing = ")]}⌉⌋⟆⟧⟩⟫⟭⟯⦄⦆⦈⦊⦌⦎⦐⦒⦔⦖⦘⧙⧛⧽"
)

// balance: delimiters without a partner (a half-open interval [0, 1)) are matched across
// kinds, as Typst pairs them; any left over is escaped so it cannot close a function call.
func balance(text string) string {
	runes := []rune(text)
	open := []int{}
	unmatched := []int{}
	quoted := false
	for index, char := range runes {
		if escapedAt(runes, index) {
			continue
		}
		if char == '"' {
			quoted = !quoted
		}
		if quoted {
			continue
		}
		if strings.ContainsRune(opening, char) {
			open = append(open, index)
		} else if strings.ContainsRune(closing, char) {
			if len(open) == 0 {
				unmatched = append(unmatched, index)
			} else {
				open = open[:len(open)-1]
			}
		}
	}
	marks := slices.Concat(unmatched, open)
	slices.Sort(marks)
	for _, at := range slices.Backward(marks) {
		runes = append(runes[:at], append([]rune{'\\'}, runes[at:]...)...)
	}
	return string(runes)
}

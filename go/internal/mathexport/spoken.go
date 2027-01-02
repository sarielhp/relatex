package mathexport

import (
	"regexp"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/langtag"
	"github.com/sarielhp/relatex/internal/language"
	"github.com/sarielhp/relatex/internal/mathintent"
	"github.com/sarielhp/relatex/internal/mathml"
)

// The one spoken form of a formula in English words. It reads the formula as it is written and gives
// it no meaning of its own: Y^T is "capital Y superscript capital T". The review page names
// a formula part by it (Spoken) and an English table header its formula (SpokenName; decision 095,
// amended 2026-12-21), where a meaning the author declared or approved is said instead.

// spokenMarks are the names of symbols that a screen reader often leaves out in plain text.
var spokenMarks = map[string]string{"⊤": "top", "⊺": "intercal", "⊥": "perp", "⟂": "perp", "∗": "star", "*": "star", "⋆": "star operator", "†": "dagger",
	"♯": "sharp", "♭": "flat", "♮": "natural", "′": "prime", "″": "double prime", "|": "bar", "∣": "bar", "‖": "double bar", "∥": "double bar",
	"⊨": "double turnstile", "⊧": "double turnstile", "⋅": "dot", "·": "dot", "∙": "bullet", "•": "bullet", "∘": "ring", "°": "degree", "∧": "wedge", "∨": "vee",
	"(": "open parenthesis", ")": "close parenthesis", "[": "open bracket", "]": "close bracket", "{": "open brace", "}": "close brace",
	",": "comma", ";": "semicolon", ":": "colon", "⟨": "open angle", "⟩": "close angle", "−": "minus", "+": "plus", "∖": "set minus",
	"±": "plus or minus", "×": "times", "÷": "divided by", "/": "slash", "∕": "slash", "%": "percent", "#": "number sign", "&": "ampersand", "=": "equals",
	"≠": "not equal to", "<": "less than", ">": "greater than", "≤": "less than or equal to", "≥": "greater than or equal to",
	"≪": "much less than", "≫": "much greater than", "≈": "approximately equal to", "∼": "tilde", "~": "tilde", "∝": "proportional to",
	"→": "right arrow", "←": "left arrow", "↑": "up arrow", "↓": "down arrow", "↔": "left right arrow",
	"⟶": "long right arrow", "⟵": "long left arrow", "⟷": "long left right arrow", "⟹": "long right double arrow",
	"⟸": "long left double arrow", "⟺": "long left right double arrow", "∈": "element of", "∉": "not an element of",
	"⊂": "subset of", "⊆": "subset of or equal to", "∪": "union", "∩": "intersection", "∀": "for all", "∃": "there exists", "∅": "empty set",
	"∞": "infinity", "∂": "partial", "∇": "nabla", "∆": "capital delta", "∑": "sum", "∏": "product", "∫": "integral",
	"⊕": "circled plus", "⊗": "circled times", "⊙": "circled dot", "…": "dots", "⋯": "dots", "⋮": "vertical dots", "⋱": "diagonal dots", "ℏ": "h bar", "✓": "check mark"}

// SignWord is the name a symbol is read by, for a text that is no formula; false when it has none.
func SignWord(sign string) (string, bool) {
	word, known := spokenMarks[sign]
	return word, known
}

// spokenGreek are the names of the small Greek letters. The variants are TeX's: \phi is ϕ and \varphi φ.
var spokenGreek = map[string]string{"α": "alpha", "β": "beta", "γ": "gamma", "δ": "delta", "ε": "variant epsilon", "ϵ": "epsilon", "ζ": "zeta",
	"η": "eta", "θ": "theta", "ϑ": "variant theta", "ι": "iota", "κ": "kappa", "ϰ": "variant kappa", "λ": "lambda", "μ": "mu", "µ": "micro", "ν": "nu", "ξ": "xi",
	"ο": "omicron", "π": "pi", "ϖ": "variant pi", "ρ": "rho", "ϱ": "variant rho", "σ": "sigma", "ς": "variant sigma", "τ": "tau", "υ": "upsilon", "φ": "variant phi",
	"ϕ": "phi", "χ": "chi", "ψ": "psi", "ω": "omega"}

// spokenAlphabets are the words for a mathematical alphabet; the plain ones have none.
var spokenAlphabets = map[string]string{"bold": "bold ", "bold-italic": "bold italic ", "script": "script ", "bold-script": "bold script ",
	"fraktur": "fraktur ", "bold-fraktur": "bold fraktur ", "double-struck": "double-struck ", "sans-serif": "sans serif ",
	"bold-sans-serif": "bold sans serif ", "sans-serif-italic": "sans serif italic ", "sans-serif-bold-italic": "bold sans serif italic ",
	"monospace": "monospace "}

// spokenBare are the concepts an author's macro puts on an operator's own letter.
var spokenBare = map[string]string{"probability": "probability", "expected-value": "expected value", "variance": "variance"}

// spokenAsWritten are the concepts whose reviewed wording explains a notation and does not read it.
var spokenAsWritten = []mathintent.Concept{mathintent.NamedSymbol, mathintent.NamedSpace, mathintent.SobolevSpace,
	mathintent.BinaryOperation, mathintent.FunctionApplication}

// unspokenConcepts are the concepts of decision 109 the reviewed vocabulary has no wording for.
var unspokenConcepts = []string{"floor", "ceiling", "binomial-coefficient", "factorial", "expected-value", "variance", "ket", "bra"}

// maxSpokenTokens is the size of a formula beyond which its words are no name.
const maxSpokenTokens = 20

var (
	// spokenPiece is a word or number with the hyphens and apostrophes inside it, or one other character.
	spokenPiece = regexp.MustCompile(`(?:\d+(?:[.,]\d+)+|[\p{Latin}\d]+)(?:(?:['’]-|['’-])(?:\d+(?:[.,]\d+)+|[\p{Latin}\d]+))*|.`)
	latinWord   = regexp.MustCompile(`\p{Latin}`)
	// spokenIntent is a concept applied to arguments.
	spokenIntent = regexp.MustCompile(`^([\p{L}_][\p{L}\p{N}_.-]*)(:[a-z]+)?\(([^()]*)\)$`)
)

// speaker reads one formula. failed says it met something it has no words for; bars counts the vertical bars.
type speaker struct {
	variants     map[rune]bool // the Greek letters of the paper that sound like another one it uses
	leading      *Node         // the script on nothing that may be said
	failed       bool
	tokens, bars int
}

// speech is a part's words; units counts what it is made of, so a part of one unit needs no end mark.
type speech struct {
	text  string
	units int
}

// Spoken reads a formula part aloud as it is written. What has no name stays as it is.
func Spoken(node *Node) string { return closeMeanings((&speaker{}).speak(node).text) }

// SpokenName is a formula's name in English words; ok is false when they would not say it well (a
// matrix, more than maxSpokenTokens tokens, a character or structure without words, an ambiguous
// extent). root is the collector's formula, authorTeX the author's verified TeX of it. A meaning
// the author's macros declare or the author approved is said; a draft awaiting review is not. A letter
// is a "variant epsilon" only in a paper that uses both forms (letters), as in its formulas.
func SpokenName(root *Node, authorTeX string, macros mathintent.Macros, meanings Meanings, letters PaperLetters) (name string, ok bool) {
	hash := MeaningHash(root)
	var settled []MeaningDraft
	for _, draft := range meanings[hash] {
		switch {
		case draft.Status == MeaningConfirmed || draft.Status == MeaningCorrected:
			settled = append(settled, draft)
		case draft.Status == MeaningDrafted && authorTeX != "":
			// The page's intents then mix the author's and the model's.
			return "", false
		}
	}
	tree, _ := projectFormulaMeanings(root, authorTeX, "", macros, nil, meaningPass{hash: hash, drafts: settled})
	reader := &speaker{leading: leadingScript(tree), variants: letters.variants}
	text := closeMeanings(reader.speak(tree).text)
	if reader.failed || reader.tokens > maxSpokenTokens || text == "" || reader.bars > 2 ||
		slices.ContainsFunc(tree.Descendants(), func(part *Node) bool { return moves(part, reader.tokens == 1) }) {
		return "", false
	}
	return text, true
}

// HeaderEnglish reports whether the formulas of a table header are named in English words: the
// document's language is known (tag, and source: how it is known) and English, or the languages the
// cell's own spans record, "" for the document's, all are.
func HeaderEnglish(tag, source string, spans []string) bool {
	if source == "" || source == language.SourceDefault {
		tag = ""
	}
	if len(spans) == 0 {
		return langtag.English(tag)
	}
	return !slices.ContainsFunc(spans, func(recorded string) bool {
		if recorded == "" {
			recorded = tag
		}
		return !langtag.English(recorded)
	})
}

// HeaderName is the name of a table header cell of formulas alone: their words when each has
// some, else their plain names.
func HeaderName(plain, words []string) string {
	if len(words) == 0 || slices.Contains(words, "") {
		return strings.Join(plain, " ")
	}
	return strings.Join(words, ", ")
}

// fail notes a part without words.
func (s *speaker) fail() { s.failed = true }

func (s *speaker) speak(node *Node) speech {
	if node.Name == mathml.StrikeElement && len(node.Elements()) == 1 {
		return s.strike(node)
	}
	if isCancelTo(node) {
		return s.cancelTo(node)
	}
	if meant, ok := s.meaning(node); ok {
		return meant
	}
	elements := node.Elements()
	switch {
	case slices.Contains(altSilent, node.Name) || node.Name == "mspace":
		return speech{}
	case slices.Contains(altTokens, node.Name) || len(elements) == 0:
		return s.token(node)
	case node.Name == "semantics":
		return s.speak(elements[0])
	}
	parts, complete := make([]speech, len(elements)), true
	for index := range elements {
		parts[index] = s.partSaid(node, index)
		complete = complete && (parts[index].text != "" || index == 0 && node == s.leading)
	}
	if complete {
		if text, ok := s.structure(node, elements, parts); ok {
			if parts[0].text == "" {
				text = onNothing(node, text)
			}
			return speech{text, 2}
		}
	}
	if !slices.Contains([]string{"math", "mrow", "mstyle", "mpadded", "msqrt"}, node.Name) {
		s.fail()
	}
	s.checkRow(elements, parts)
	joined := joinedSpeech(parts)
	if node.Name == "msqrt" {
		return speech{"square root of " + joined.text + ", end root", 2}
	}
	return joined
}

// partSaid reads a part of an element: an accent by its name, a script as the word that its letters make.
func (s *speaker) partSaid(node *Node, index int) speech {
	element := node.Elements()[index]
	if name, ok := accentName(node.Name, element); ok && index == 1 && (node.Name == "mover" || node.Name == "munder") {
		return speech{strings.ReplaceAll(name, "-", " "), 1}
	}
	if word, ok := s.scriptSaid(node, index); ok {
		return word
	}
	return s.speak(element)
}

// structure reads scripts, accents, fractions and roots with an index, all of whose parts have words.
func (s *speaker) structure(node *Node, elements []*Node, parts []speech) (string, bool) {
	count := len(parts)
	scripted := count == 2 && slices.Contains([]string{"msub", "msup", "mover", "munder"}, node.Name) ||
		count == 3 && slices.Contains([]string{"msubsup", "munderover"}, node.Name)
	if scripted {
		s.checkBase(elements[0], parts[0])
	}
	if (node.Name == "mover" || node.Name == "munder") && parts[0].units > 1 {
		s.fail() // what the mark stands over would not be heard: x^2 with a bar
	}
	base := parts[0].text
	if struck := struckBase(node); struck != nil && oneToken(struck) {
		base += strikeEnd
	}
	switch {
	case node.Name == "mfrac" && count == 2 && noLine(node):
		s.fail() // a stack (\atop, \binom) is no fraction
		return base + " above " + parts[1].text, true
	case node.Name == "mfrac" && count == 2:
		return "fraction " + base + " over " + parts[1].text + ", end fraction", true
	case node.Name == "mroot" && count == 2:
		return "root with index " + ended(parts[1], "index") + " of " + base + ", end root", true
	case !scripted:
		return "", false
	case node.Name == "msup" && elements[0].Name == "mn" && slices.Contains([]string{"∘", "°"}, strings.TrimSpace(tokenText(elements[1]))):
		return base + map[bool]string{true: " degree", false: " degrees"}[base == "1"], true
	case node.Name == "msup":
		return base + raised(parts[1]), true
	case node.Name == "msub":
		return base + " sub " + ended(parts[1], "sub"), true
	case node.Name == "msubsup":
		return base + " sub " + ended(parts[1], "sub") + raised(parts[2]), true
	case node.Name == "munderover":
		return base + " with " + parts[1].text + " below and " + parts[2].text + " above", true
	case node.Name == "mover":
		return base + " with " + parts[1].text + " above", true
	}
	return base + " with " + parts[1].text + " below", true
}

// meaningEnd surrounds the name of a meaning, or of a script that is only a sign, after its words, until closeMeanings knows what follows.
const meaningEnd = "\uE000"

var meaningEnds = regexp.MustCompile(meaningEnd + `([^` + meaningEnd + `]*)` + meaningEnd)

// closeMeanings says where a meaning ends when more follows: "the transpose of a, end transpose b" is
// not the transpose of a b.
func closeMeanings(text string) string {
	for strings.HasSuffix(text, meaningEnd) {
		text = strings.TrimSuffix(text, meaningEnd)
		text = text[:strings.LastIndex(text, meaningEnd)]
	}
	return meaningEnds.ReplaceAllString(text, ", end $1")
}

// spokenPrimes are the words of the primes TeX sets one after the other.
var spokenPrimes = map[string]string{"prime": "prime", "double prime": "double prime",
	strings.Repeat(" prime", 2)[1:]: "double prime", strings.Repeat(" prime", 3)[1:]: "triple prime"}

// raised reads a superscript: primes by their name alone, as they are said, anything else as a superscript.
func raised(part speech) string {
	if primes, ok := spokenPrimes[part.text]; ok {
		return " " + primes
	}
	return " superscript " + ended(part, "superscript")
}

// openSigns are the words of the signs that would take what follows as their operand.
var openSigns = signWords("+−±×÷⋅·/∕=≠<>≤≥≪≫≈∼~∝→←↔↑↓∈∉⊂⊆∪∩∧∨⊕⊗⊙|∣∥‖")

func signWords(signs string) map[string]bool {
	words := map[string]bool{}
	for _, sign := range signs {
		words[spokenMarks[string(sign)]] = true
	}
	return words
}

// ended marks the end of a script of several units: x_{i+1} is not x_i + 1. The end of a script that is only
// a sign is said when anything follows (closeMeanings): A^- B is not A^{-B}.
func ended(part speech, kind string) string {
	switch {
	case part.units > 1:
		return part.text + ", end " + kind
	case openSigns[part.text] || strings.HasPrefix(part.text, "not "):
		return part.text + meaningEnd + kind + meaningEnd
	}
	return part.text
}

// checkBase fails for a row of several units as a base unless fences enclose it: its extent would not
// be heard.
func (s *speaker) checkBase(node *Node, base speech) {
	for slices.Contains(altWrapper, node.Name) && len(node.Elements()) == 1 {
		node = node.Elements()[0]
	}
	if base.units > 1 && slices.Contains(altWrapper, node.Name) && !fenced(base.text) {
		s.fail()
	}
}

// fenced reports whether one pair of fences encloses all of the words.
func fenced(text string) bool {
	words, depth := strings.Fields(text), 0
	for index, word := range words {
		switch word {
		case "open":
			depth++
		case "close":
			depth--
		}
		if depth == 0 && index != len(words)-2 && index != len(words)-1 {
			return false
		}
	}
	return len(words) > 0 && words[0] == "open" && depth == 0
}

func joinedSpeech(parts []speech) speech {
	var words []string
	units := 0
	for _, part := range parts {
		if part.text != "" {
			words = append(words, part.text)
			units += part.units
		}
	}
	return speech{strings.Join(words, " "), units}
}

// uncertainLetters have two readings: TeX's \Re and \Im print the glyphs recorded as these letters, a dotless
// letter would be heard as the dotted one, and ϴ is no other letter's capital.
const uncertainLetters = "ℛℐℜℑıȷ𝚤𝚥ϴ"

// token reads a token's characters.
func (s *speaker) token(node *Node) speech {
	text := strings.Map(plainLetter, tokenText(node))
	if strings.ContainsAny(text, uncertainLetters) {
		s.fail()
	}
	s.bars += strings.Count(text, "|") + strings.Count(text, "∣") + strings.Count(text, "‖") + strings.Count(text, "∥")
	if words := namedSign(node); words != "" {
		s.tokens++
		return speech{words, 1}
	}
	if unreadable.MatchString(text) {
		s.fail()
		s.tokens++
		return speech{unreadableSign, 1}
	}
	if struckSign(text) != "" {
		words, known := struckSpeech(text)
		if !known {
			s.fail()
		}
		s.tokens++
		return speech{words, 1}
	}
	var words []speech
	for piece := range strings.FieldsSeq(text) {
		words = append(words, s.piece(piece)...)
	}
	if len(words) > 0 {
		s.tokens++
	}
	return joinedSpeech(words)
}

// piece reads a token's text without white space: words, numbers, letters of other alphabets, marks.
func (s *speaker) piece(text string) []speech {
	var words []speech
	for _, part := range runs(text, "", false) {
		style, known := spokenAlphabets[part.variant]
		if part.variant != "" && !known {
			part.variant = ""
		}
		for _, found := range spokenPiece.FindAllString(part.text, -1) {
			if found == "." && len(words) > 0 && strings.HasSuffix(text, ".") {
				continue
			}
			words = append(words, speech{style + s.word(found, part.variant), 1})
		}
	}
	return words
}

// word reads one word, number, letter or mark of the given alphabet.
func (s *speaker) word(text, variant string) string {
	if name, ok := spokenMarks[text]; ok {
		return name
	}
	if name, ok := spokenGreek[text]; ok {
		letter := []rune(text)[0]
		if form, two := variantForms[letter]; two && form.plain != 'π' && !s.variants[letter] {
			return form.name
		}
		return name
	}
	if name, ok := spokenGreek[strings.ToLower(text)]; ok {
		return "capital " + strings.TrimPrefix(name, "variant ")
	}
	single, capital := len([]rune(text)) == 1, strings.ToUpper(text) == text && strings.ToLower(text) != text // ß has no capital
	switch {
	case !latinWord.MatchString(text):
		if text[0] < '0' || text[0] > '9' {
			s.fail()
		}
	case variant == "double-struck" && !capital:
		s.fail()
	case single && capital && variant != "double-struck":
		return "capital " + text
	}
	return text
}

// meaning reads a part whose intent says what it means: an accent over a base, a concept the
// author's macro names or the author approved, or the author's own words for an operator.
func (s *speaker) meaning(node *Node) (speech, bool) {
	intent := node.Get("intent")
	if words, ok := spokenBare[intent]; ok {
		s.tokens++
		return speech{words, 1}, true
	}
	if text, ok := tableauText(node, " ", func(held *Node) string { return s.speak(held).text }); ok {
		return speech{text, 2}, true
	}
	match := spokenIntent.FindStringSubmatch(intent)
	if match == nil {
		if strings.Contains(intent, "(") {
			s.fail()
		}
		return speech{}, false
	}
	concept := mathintent.Concept(match[1])
	if slices.Contains(spokenAsWritten, concept) {
		return speech{}, false
	}
	arguments, ok := s.arguments(node, match[3])
	if !ok || slices.Contains(unspokenConcepts, match[1]) {
		s.fail()
		return speech{}, false
	}
	words := strings.ReplaceAll(match[1], "-", " ")
	if match[2] == ":postfix" && strings.HasPrefix(match[3], "$speech-a") {
		if arguments[0].units > 1 {
			s.fail()
		}
		return speech{arguments[0].text + " with " + words + " above", 2}, true
	}
	texts := make([]string, len(arguments))
	for index, argument := range arguments {
		texts[index] = argument.text
	}
	text, complete := mathintent.Say(concept, texts)
	if text == "" {
		text, complete = strings.TrimSpace(words+" "+strings.Join(texts, " ")), true
	}
	if !complete {
		s.fail()
	}
	return speech{text + meaningEnd + words + meaningEnd, 2}, true
}

// arguments are the words of an intent's arguments, each a named part below node or a number.
func (s *speaker) arguments(node *Node, list string) ([]speech, bool) {
	var result []speech
	for argument := range strings.SplitSeq(list, ",") {
		argument = strings.TrimSpace(argument)
		name, named := strings.CutPrefix(argument, "$")
		if !named {
			result = append(result, speech{argument, 1})
			continue
		}
		below := node.Descendants()
		index := slices.IndexFunc(below, func(part *Node) bool { return part != node && part.Get("arg") == name })
		if index < 0 {
			return nil, false
		}
		words := s.speak(below[index])
		if words.text == "" {
			return nil, false
		}
		result = append(result, words)
	}
	return result, true
}

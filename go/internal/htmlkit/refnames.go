package htmlkit

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// Accessible names of cross-references (plan accessibility §7.2.2, decision 111): a reference's
// text is its number ("3.2"), and the word of its kind ("Theorem") sits in the sentence before it,
// out of reach in a screen reader's links list (WCAG 2.4.4). The name is "<Kind> <link text>", so
// it holds the visible text (WCAG 2.5.3), given only when the link's own text does not say the word
// and the sentence does not or the number alone would name links to two things. The fixed kinds are English; a theorem's title is the author's word.

// ReferenceNames names the links to the nodes of one document; the page writer and the page check
// share it.
type ReferenceNames struct {
	doc     *paperdoc.Document
	parents map[string]string
	// titles are the theorem-like environments' titles by counter (counterTitles).
	titles map[string][]string
	// targets are what the links that show a number lead to, by the number (sharedNumber).
	targets map[string]map[string]bool
}

// NewReferenceNames is the naming of doc's cross-references.
func NewReferenceNames(doc *paperdoc.Document) *ReferenceNames { return &ReferenceNames{doc: doc} }

// kindWords are the words and abbreviations that already say a kind in the sentence.
var kindWords = []string{
	"Thm", "Theorem", "Lem", "Lemma", "Prop", "Proposition", "Cor", "Corollary", "Def", "Definition",
	"Sec", "Section", "§", "Eq", "Eqs", "Equation", "Equations", "Fig", "Figs", "Figure", "Figures",
	"Tab", "Table", "Tables", "Chapter", "Ch", "Appendix", "App", "Item",
	"Alg", "Algorithm", "Algorithms", "Listing", "Listings", "Line", "Lines", "Exercise", "Exercises",
}

// wholeNumber is a page number as printed, a roman one in small letters; a lone c or l is a letter.
var wholeNumber = regexp.MustCompile(`^(\d+|[ivxl]*[ivx][ivxl]*)$`)

// OtherNumber reports whether a link's text is a number other than its label's, the page a \pageref prints: 81 for Lemma
// 8.2.13 on page 81 is no "Lemma 81".
func (n *ReferenceNames) OtherNumber(text, name string) bool {
	label := n.doc.Labels[name]
	if label == nil || label.Number == nil || !wholeNumber.MatchString(strings.Trim(strings.TrimSpace(text), "()")) {
		return false
	}
	parts := strings.FieldsFunc(bareNumber(*label.Number), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
	return !slices.Contains(parts, bareNumber(text))
}

// Name is a cross-reference's accessible name: "<Kind> <link text>", or "" when its
// target's kind is unknown or a theorem without a title, when the document's language is not
// English (the fixed kinds are English), when the link's text already holds the word or is a page number, or when the
// text span before it ends with the word or a known abbreviation and no link to another thing shows
// the same number. previous is that span's text, "" when it is no text span (a formula says nothing).
func (n *ReferenceNames) Name(text, label, target, previous string) string {
	text = strings.Join(strings.Fields(text), " ")
	if text == "" || n.OtherNumber(text, label) {
		return ""
	}
	kind, fixed := n.Kind(label, target)
	if kind == "" {
		return ""
	}
	if fixed && !EnglishOf(n.doc) {
		return ""
	}
	if strings.Contains(strings.ToLower(text), strings.ToLower(kind)) {
		return ""
	}
	first := text
	if i := strings.IndexByte(first, ' '); i >= 0 {
		first = first[:i]
	}
	first = strings.TrimSuffix(strings.TrimPrefix(first, "("), ".")
	if strings.EqualFold(first, kind) {
		return ""
	}
	for _, word := range kindWords {
		if strings.EqualFold(first, word) {
			return ""
		}
	}
	if saysKind(previous, kind) && !n.sharedNumber(text) {
		return ""
	}
	return kind + " " + text
}

// saysKind is whether the text span before a link ends with the kind's word or a known
// abbreviation (case-insensitively, without a final dot), so the sentence already says it.
func saysKind(previous, kind string) bool {
	token := strings.TrimRightFunc(previous, func(r rune) bool {
		return r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '(' || r == '[' || r == '~' || r == '\u00a0'
	})
	token = strings.TrimSuffix(token, ".")
	if token == "" {
		return false
	}
	if hasWordSuffix(token, kind) {
		return true
	}
	for _, word := range kindWords {
		if hasWordSuffix(token, word) {
			return true
		}
	}
	return false
}

// hasWordSuffix is whether text ends with word as a whole word: a letter or digit before it
// keeps them apart ("March" does not end with "Ch", "(Definition" does).
func hasWordSuffix(text, word string) bool {
	lower, suffix := strings.ToLower(text), strings.ToLower(word)
	if !strings.HasSuffix(lower, suffix) {
		return false
	}
	before := lower[:len(lower)-len(suffix)]
	if before == "" {
		return true
	}
	r, _ := utf8.DecodeLastRuneInString(before)
	return !unicode.IsLetter(r) && !unicode.IsDigit(r)
}

// Parents is the document's child -> parent map, read once.
func (n *ReferenceNames) Parents() map[string]string {
	if n.parents != nil {
		return n.parents
	}
	parents := map[string]string{}
	for id, node := range n.doc.Nodes {
		if node == nil {
			continue
		}
		for _, child := range node.Children {
			parents[child] = id
		}
	}
	n.parents = parents
	return parents
}

// FormulaLink names a link after a formula, which stands alone: no sentence says the kind for it.
func (n *ReferenceNames) FormulaLink(label, target, text string) string {
	if named := n.Name(text, label, target, ""); named != "" {
		return named
	}
	text = strings.Join(strings.Fields(text), " ")
	// A tie inside a formula leaves no space in the printed words ("Lemma4.1.9").
	if kind, _ := n.Kind(label, target); kind != "" {
		if number, found := strings.CutPrefix(text, kind); found && number != "" && unicode.IsDigit([]rune(number)[0]) {
			return kind + " " + number
		}
	}
	return text
}

// NoteName is what a note is called: "Footnote", "Endnote" or "Margin note".
func NoteName(note *paperdoc.Node) string {
	switch note.ResolvedNoteKind() {
	case paperdoc.NoteKindEndnote:
		return "Endnote"
	case paperdoc.NoteKindMarginpar:
		return "Margin note"
	default:
		return "Footnote"
	}
}

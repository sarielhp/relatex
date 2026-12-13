package typstsource

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// Author marks (frontmarks.go, split from front.go): the printed marks and called notes read
// after each author's name in the author blocks, and how they render.

// markPart: one printed mark: a text token, or the math span the model set it in (kept, so the
// mark prints as the same formula).
type markPart struct {
	text string
	span *paperdoc.Span
}

// markItem: one piece of an author block in reading order, for reading the marks after a name.
type markItem struct {
	kind  string // "text", "math", "note", "break"
	text  string
	super bool
	span  *paperdoc.Span
	note  *paperdoc.Node
}

// authorItems: the author blocks' spans in reading order, a break between blocks.
func (e *exporter) authorItems() []markItem {
	items := []markItem{}
	for _, id := range e.authorBlocks {
		for _, span := range blockSpans(e.node(id)) {
			switch span.Type {
			case "text", "symbol":
				items = append(items, markItem{kind: "text", text: ptrText(span.Text), super: ptrText(span.Script) == "super"})
			case "math":
				items = append(items, markItem{kind: "math", text: e.mathText(span), span: span})
			case "note_reference":
				items = append(items, markItem{kind: "note", note: e.node(reqStr(span.Target, "target"))})
			default:
				items = append(items, markItem{kind: "break"})
			}
		}
		items = append(items, markItem{kind: "break"})
	}
	return items
}

// indexAuthorMarks: each author's printed marks and called notes, read in order: an author's
// name is searched after the previous author's, so a block listing several names serves all.
func (e *exporter) indexAuthorMarks() {
	items := e.authorItems()
	// In the shared-list form a mark right before an affiliation's text labels that affiliation,
	// not the name before it (the last author's name stands next to the list's first mark).
	affixes := []string{}
	if !e.perAuthor {
		for _, author := range e.authors {
			for _, affiliation := range author.affiliations {
				if text := comparableText(affiliation); text != "" && !e.isAuthorName(affiliation) {
					affixes = append(affixes, text)
				}
			}
		}
	}
	from := 0
	for index := range e.authors {
		marks, notes, end := readMarks(items, comparableText(e.authors[index].name), from, affixes)
		e.authors[index].marks = marks
		e.authors[index].notes = notes
		if end >= 0 {
			from = end
		}
	}
}

// readMarks finds the name in the items (from the item index `from` on) and reads what the model
// printed right after it: marks (digits and symbols, letters only where raised or in math) and the
// notes it calls, up to the first text of words. It returns the item index to continue from, or -1
// when the name is not found: no marks then.
func readMarks(items []markItem, name string, from int, affixes []string) (marks []markPart, notes []*paperdoc.Node, end int) {
	if name == "" {
		return nil, nil, -1
	}
	flat := ""
	starts := []int{}
	for _, item := range items {
		starts = append(starts, len(flat))
		if item.kind == "text" && item.text != "" {
			flat += comparableText(item.text)
		}
	}
	base := 0
	if from < len(starts) {
		base = starts[from]
	}
	at := strings.Index(flat[base:], name)
	if at < 0 {
		return nil, nil, -1
	}
	last := base + at + len(name)
	index := itemEndingAt(items, starts, last)
	if index < 0 {
		return nil, nil, -1
	}
	rest := restAfter(items[index].text, last-starts[index])
	marks, notes = marksOf(items[index+1:], rest, affixes)
	return marks, notes, index + 1
}

// itemEndingAt: the text item whose comparable text ends the name at byte `last` of the joined text.
func itemEndingAt(items []markItem, starts []int, last int) int {
	for index, item := range items {
		if item.kind != "text" || comparableText(item.text) == "" {
			continue
		}
		if starts[index] < last && last <= starts[index]+len(comparableText(item.text)) {
			return index
		}
	}
	return -1
}

// restAfter: the raw text after the first `count` comparable bytes of text.
func restAfter(text string, count int) string {
	seen := 0
	for position, char := range text {
		if seen >= count {
			return text[position:]
		}
		if letterOrNumber(char) {
			seen += len(comparableText(string(char)))
		}
	}
	return ""
}

// marksOf: the marks in rest (the unread text of the name's own span) and in the items after it,
// until the first piece of ordinary text; with the notes the items call. A mark directly before
// an affiliation's text labels that affiliation (affixes), not this name, and stops the reading.
func marksOf(items []markItem, rest string, affixes []string) (marks []markPart, notes []*paperdoc.Node) {
	if strip(rest) != "" {
		tokens, ok := markTokens(rest, false)
		if !ok || textStartsAffiliation(items, affixes) {
			return nil, nil
		}
		marks = appendTokens(marks, tokens)
	}
	for index, item := range items {
		var stop bool
		marks, notes, stop = collectMark(item, items[index+1:], affixes, marks, notes)
		if stop {
			return marks, notes
		}
	}
	return marks, notes
}

// collectMark: one item after a name as a mark (or a called note); stop when the reading ends:
// ordinary text, a break, or a mark that labels a following affiliation.
func collectMark(item markItem, rest []markItem, affixes []string, marks []markPart, notes []*paperdoc.Node) ([]markPart, []*paperdoc.Node, bool) {
	switch item.kind {
	case "note":
		return marks, append(notes, item.note), false
	case "math":
		if len(mathMarks(item.text)) == 0 && !isOrcidMark(item.text) {
			return marks, notes, false
		}
		if textStartsAffiliation(rest, affixes) {
			return marks, notes, true
		}
		return append(marks, markPart{text: strip(item.text), span: item.span}), notes, false
	case "text":
		if strip(item.text) == "" || strip(item.text) == "," {
			return marks, notes, false
		}
		tokens, ok := markTokens(item.text, item.super)
		if !ok || textStartsAffiliation(rest, affixes) {
			return marks, notes, true
		}
		return appendTokens(marks, tokens), notes, false
	default:
		return marks, notes, true
	}
}

// textStartsAffiliation: the next text item (past blanks, commas and called notes) starts with
// one of the affiliations.
func textStartsAffiliation(items []markItem, affixes []string) bool {
	for _, item := range items {
		switch item.kind {
		case "text":
			if strip(item.text) == "" || strip(item.text) == "," {
				continue
			}
			flat := comparableText(item.text)
			for _, affix := range affixes {
				if strings.HasPrefix(flat, affix) {
					return true
				}
			}
			return false
		case "note":
			continue
		default:
			return false
		}
	}
	return false
}

func appendTokens(marks []markPart, tokens []string) []markPart {
	for _, token := range tokens {
		marks = append(marks, markPart{text: token})
	}
	return marks
}

// renderMarks: the marks as Typst content, comma-joined: a math mark as its own formula.
func (e *exporter) renderMarks(parts []markPart) string {
	rendered := make([]string, len(parts))
	for index, part := range parts {
		if part.span != nil {
			rendered[index] = strip(e.inline([]*paperdoc.Span{part.span}, "", 0))
		} else {
			rendered[index] = escape(part.text)
		}
	}
	return strings.Join(rendered, ",")
}

// markSymbols: the symbols classes print as author marks.
const markSymbols = "*∗†‡§¶#⋆★✉•●"

// markTokens: the marks of a text piece: its comma- or space-separated tokens of up to three
// characters, each digits or mark symbols (letters too when the piece is raised). Not a mark piece
// (ordinary words) reports false.
func markTokens(text string, raised bool) ([]string, bool) {
	tokens := []string{}
	for _, token := range strings.FieldsFunc(text, func(char rune) bool { return char == ',' || isSpace(char) }) {
		if len([]rune(token)) > 3 || !markToken(token, raised) {
			return nil, false
		}
		tokens = append(tokens, token)
	}
	return tokens, true
}

func markToken(token string, raised bool) bool {
	for _, char := range token {
		if !unicode.IsDigit(char) && !strings.ContainsRune(markSymbols, char) && !(raised && unicode.IsLetter(char)) {
			return false
		}
	}
	return true
}

// orcidMark: a math span holding an ORCID iD ("[0000−0003−1180−2159]", llncs \orcidID,
// papers3/0812): longer than a mark token, yet the mark the model printed after the name.
var orcidMarkPattern = regexp.MustCompile(`\A[\[(]?\d{4}[-−]\d{4}[-−]\d{4}[-−][0-9Xx]{4}[\])]?\z`)

func isOrcidMark(text string) bool {
	return orcidMarkPattern.MatchString(strings.ReplaceAll(strip(text), " ", ""))
}

// mathMarks: a math span after a name is a mark; its tokens (up to three characters each).
func mathMarks(text string) []string {
	tokens := []string{}
	for _, token := range strings.FieldsFunc(text, func(char rune) bool { return char == ',' || isSpace(char) }) {
		if len([]rune(token)) <= 3 {
			tokens = append(tokens, token)
		}
	}
	return tokens
}

// blockSpans: a block's spans, table grids (nested ones too) flattened to their cells' spans.
func blockSpans(node *paperdoc.Node) []*paperdoc.Span {
	return flattenSpans(node.Content)
}

func flattenSpans(content []*paperdoc.Span) []*paperdoc.Span {
	spans := []*paperdoc.Span{}
	for _, span := range content {
		if span.Type != "table_grid" {
			spans = append(spans, span)
			continue
		}
		if span.Grid != nil {
			for _, cell := range span.Grid.Cells {
				spans = append(spans, flattenSpans(cell.Content)...)
			}
		}
	}
	return spans
}

package frontpage

import (
	"slices"
	"strings"
)

// The word a class prints over the abstract is its heading: alone on its line ("Abstract", which the abstract's blocks
// leave out) or run in at the start of the first block ("Abstract—We ..."). The document keeps it as the text it is; the
// page and the tagged PDF announce it (decision 088, amendment 6). A class that prints no word (revtex) has none.

// AbstractSpan is a span of a block as AbstractWordOf reads it.
type AbstractSpan struct {
	Type string // the span's type: text, math, rule, ...
	Text string
	Font int64 // the text's font, 0 when none is recorded
}

// AbstractWord is where the word is printed: the id of its block, and whether the block's first span is the word and
// the abstract goes on after it.
type AbstractWord struct {
	Block string
	RunIn bool
}

// AbstractWordOf finds the word printed over the abstract whose blocks are abstract, in a document's block order. spans
// gives a paragraph's spans, and nothing for a block of another type (a heading is one already). Where no abstract is typed, the word is
// looked for in what stands before the first heading.
func AbstractWordOf(order, abstract []string, spans func(id string) []AbstractSpan, heading func(id string) bool) AbstractWord {
	if len(abstract) == 0 {
		return abstractByHand(order, spans, heading)
	}
	if len(abstract) > 1 && isAbstractWord(joinedText(spans(abstract[0]))) {
		return AbstractWord{Block: abstract[0]}
	}
	before := slices.Index(order, abstract[0]) - 1
	for before >= 0 && onlyRules(spans(order[before])) {
		before--
	}
	if before >= 0 && isAbstractWord(joinedText(spans(order[before]))) {
		return AbstractWord{Block: order[before]}
	}
	if runInWord(spans(abstract[0])) {
		return AbstractWord{Block: abstract[0], RunIn: true}
	}
	return AbstractWord{}
}

// abstractByHand is the first paragraph before a heading that prints the word over an abstract set by hand, {\bf Abstract}, with text behind
// it, or that begins with the word in a font of its own.
func abstractByHand(order []string, spans func(id string) []AbstractSpan, heading func(id string) bool) AbstractWord {
	if end := slices.IndexFunc(order, heading); end >= 0 {
		order = order[:end]
	}
	for at, id := range order {
		own := spans(id)
		if runInWord(own) {
			return AbstractWord{Block: id, RunIn: true}
		}
		if isAbstractWord(joinedText(own)) {
			if slices.ContainsFunc(order[at+1:], func(next string) bool {
				return strings.TrimSpace(joinedText(spans(next))) != "" || hasFormula(spans(next))
			}) {
				return AbstractWord{Block: id}
			}
			return AbstractWord{}
		}
	}
	return AbstractWord{}
}

func hasFormula(spans []AbstractSpan) bool {
	return slices.ContainsFunc(spans, func(span AbstractSpan) bool { return span.Type == "math" })
}

// runInWord reports whether the first span is the word alone, set in a font of its own, and text follows it. Without a
// point or dash behind it, a word that comes again in the same font is one of the text ("Abstract \emph{nonsense} is").
func runInWord(spans []AbstractSpan) bool {
	if len(spans) < 2 || spans[0].Type != "text" || !isAbstractWord(spans[0].Text) {
		return false
	}
	word, next := spans[0], spans[1]
	if next.Type != "text" || word.Font == 0 || next.Font == word.Font {
		return false
	}
	return strings.ContainsAny(word.Text+firstRune(next.Text), labelMarks) ||
		!slices.ContainsFunc(spans[2:], func(span AbstractSpan) bool { return span.Type == "text" && span.Font == word.Font })
}

// labelMarks may end the word over an abstract ("Abstract.", "Abstract:", "Abstract—").
const labelMarks = ".:—–"

func isAbstractWord(text string) bool {
	return strings.EqualFold(strings.TrimRight(strings.TrimSpace(text), labelMarks), "abstract")
}

func firstRune(text string) string {
	for _, r := range strings.TrimLeft(text, rubySpace) {
		return string(r)
	}
	return ""
}

// joinedText is the text of a block of text alone, "" for one that holds anything else.
func joinedText(spans []AbstractSpan) string {
	var text strings.Builder
	for _, span := range spans {
		if span.Type != "text" {
			return ""
		}
		text.WriteString(span.Text)
	}
	return text.String()
}

func onlyRules(spans []AbstractSpan) bool {
	return len(spans) > 0 && !slices.ContainsFunc(spans, func(span AbstractSpan) bool { return span.Type != "rule" })
}

package html

import (
	"strings"

	"github.com/sarielhp/relatex/internal/figdesc"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// A citation link printed in several pieces (ABB$^{+}$05: a text, a formula and a text) is one
// link: an uninterrupted run of its pieces in one content list is one <a data-citation-run> that
// holds each piece as the span it would be outside a link, with the identities, href, name and
// place once. Anything else between two pieces (a line break, a run-in heading's edge, other
// text) ends the run, and the link's next run is a continuation.

// citationRunCSS: the nowrap wrapper that keeps a formula with its punctuation (data-join) may
// open before a run or close after it; inside the run lines still break, so a long citation is
// never one unbreakable box and only the break next to the punctuation is kept, as between two
// pieces. A formula inside a run does not scroll on its own (reflowCSS makes a narrow page's
// formulas scrollers, which a browser may put in the Tab order): no focusable content inside a
// link.
const citationRunCSS = "[data-join] > [data-citation-run] { white-space: normal; }\n" +
	"[data-citation-run] [data-kind=\"math\"] { max-width: none; overflow: visible; }\n"

// citationRunPiece reports whether a span may be part of a run: citationSpan would make a link of
// its <span>.
func citationRunPiece(span *paperdoc.Span) bool {
	return span.CitationLink != nil && !span.LineBreak && span.ExternalLink == nil &&
		(span.Type == "text" || span.Type == "math")
}

func samePointed(a, b *int64) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && *a == *b)
}

// samePrintedLink reports whether two spans are pieces of one printed link.
func samePrintedLink(a, b *paperdoc.Span) bool {
	return citationRunPiece(a) && citationRunPiece(b) && *a.CitationLink == *b.CitationLink &&
		samePointed(a.Citation, b.Citation) && samePointed(a.BibliographyEntry, b.BibliographyEntry)
}

// citationRunEnd is the end (exclusive) of the run that starts at content[start], start+1 for a
// single span. A run does not cross boundary, the end of a run-in heading's span.
func citationRunEnd(content []*paperdoc.Span, start int, boundary joinRun) int {
	end := start + 1
	for end < len(content) && !boundary.crosses(end) && samePrintedLink(content[start], content[end]) {
		end++
	}
	return end
}

// writeCitationRun writes content[start:end] as one link. The nowrap wrapper of a formula stays
// outside the link: it may open before the run and closes after it, as after its last piece.
func (p *Paper) writeCitationRun(content []*paperdoc.Span, start, end int, joins *joinRun, write func(int) string) string {
	pieces := []string{}
	p.inCitationRun = true
	for index := start; index < end; index++ {
		pieces = append(pieces, write(index))
	}
	p.inCitationRun = false
	return joins.formula(content, end-1, p.citationRunLink(content[start:end], pieces))
}

// hiddenPiece reports whether a written piece is hidden from assistive technology (hiddenText).
func hiddenPiece(html string) bool {
	tag, _, _ := strings.Cut(html, ">")
	return strings.Contains(tag, ` aria-hidden="true"`)
}

// shownPieces is what a run shows to assistive technology: its pieces that are not hidden, or
// all of them when every one is (hidden reports that case).
func shownPieces(pieces []string) (shown string, hidden bool) {
	var visible strings.Builder
	hidden = true
	for _, piece := range pieces {
		if !hiddenPiece(piece) {
			visible.WriteString(piece)
			hidden = false
		}
	}
	if hidden {
		return strings.Join(pieces, ""), true
	}
	return visible.String(), false
}

// citationRunLink wraps the written pieces of a run in their one link. A run with a formula is
// named by all it shows (a formula's content alone may name nothing), one that shows nothing by
// its bibliography entry, and a run of text is named by its own content. A run whose pieces are
// all hidden (the author's invisible ink) is hidden and leaves the Tab order, as each piece's
// own link did; a partly hidden run is a link to what shows, and its name leaves the rest out.
func (p *Paper) citationRunLink(spans []*paperdoc.Span, pieces []string) string {
	head := spans[0]
	link, entry := p.citationTarget(*head.CitationLink)
	math := false
	for _, span := range spans {
		math = math || span.Type == "math"
	}
	visible, hidden := shownPieces(pieces)
	shown := nameText(visible)
	label := citationLabel{}
	if !figdesc.HasText(shown) {
		label = p.entryName(entry)
	} else if math {
		label = citationLabel{name: shown}
	}
	pieces, trim := p.trimRunLink(pieces)
	inner := strings.Join(pieces, "")
	if math && figdesc.HasText(shown) {
		inner = spacedLetters(inner)
	}
	p.citationRuns = true
	attributes := []string{"data-citation-run"}
	if trim != "" {
		attributes = append(attributes, trim)
	}
	if hidden {
		attributes = append(attributes, `tabindex="-1"`, `aria-hidden="true"`)
	}
	attributes = append(attributes, p.citationIdentities(head)...)
	attributes = append(attributes, citationHref(entry))
	if named := label.attributes(); named != "" {
		attributes = append(attributes, named)
	}
	attributes = append(attributes, p.citationPlace(link, head))
	return "<a " + strings.Join(attributes, " ") + ">" + inner + "</a>"
}

// withCitationRunCSS adds the CSS of the kinds of run a page has; every other page keeps its
// stylesheet.
func (p *Paper) withCitationRunCSS(page string) string {
	css := ""
	if p.citationRuns {
		css = citationRunCSS
	}
	if p.referenceRuns {
		css += referenceRunCSS
	}
	if p.webRuns {
		css += webRunCSS
	}
	if p.dropCaps {
		css += dropCapCSS
	}
	if p.trimmedLinks {
		css += linkSpaceCSS
	}
	if css == "" {
		return page
	}
	return strings.Replace(page, "</style>", css+"</style>", 1)
}

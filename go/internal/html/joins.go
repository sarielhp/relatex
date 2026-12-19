package html

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// openingMarks are the characters after which TeX never breaks a line when a formula follows
// ("($x$)", "“$x$”").
const openingMarks = "([{“‘`«¿¡"

// joinCSS: a formula is an atomic box to the browser, which may break a line on either side of it
// (a U+2060 word joiner does not stop that); TeX breaks there only at a space. The formula and the
// punctuation stuck to it sit in one span that never wraps. The span is no text of the page and holds
// no text of its own, so extraction, copy and paste and speech read the same words in the same order.
const joinCSS = "[data-join] { white-space: nowrap; }\n"

// reflowCSS applies only under the narrow-viewport media query (WCAG 1.4.10 Reflow: the page must not
// scroll sideways at 320 CSS px): there a formula and its punctuation may wrap, long words, URLs and code
// break anywhere, an inline formula or SVG wider than the column scrolls inside its own box, and a TeX
// rule never pushes the page wider than its column. At desktop widths none of it applies, so the
// browser checks (run at 1200 px) see the page TeX's layout set.
const reflowCSS = `[data-join] { white-space: normal; } ` +
	`p, li, dd, blockquote, figcaption, .theorem, .proof, .framed, a, code, pre.code { overflow-wrap: anywhere; } ` +
	`[data-kind="rule"] { max-width: 100% !important; margin-left: 0 !important; margin-right: 0 !important; } ` +
	// Only the outer box should scroll. Making the MathML a scroller too puts
	// even a single letter in the tab order when its ink exceeds the line box.
	`a[data-kind="math"], span[data-kind="math"] { display: inline-block; max-width: 100%; overflow-x: auto; vertical-align: middle; } ` +
	`.table-scroll [data-kind="math"], .display_math [data-kind="math"], [aria-hidden="true"] [data-kind="math"] { max-width: none; overflow: visible; } ` +
	`svg { max-width: 100%; height: auto; } pre.code { overflow-x: auto; max-width: 100%; }`

// joinSafe reports whether a text span carries only fields safe to cut at a space (type, text, style, color, lang).
func joinSafe(span *paperdoc.Span) bool {
	if span == nil || span.Type != "text" {
		return false
	}
	switch {
	case span.Node != nil, span.LinkLabel != nil, span.LinkTarget != nil, span.Label != nil,
		span.Target != nil, span.Callsite != nil, span.ID != nil, span.Grid != nil,
		span.Name != nil, span.Image != nil, span.Asset != nil, span.WidthSP != nil,
		span.HeightSP != nil, span.DepthSP != nil, span.MarginLeftSP != nil, span.MarginRightSP != nil,
		span.SourceLine != nil, span.Placement != nil, span.Source != nil, span.SourceFile != nil,
		span.Alt != nil, span.AltProvenance != nil, span.LongDescription != nil, span.DescriptionDetails != nil,
		span.Decorative != nil, span.GlyphName != nil, span.Decoration != nil, span.Script != nil,
		span.LineBreak, span.Citation != nil, span.CitationLink != nil, span.BibliographyEntry != nil,
		span.ExternalLink != nil, len(span.Extra) != 0:
		return false
	}
	return true
}

// joinedText is the text of a span a formula's punctuation may be cut from, else "" and false.
func joinedText(content []*paperdoc.Span, index int, kept func(*paperdoc.Span) bool) (string, bool) {
	if index < 0 || index >= len(content) {
		return "", false
	}
	span := content[index]
	if !joinSafe(span) || (kept != nil && kept(span)) || span.Text == nil {
		return "", false
	}
	return *span.Text, *span.Text != ""
}

func isMath(content []*paperdoc.Span, index int) bool {
	return index >= 0 && index < len(content) && content[index] != nil && content[index].Type == "math"
}

// startsJoined: the text at index starts right after a formula with no space ("$S$. However").
func startsJoined(content []*paperdoc.Span, index int, kept func(*paperdoc.Span) bool) bool {
	text, ok := joinedText(content, index, kept)
	if !ok || !isMath(content, index-1) {
		return false
	}
	first, _ := utf8.DecodeRuneInString(text)
	return !unicode.IsSpace(first)
}

// endsJoined: the text at index ends with an opening mark right before a formula ("($S$").
func endsJoined(content []*paperdoc.Span, index int, kept func(*paperdoc.Span) bool) bool {
	text, ok := joinedText(content, index, kept)
	if !ok || !isMath(content, index+1) {
		return false
	}
	last, _ := utf8.DecodeLastRuneInString(text)
	return strings.ContainsRune(openingMarks, last)
}

// joinRun is how the loop over a paragraph's spans keeps each formula with its punctuation: the
// nowrap span is open between the first piece that belongs to it and the last.
type joinRun struct {
	open bool
	// boundary, when > 0, is a tag boundary index (such as the end of a run-in heading span)
	// across which a data-join wrapper must not open or stay open.
	boundary int
	// kept reports a span that something finds by its identity (an external link, an index
	// entry); a cut copy would lose it, so such a span stays whole. nil keeps none.
	kept func(*paperdoc.Span) bool
}

func (r *joinRun) crosses(index int) bool {
	return r.boundary > 0 && index == r.boundary
}

// text renders the text span at index: whole when nothing joins to it, else cut at the space after
// its leading punctuation and at the space before its trailing opening mark, with the wrapper
// opened or closed around the pieces that belong to a formula. render draws one piece; every piece after
// the first of a span is a continuation (data-join-cont), part of the same styled run for the checks.
func (r *joinRun) text(content []*paperdoc.Span, index int, render func(piece string, cont bool) string) (string, bool) {
	after := startsJoined(content, index, r.kept) && !r.crosses(index)
	before := endsJoined(content, index, r.kept) && !r.crosses(index+1)
	if !after && !before {
		return "", false
	}
	text, _ := joinedText(content, index, r.kept)
	cutAfter, cutBefore := 0, len(text)
	if after {
		cutAfter = strings.IndexFunc(text, unicode.IsSpace)
		if cutAfter < 0 {
			cutAfter = len(text)
		}
	}
	if before {
		cutBefore = strings.LastIndexFunc(text, unicode.IsSpace) + 1
	}
	var out strings.Builder
	if cutBefore < cutAfter { // one unbroken word that both follows a formula and precedes one
		return render(text, false), true
	}
	pieces := 0
	draw := func(piece string) string {
		pieces++
		return render(piece, pieces > 1)
	}
	if after {
		out.WriteString(draw(text[:cutAfter]))
		if r.open {
			out.WriteString("</span>")
			r.open = false
		}
	}
	if cutAfter < cutBefore {
		out.WriteString(draw(text[cutAfter:cutBefore]))
	}
	if before {
		out.WriteString("<span data-join>" + draw(text[cutBefore:]))
		r.open = true
	}
	return out.String(), true
}

// formula opens the wrapper before a formula whose next text joins to it, and closes it after the
// formula when an opening mark opened it and nothing joins after.
func (r *joinRun) formula(content []*paperdoc.Span, index int, html string) string {
	next := startsJoined(content, index+1, r.kept) && !r.crosses(index+1)
	if !r.open && next {
		r.open = true
		return "<span data-join>" + html
	}
	if r.open && !next {
		r.open = false
		return html + "</span>"
	}
	return html
}

// identityKept: the span is one an external link, an index link or an index anchor finds by its
// identity.
func (p *Paper) identityKept(span *paperdoc.Span) bool {
	if len(p.spanExternalLinks(span)) > 0 {
		return true
	}
	return len(p.index().links[span]) > 0 || len(p.index().anchors[span]) > 0
}

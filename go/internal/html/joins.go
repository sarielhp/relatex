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

// breakMarks are the characters after which TeX may end a line though no space follows ("non-$k$").
const breakMarks = "-‐–—/"

// closingMarks are the marks that end a display's formula. An equation number opens with none of them.
const closingMarks = ",.;:!?)]}”’»"

// endsLineAt is whether TeX may end a line at the space: not at a tie nor at a thin space ("$5$\,s$^{-1}$").
func endsLineAt(char rune) bool {
	return unicode.IsSpace(char) && char != '\u00a0' && char != '\u2009' && char != '\u202f'
}

// joinCSS: a formula is an atomic box to the browser, which may break a line on either side of it
// (a U+2060 word joiner does not stop that); TeX breaks there only at a space. The formula and the
// punctuation stuck to it sit in one span that never wraps. The span is no text of the page and holds
// no text of its own, so extraction, copy and paste and speech read the same words in the same order.
//
// A web address that is longer than its line or its cell is broken anywhere, as TeX breaks it: a browser breaks it only after a slash or a
// hyphen (papers6/1140, papers6/1387).
const joinCSS = "[data-join] { white-space: nowrap; }\na[data-external-link] { overflow-wrap: break-word; }\n"

// reflowCSS applies only under the narrow-viewport media query (WCAG 1.4.10 Reflow: the page must not
// scroll sideways at 320 CSS px): there a formula and its punctuation may wrap, long words, URLs and code
// break anywhere, an inline formula or SVG wider than the column scrolls inside its own box, and a TeX
// rule never pushes the page wider than its column. At desktop widths none of it applies, so the
// browser checks (run at 1200 px) see the page TeX's layout set.
const reflowCSS = `[data-join] { white-space: normal; } span[data-join="framed"] { white-space: pre-wrap; } ` +
	`p, li, dd, blockquote, figcaption, .theorem, .proof, .framed, a, code, pre.code { overflow-wrap: anywhere; } ` +
	`[data-kind="rule"] { max-width: 100% !important; margin-left: 0 !important; margin-right: 0 !important; } ` +
	// Only the outer box should scroll. Making the MathML a scroller too puts
	// even a single letter in the tab order when its ink exceeds the line box.
	// Signs reach a little out of that box, and it would scroll up and down for them: they have room that the margin takes back.
	`a[data-kind="math"], span[data-kind="math"] { display: inline-block; max-width: 100%; overflow-x: auto; vertical-align: middle; padding-block: .5rem; margin-block: -.5rem; } ` +
	`.table-scroll [data-kind="math"], .display_math [data-kind="math"], [aria-hidden="true"] [data-kind="math"] { max-width: none; overflow: visible; padding-block: 0; margin-block: 0; } ` +
	// The number of a formula alone in its display stands at the end of the line, not beside the formula.
	`.display_math > [data-kind="math"]:only-child { display: block; } ` +
	`svg { max-width: 100%; height: auto; } pre.code { overflow-x: auto; max-width: 100%; }` + listReflowCSS + farCSS

// joinSafe reports whether a text span carries only fields safe to cut at a space (type, text, style, color, lang, the entry of the references it is in).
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
		span.LineBreak, span.Citation != nil, span.CitationLink != nil,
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

// isIcon: a picture as small as a letter, behind which or before which a browser ends a line and TeX does not (an author's ORCID mark,
// papers/0121).
func isIcon(content []*paperdoc.Span, index int) bool {
	return index >= 0 && index < len(content) && paperdoc.Icon(content[index])
}

// startsJoined: the text at index starts right after a formula with no space ("$S$. However").
func startsJoined(content []*paperdoc.Span, index int, kept func(*paperdoc.Span) bool) bool {
	text, ok := joinedText(content, index, kept)
	if !ok || !isMath(content, index-1) {
		return false
	}
	first, _ := utf8.DecodeRuneInString(text)
	return !endsLineAt(first)
}

// endsJoined: the text at index stands right before a formula or an icon, with no space at which TeX could end the line: "($S$",
// "Varri$^4$". In a display only an opening mark joins, and only to a formula.
func endsJoined(content []*paperdoc.Span, index int, display bool, kept func(*paperdoc.Span) bool) bool {
	text, ok := joinedText(content, index, kept)
	if !ok || !isMath(content, index+1) && (display || !isIcon(content, index+1)) {
		return false
	}
	last, _ := utf8.DecodeLastRuneInString(text)
	if display {
		return strings.ContainsRune(openingMarks, last)
	}
	return !endsLineAt(last) && !strings.ContainsRune(breakMarks, last)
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
	// display is set in a display, where the text after the formula is its number, with a place of its own (html.go's
	// .display_math rules): only punctuation joins to the formula there.
	display bool
	// shown reports a formula that stands on lines of its own among the words of a table's cell; nil knows none.
	shown func(*paperdoc.Span) bool
}

// follows reports whether the text at index belongs to the formula before it.
func (r *joinRun) follows(content []*paperdoc.Span, index int) bool {
	if !startsJoined(content, index, r.kept) || r.crosses(index) {
		return false
	}
	text, _ := joinedText(content, index, r.kept)
	return !r.display || strings.ContainsRune(closingMarks, []rune(text)[0])
}

func (r *joinRun) crosses(index int) bool {
	return r.boundary > 0 && index == r.boundary
}

// text renders the text span at index: whole when nothing joins to it and none of its words has a thin space, else cut at the space after
// its leading punctuation and at the space before its trailing opening mark, with the wrapper
// opened or closed around the pieces that belong to a formula. render draws one piece; every piece after
// the first of a span is a continuation (data-join-cont), part of the same styled run for the checks.
func (r *joinRun) text(content []*paperdoc.Span, index int, render func(piece string, cont bool) string) (string, bool) {
	after := r.follows(content, index)
	// The words before a formula on lines of its own are no part of its line.
	apart := r.display || r.shown != nil && isMath(content, index+1) && r.shown(content[index+1])
	before := endsJoined(content, index, apart, r.kept) && !r.crosses(index+1)
	text, plain := joinedText(content, index, r.kept)
	if !after && !before && (!plain || r.open || !strings.ContainsRune(text, thinSpace)) {
		return "", false
	}
	cutAfter, cutBefore := 0, len(text)
	if after {
		cutAfter = strings.IndexFunc(text, endsLineAt)
		if cutAfter < 0 {
			cutAfter = len(text)
		}
	}
	if before {
		cutBefore = 0
		if space := strings.LastIndexFunc(text, endsLineAt); space >= 0 {
			_, size := utf8.DecodeRuneInString(text[space:])
			cutBefore = space + size
		}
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
		out.WriteString(thinWords(text[cutAfter:cutBefore], draw))
	}
	if before {
		out.WriteString("<span data-join>" + draw(text[cutBefore:]))
		r.open = true
	}
	return out.String(), true
}

// thinSpace is the space of \, in text: a kern, at which TeX ends no line and a browser does (papers4/0999, "3\,049").
const thinSpace = '\u2009'

// thinWords draws a text whose words with a thin space inside stay on one line.
func thinWords(text string, draw func(string) string) string {
	var out strings.Builder
	start := 0
	for start < len(text) {
		thin := strings.IndexRune(text[start:], thinSpace)
		if thin < 0 {
			break
		}
		from, to := start, len(text)
		if space := strings.LastIndexFunc(text[start:start+thin], endsLineAt); space >= 0 {
			_, size := utf8.DecodeRuneInString(text[start+space:])
			from = start + space + size
		}
		if space := strings.IndexFunc(text[start+thin:], endsLineAt); space >= 0 {
			to = start + thin + space
		}
		if start < from {
			out.WriteString(draw(text[start:from]))
		}
		out.WriteString("<span data-join>" + draw(text[from:to]) + "</span>")
		start = to
	}
	if start < len(text) {
		out.WriteString(draw(text[start:]))
	}
	return out.String()
}

// formula opens the wrapper before a formula whose next text or icon joins to it, and closes it after the
// formula when an opening mark opened it and nothing joins after.
func (r *joinRun) formula(content []*paperdoc.Span, index int, html string) string {
	joined := r.wrap(html, r.follows(content, index+1) || r.beforeIcon(content, index))
	if rest, opens := strings.CutPrefix(joined, "<span data-join>"); opens && r.shown != nil && r.shown(content[index]) && numberNext(content, index+1) {
		return "<span data-join data-number-line>" + rest
	}
	return joined
}

// icon closes the wrapper that the word or formula before an icon opened.
func (r *joinRun) icon(content []*paperdoc.Span, index int, html string) string {
	return r.wrap(html, r.open && r.beforeIcon(content, index))
}

func (r *joinRun) beforeIcon(content []*paperdoc.Span, index int) bool {
	return !r.display && isIcon(content, index+1) && !r.crosses(index+1)
}

// wrap is the piece with the wrapper opened before it or closed behind it; next tells that what follows belongs to it.
func (r *joinRun) wrap(html string, next bool) string {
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

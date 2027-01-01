package html

import (
	"strings"

	"github.com/sarielhp/relatex/internal/extlinks"
	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// A link to the web printed in several pieces (the title of a work with a formula in it, an address and the class of the
// paper after it) is one link, as a citation's and a reference's are: its pieces in one content list, and the spaces between
// them, are one <a data-web-run>. Each piece is the span it would be outside a link, with its identity (data-web-piece). As
// links of their own a screen reader announced each piece, with the same address (books/0008).

// webRunCSS is citationRunCSS for a web link's run.
const webRunCSS = "[data-join] > [data-web-run] { white-space: normal; }\na[data-web-run] { overflow-wrap: break-word; }\n" +
	"[data-web-run] [data-kind=\"math\"] { max-width: none; overflow: visible; }\n"

// webPiece is the descriptor of a span that may be part of a run: a text that is all of one link, or a formula.
func (p *Paper) webPiece(span *paperdoc.Span) (map[string]any, bool) {
	if span.ExternalLink == nil || span.LineBreak || span.CitationLink != nil || span.Decorative != nil {
		return nil, false
	}
	if span.Type == "math" && span.Node != nil {
		link := p.externalMathLink(*span.Node)
		return link, link != nil
	}
	links := p.spanExternalLinks(span)
	if span.Type != "text" || len(links) != 1 || extlinks.BlankText(*span.Text) || fetchString(links[0], "text") != *span.Text {
		return nil, false
	}
	return links[0], true
}

// webRunEnd is the end (exclusive) of the run that starts at content[start], start+1 when the span starts none.
func (p *Paper) webRunEnd(content []*paperdoc.Span, start int, boundary joinRun) int {
	end := start + 1
	if content[start].ExternalLink == nil {
		return end
	}
	first, ok := p.webPiece(content[start])
	for next := end; ok && next < len(content) && !boundary.crosses(next); next++ {
		link, piece := p.webPiece(content[next])
		if piece && *content[next].ExternalLink == *content[start].ExternalLink && fetchString(link, "href") == fetchString(first, "href") {
			end = next + 1
		} else if !blankText(content[next]) || content[next].Decoration != nil {
			break
		}
	}
	return end
}

// writeWebRun writes content[start:end] as one link, the nowrap wrapper of a formula staying outside it as in writeCitationRun.
func (p *Paper) writeWebRun(content []*paperdoc.Span, start, end int, joins *joinRun, write func(int) string) string {
	link, _ := p.webPiece(content[start])
	pieces := []string{}
	p.inWebRun = true
	for index := start; index < end; index++ {
		pieces = append(pieces, write(index))
	}
	p.inWebRun = false
	pieces, trim := p.trimRunLink(pieces)
	if trim != "" {
		trim = " " + trim
	}
	p.webRuns = true
	return joins.formula(content, end-1, "<a data-web-run"+trim+" href=\""+htmlkit.Escape(fetchString(link, "href"))+
		"\" rel=\"noopener noreferrer\">"+strings.Join(pieces, "")+"</a>")
}

// webPieceSpan is a piece of a run: its span with the identity of its link. A formula is read by its name, as in a link of its own,
// apart from the words beside it.
func (p *Paper) webPieceSpan(html string, span *paperdoc.Span, link map[string]any) string {
	html = strings.Replace(html, "<span ", "<span data-web-piece=\""+htmlkit.Escape(toS(fetch(link, "id")))+"\" ", 1)
	if span.Type != "math" {
		return html
	}
	tag, formula, _ := strings.Cut(strings.TrimSuffix(html, "</span>"), ">")
	name := p.webFormulaName(span)
	if name == "" {
		name = linkName(formula, fetchString(link, "href"))
	}
	return tag + "><span aria-hidden=\"true\">" + formula + "</span><span data-link-name style=\"" + clippedStyle + "\"> " +
		htmlkit.Escape(name) + " </span></span>"
}

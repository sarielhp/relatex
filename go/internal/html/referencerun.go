package html

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// One \ref printed partly as text and partly as a formula (a tag such as NLS$_a$) is one link:
// its adjacent pieces in one content list are one <a data-reference-run> that holds each piece as
// the span it would be outside a link, with the href, label and name once.

// referenceRunCSS is citationRunCSS for a reference link's run.
const referenceRunCSS = "[data-join] > [data-reference-run] { white-space: normal; }\n" +
	"[data-reference-run] [data-kind=\"math\"] { max-width: none; overflow: visible; }\n"

// referencePiece is the label and target of a span that may be part of a run.
func referencePiece(span *paperdoc.Span) (label, target string, ok bool) {
	if span.LineBreak || span.ExternalLink != nil || span.CitationLink != nil {
		return "", "", false
	}
	switch {
	case span.Type == "reference" && span.Label != nil && span.Target != nil:
		return *span.Label, *span.Target, true
	case span.Type == "math" && span.LinkLabel != nil && span.LinkTarget != nil:
		return *span.LinkLabel, *span.LinkTarget, true
	}
	return "", "", false
}

// sameReference reports whether two spans are pieces of one printed link: the same label and target, marked as one use, or the
// words and the number of two nested uses, \hyperref[x]{Problem~\ref{x}}. Two numbers of a label side by side are two links.
func sameReference(a, b *paperdoc.Span) bool {
	label, target, ok := referencePiece(a)
	nextLabel, nextTarget, next := referencePiece(b)
	return ok && next && label == nextLabel && target == nextTarget &&
		(a.Use != nil && b.Use != nil && *a.Use == *b.Use || kindWord(a) && printedNumber(b) || printedNumber(a) && kindWord(b))
}

var lowerWord = regexp.MustCompile(`\p{Ll}{2}`)

// kindWord is whether a piece of a link is the word before a number, "Problem" or "Appendix"; printedNumber whether it is the
// number itself, "4", "A.2" or "(iv)".
func kindWord(span *paperdoc.Span) bool {
	return span.Type == "reference" && span.Text != nil && lowerWord.MatchString(*span.Text) && !strings.ContainsFunc(*span.Text, unicode.IsDigit)
}

func printedNumber(span *paperdoc.Span) bool {
	return span.Type == "reference" && span.Text != nil && !lowerWord.MatchString(strings.Trim(*span.Text, " ()[]ivxl"))
}

// blankText is a space between two pieces of a link, which belongs to it.
func blankText(span *paperdoc.Span) bool {
	return span.Type == "text" && !span.LineBreak && span.Text != nil && strings.TrimSpace(*span.Text) == ""
}

// referenceRunEnd is the end (exclusive) of the run that starts at content[start], start+1 when
// the span starts none: the pieces of one use and the spaces between them.
func referenceRunEnd(content []*paperdoc.Span, start int, boundary joinRun) int {
	end := start + 1
	for next := end; next < len(content) && !boundary.crosses(next); next++ {
		if sameReference(content[end-1], content[next]) {
			end = next + 1
		} else if !blankText(content[next]) {
			break
		}
	}
	return end
}

// writeReferenceRun writes content[start:end] as one link, the nowrap wrapper of a formula
// staying outside it as in writeCitationRun.
func (p *Paper) writeReferenceRun(content []*paperdoc.Span, start, end int, joins *joinRun, write func(int) string) string {
	pieces := []string{}
	previous := ""
	p.inReferenceRun = true
	for index := start; index < end; index++ {
		pieces = append(pieces, write(index))
		if index == start {
			previous = p.previous // the text before the link, which may say its kind
		}
	}
	p.inReferenceRun = false
	return joins.formula(content, end-1, p.referenceRunLink(content[start:end], pieces, previous))
}

// referenceRunLink wraps the written pieces of a run in their one link.
func (p *Paper) referenceRunLink(spans []*paperdoc.Span, pieces []string, previous string) string {
	label, target, _ := referencePiece(spans[0])
	name := p.referenceRunName(spans, pieces, previous)
	pieces, trim := p.trimRunLink(pieces)
	if trim != "" {
		trim = " " + trim
	}
	p.referenceRuns = true
	return "<a" + trim + " data-reference-run data-label=\"" + htmlkit.Escape(label) + "\" aria-label=\"" +
		htmlkit.Escape(name) + "\" href=\"#" + htmlkit.Escape(target) + "\">" +
		strings.Join(pieces, "") + "</a>"
}

// referenceRunName is the whole tag as one reference's name: the text pieces with each formula in
// the form formulaLinkName gives it ("NLS_a"), after the kind word where referenceName adds one.
func (p *Paper) referenceRunName(spans []*paperdoc.Span, pieces []string, previous string) string {
	var whole strings.Builder
	for index, span := range spans {
		if span.Type == "math" {
			whole.WriteString(p.formulaLinkName(span, pieces[index]))
			continue
		}
		whole.WriteString(mustString(span.Text, "text"))
	}
	text := strings.Join(strings.Fields(whole.String()), " ")
	if slices.ContainsFunc(spans, printsPage) {
		return text
	}
	label, target, _ := referencePiece(spans[0])
	if named := p.referenceName(&paperdoc.Span{Type: "reference", Text: &text, Label: &label, Target: &target}, previous); named != "" {
		return named
	}
	return text
}

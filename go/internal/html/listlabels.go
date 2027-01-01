package html

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

const (
	// The paragraphs of one entry of the references (its text and its address, papers6/0598) follow each other as lines do, as in print;
	// the room is between the entries.
	listCSS = `ul.unordered_list, ol.ordered_list { padding-inline-start: 2.5rem; }
dl.description_list:has([data-list-label], [data-list-label-open]) > .list_item, [role="list"] > [role="listitem"]:has(> p:first-of-type [data-list-label]), [role="list"] > [role="listitem"]:has(> p:first-of-type [data-list-label-open]) { padding-inline-start: 2.5rem; }
[data-list-label] { display: inline-block; min-width: 2rem; text-align: right; margin-inline-start: -2.5rem; margin-inline-end: .5rem; white-space: normal; text-indent: 0; vertical-align: baseline; }
[data-list-label="desc"], [data-list-label="bib"] { text-align: left; }
[data-list-label-open] { margin-inline-start: -2.5rem; }
[data-list-label-end] { margin-inline-end: .5rem; }
[data-list-space] { display: inline-block; width: 0; overflow: hidden; white-space: normal; vertical-align: baseline; }
[role="listitem"] > p:has(~ p) { margin-bottom: 0; }
[role="listitem"] > p ~ p { margin-top: 0; }
` + termCSS + `[data-math-bullet], li > p:first-of-type > [data-kind="math"]:first-child:has(> [aria-hidden="true"]) { vertical-align: middle; line-height: 0; }
`
	listReflowCSS = `ul.unordered_list, ol.ordered_list, dl.description_list:has([data-list-label], [data-list-label-open]) > .list_item, [role="list"] > [role="listitem"]:has(> p:first-of-type [data-list-label]), [role="list"] > [role="listitem"]:has(> p:first-of-type [data-list-label-open]) { padding-inline-start: 1.75rem; } ` +
		`[data-list-label], span[data-kind="math"][data-list-label] { min-width: 1.25rem; margin-inline-start: -1.75rem; max-width: calc(100% + 1.75rem); overflow: visible; vertical-align: baseline; } ` +
		`span[data-kind="math"][data-math-bullet] { vertical-align: middle; line-height: 0; } ` +
		`[data-list-label-open] { margin-inline-start: -1.75rem; } `
)

var (
	itemLabelPrefix  = regexp.MustCompile(`\A\s*(?:[•∙·⋅◦∘○●▶▷►▻▸▹▲△■□▪▫◆◇⋄♦★☆⋆∗*†‡§¶‣⁃✓✗✔✘❖➢➣➤➔➡]|-{1,3}|–|—|\[[^\]\n]{1,24}\]|\([^)\n]{1,20}\)|(?:[0-9]{1,4}(?:\.[0-9]{1,4})*|[ivxlcdmIVXLCDM]{1,8}|[a-zA-Z])[.)]|[A-Za-z]{1,12}\s+(?:[0-9]{1,4}|[ivxlcdmIVXLCDM]{1,8}|[A-Za-z])[.:)])(?:\s+|\z)`)
	bibNumPrefix     = regexp.MustCompile(`\A\s*[0-9]{1,4}\.(?:\s+|\z)`)
	mathLabelPattern = regexp.MustCompile(`^(?:\(?([0-9]{1,3}|[ivxlcdmIVXLCDM]{1,6})[.)°]?\)?|\[[^\]\s]{1,12}\]|\([^)\s]{1,12}\))$`)
)

type listSpanMark struct {
	attr string
	cont bool
}

// childListKind is the kind of list whose label opens the child, and the label where the document names it.
func (p *Paper) childListKind(parent *paperdoc.Node, index int, before string) (string, *paperdoc.ItemLabel) {
	if parent != nil && parent.Type == "list_item" && parent.Marker == nil && index == 0 {
		if p.inDescriptionItem {
			return "desc", parent.ItemLabel
		}
		return "list", parent.ItemLabel
	}
	if strings.HasSuffix(before, `<div role="listitem">`) {
		return "bib", nil
	}
	return "", nil
}

func (p *Paper) prepareListSpans(spans []*paperdoc.Span, kind string) ([]*paperdoc.Span, map[int]listSpanMark) {
	if kind == "" || len(spans) == 0 {
		return spans, nil
	}
	split := spans
	if kind == "bib" {
		split = p.endLabelSpan(spans)
	}
	labelEnd, splitAt, ok := p.findListLabel(split, kind)
	if !ok {
		return spans, nil
	}
	if len(split) > len(spans) {
		marked, marks := p.markExistingLabelSpans(split, kind, labelEnd)
		mark := marks[labelEnd]
		mark.cont = true // the same piece of text as the end of the label
		marks[labelEnd] = mark
		return marked, marks
	}
	if labelEnd == 1 && splitAt > 0 && splitAt < len(*spans[0].Text) {
		return p.splitSingleLabelSpan(spans, kind, splitAt)
	}
	return p.markExistingLabelSpans(spans, kind, labelEnd)
}

func (p *Paper) findListLabel(spans []*paperdoc.Span, kind string) (labelEnd, splitAt int, ok bool) {
	first := spans[0]
	if first == nil {
		return 0, 0, false
	}
	if kind == "bib" {
		if first.Type == "text" && first.Text != nil {
			if cut, matched := matchBibPrefix(*first.Text, first.BibliographyEntry); matched {
				return 1, cut, true
			}
			return findDelimitedMultiSpan(spans, "[", "]")
		}
		return 0, 0, false
	}
	if kind == "desc" {
		if term, rest := splitLeadingBoldTerm(spans); len(term) > 0 && len(rest) > 0 {
			return len(term), boldSplitAt(term), true
		}
	}
	if first.Type == "math" {
		return 1, -1, p.isMathLabel(first) && (len(spans) == 1 || startsWithSpace(spans[1]))
	}
	if first.Type != "text" || first.Text == nil {
		return 0, 0, false
	}
	if match := itemLabelPrefix.FindString(*first.Text); match != "" {
		return 1, len(strings.TrimRightFunc(match, unicode.IsSpace)), true
	}
	if term, rest := splitLeadingBoldTerm(spans); len(term) > 0 && len(rest) > 0 && spanRuneCount(term) <= 32 {
		return len(term), boldSplitAt(term), true
	}
	if isStandaloneLabelSpan(spans) {
		return 1, -1, true
	}
	if end, _, found := findDelimitedMultiSpan(spans, "(", ")"); found {
		return end, -1, true
	}
	return findDelimitedMultiSpan(spans, "[", "]")
}

// endLabelSpan ends the piece of text with the closing bracket of an entry's label there, where the entry goes on in the same piece:
// "[Author ", "et al.", ", 2018] First Author". A label of alpha.bst has a formula in it: "[ABB", "+", "05] First Author" (papers3/0853).
func (p *Paper) endLabelSpan(spans []*paperdoc.Span) []*paperdoc.Span {
	first := spans[0]
	if first == nil || first.Type != "text" || first.Text == nil || first.BibliographyEntry == nil || !namesOpen.MatchString(*first.Text) {
		return spans
	}
	for i := 1; i < min(len(spans), 5); i++ {
		span := spans[i]
		if span != nil && span.Type == "math" {
			continue
		}
		if span == nil || span.Type != "text" || span.Text == nil || strings.Contains(*span.Text, "[") {
			return spans
		}
		at := strings.Index(*span.Text, "]") + 1
		if at == 0 {
			continue
		}
		if at == len(*span.Text) || leadingSpaceBytes((*span.Text)[at:]) == 0 || !p.listSplitSafe(span) {
			return spans
		}
		return slices.Concat(spans[:i], []*paperdoc.Span{listSpanWithText(span, (*span.Text)[:at]), listSpanWithText(span, (*span.Text)[at:])}, spans[i+1:])
	}
	return spans
}

func matchBibPrefix(text string, entry *int64) (int, bool) {
	if match := referenceLabel.FindString(text); match != "" {
		return len(strings.TrimRightFunc(match, unicode.IsSpace)), true
	}
	if entry != nil && *entry > 0 {
		if match := namesLabel.FindString(text); match != "" { // [Azize and Basu, 2022] (papers6/1315)
			return len(strings.TrimRightFunc(match, unicode.IsSpace)), true
		}
		if match := bibNumPrefix.FindString(text); match != "" {
			return len(strings.TrimRightFunc(match, unicode.IsSpace)), true
		}
	}
	return 0, false
}

func boldSplitAt(term []*paperdoc.Span) int {
	if len(term) != 1 || term[0] == nil || term[0].Text == nil {
		return -1
	}
	trimmed := len(strings.TrimRightFunc(*term[0].Text, unicode.IsSpace))
	if trimmed > 0 && trimmed < len(*term[0].Text) {
		return trimmed
	}
	return -1
}

func (p *Paper) isMathBulletSign(span *paperdoc.Span) bool {
	if span.Node == nil || p.doc == nil {
		return false
	}
	if p.bullets[*span.Node] {
		return true
	}
	node := p.doc.Nodes[*span.Node]
	if node == nil || node.MathML == nil {
		return false
	}
	sign := strings.TrimSpace(markupTag.ReplaceAllString(*node.MathML, ""))
	runes := []rune(sign)
	return len(runes) == 1 && strings.ContainsRune(bulletSigns+"†‡§¶◊♠♣♥♦✓✗→⇒‣⁃–—", runes[0])
}

func (p *Paper) isMathLabel(span *paperdoc.Span) bool {
	if p.isMathBulletSign(span) {
		return true
	}
	if span.Node == nil || p.doc == nil {
		return false
	}
	node := p.doc.Nodes[*span.Node]
	if node == nil || node.MathML == nil {
		return false
	}
	return mathLabelPattern.MatchString(strings.TrimSpace(markupTag.ReplaceAllString(*node.MathML, "")))
}

func isStandaloneLabelSpan(spans []*paperdoc.Span) bool {
	if len(spans) < 2 || !startsWithSpace(spans[1]) || spans[0].Text == nil {
		return false
	}
	trimmed := strings.TrimSpace(*spans[0].Text)
	if trimmed == "" || strings.ContainsFunc(trimmed, unicode.IsSpace) || utf8.RuneCountInString(trimmed) > 16 {
		return false
	}
	runes := []rune(trimmed)
	if len(runes) == 1 && !unicode.IsLetter(runes[0]) && !unicode.IsDigit(runes[0]) {
		return true
	}
	a, b := spans[0].Style, spans[1].Style
	return a != nil && b != nil && (ptrVal(a.Family) != ptrVal(b.Family) || ptrVal(a.Series) != ptrVal(b.Series) || ptrVal(a.Shape) != ptrVal(b.Shape))
}

func ptrVal(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func findDelimitedMultiSpan(spans []*paperdoc.Span, openMark, closeMark string) (int, int, bool) {
	if len(spans) < 2 || spans[0] == nil || spans[0].Type != "text" || spans[0].Text == nil {
		return 0, 0, false
	}
	if !strings.HasPrefix(strings.TrimLeftFunc(*spans[0].Text, unicode.IsSpace), openMark) {
		return 0, 0, false
	}
	for i := 1; i < min(len(spans), 5); i++ {
		if sp := spans[i]; sp != nil && sp.Type == "text" && sp.Text != nil && strings.HasSuffix(strings.TrimSpace(*sp.Text), closeMark) &&
			(i+1 == len(spans) || startsWithSpace(spans[i+1])) {
			return i + 1, -1, true
		}
	}
	return 0, 0, false
}

func spanRuneCount(spans []*paperdoc.Span) int {
	total := 0
	for _, s := range spans {
		if s != nil && s.Type == "text" && s.Text != nil {
			total += utf8.RuneCountInString(*s.Text)
		}
	}
	return total
}

func startsWithSpace(span *paperdoc.Span) bool {
	if span == nil || span.Type != "text" || span.Text == nil || *span.Text == "" {
		return false
	}
	r, _ := utf8.DecodeRuneInString(*span.Text)
	return unicode.IsSpace(r)
}

func (p *Paper) splitSingleLabelSpan(spans []*paperdoc.Span, kind string, splitAt int) ([]*paperdoc.Span, map[int]listSpanMark) {
	first := spans[0]
	tail := (*first.Text)[splitAt:]
	spaceLen := leadingSpaceBytes(tail)
	if spaceLen == 0 || !p.listSplitSafe(first) {
		return spans, nil
	}
	out := make([]*paperdoc.Span, 0, len(spans)+2)
	marks := map[int]listSpanMark{0: {attr: `data-list-label="` + kind + `"`}, 1: {attr: "data-list-space", cont: true}}
	out = append(out, listSpanWithText(first, (*first.Text)[:splitAt]), listSpanWithText(first, tail[:spaceLen]))
	if rest := tail[spaceLen:]; rest != "" {
		marks[2] = listSpanMark{cont: true}
		out = append(out, listSpanWithText(first, rest))
	}
	return append(out, spans[1:]...), marks
}

func (p *Paper) markExistingLabelSpans(spans []*paperdoc.Span, kind string, labelEnd int) ([]*paperdoc.Span, map[int]listSpanMark) {
	marks := map[int]listSpanMark{}
	if labelEnd == 1 {
		attr := `data-list-label="` + kind + `"`
		if spans[0].Type == "math" && p.isMathBulletSign(spans[0]) {
			attr += " data-math-bullet"
		}
		marks[0] = listSpanMark{attr: attr}
	} else {
		marks[0] = listSpanMark{attr: `data-list-label-open="` + kind + `"`}
		marks[labelEnd-1] = listSpanMark{attr: "data-list-label-end"}
	}
	if labelEnd >= len(spans) || spans[labelEnd] == nil || spans[labelEnd].Type != "text" || spans[labelEnd].Text == nil {
		return spans, marks
	}
	next := spans[labelEnd]
	spaceLen := leadingSpaceBytes(*next.Text)
	if spaceLen == 0 {
		return spans, marks
	}
	if spaceLen == len(*next.Text) {
		marks[labelEnd] = listSpanMark{attr: "data-list-space"}
		return spans, marks
	}
	if !p.listSplitSafe(next) {
		return spans, marks
	}
	out := make([]*paperdoc.Span, 0, len(spans)+1)
	out = append(out, spans[:labelEnd]...)
	out = append(out, listSpanWithText(next, (*next.Text)[:spaceLen]), listSpanWithText(next, (*next.Text)[spaceLen:]))
	marks[labelEnd], marks[labelEnd+1] = listSpanMark{attr: "data-list-space"}, listSpanMark{cont: true}
	return append(out, spans[labelEnd+1:]...), marks
}

func leadingSpaceBytes(text string) int {
	pos := 0
	for pos < len(text) {
		r, size := utf8.DecodeRuneInString(text[pos:])
		if !unicode.IsSpace(r) {
			break
		}
		pos += size
	}
	return pos
}

func (p *Paper) listSplitSafe(span *paperdoc.Span) bool {
	if span == nil {
		return false
	}
	copied := *span
	copied.BibliographyEntry = nil
	return joinSafe(&copied) && !p.identityKept(span) && len(p.citedTexts[span]) == 0
}

func listSpanWithText(span *paperdoc.Span, text string) *paperdoc.Span {
	return &paperdoc.Span{Type: span.Type, Text: &text, Style: span.Style, Color: span.Color, Lang: span.Lang, BibliographyEntry: span.BibliographyEntry}
}

func applyListSpanMark(html string, mark listSpanMark) string {
	attrs := ""
	if mark.attr != "" {
		attrs += mark.attr + " "
	}
	if mark.cont {
		attrs += "data-join-cont "
	}
	if attrs == "" {
		return html
	}
	return strings.Replace(html, "data-kind=", attrs+"data-kind=", 1)
}

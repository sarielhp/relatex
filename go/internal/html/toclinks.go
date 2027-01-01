package html

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// pageNumber is a page number and nothing else.
var pageNumber = regexp.MustCompile(`^(?:\d{1,4}|[ivxlcdm]{1,7})$`)

// The entries of a printed contents list lead to their headings. The document has no link for them: \tableofcontents reads its
// lines from a file, with the anchors of hyperref and not the labels of the text. An entry copies the words of its heading, and
// leads to it when no other heading has the same words, or the list names each of them.

// contentsTargets are the headings and numbered run-in titles by their words without spaces, in the order of the paper. A chapter is also there
// without the word before its number, which the contents leave out: "Chapter 1 Real Numbers" is "1 Real Numbers 23".
func (p *Paper) contentsTargets() map[string][]string {
	if p.tocTargets != nil {
		return p.tocTargets
	}
	p.tocTargets = map[string][]string{}
	_, _, ids, texts := p.headingEntries()
	units := map[string][]string{}
	letter := 'A'
	for index, text := range texts {
		words := entryWords(text)
		p.tocTargets[words] = append(p.tocTargets[words], ids[index])
		if match := unitTitle.FindStringSubmatch(text); match != nil {
			words = entryWords(match[1])
			units[words] = append(units[words], ids[index])
		} else if match := bareAppendix.FindStringSubmatch(text); match != nil && letter <= 'Z' {
			words = entryWords(string(letter) + " " + match[1])
			units[words] = append(units[words], ids[index])
			letter++
		}
	}
	for words, named := range units {
		if p.tocTargets[words] == nil {
			p.tocTargets[words] = named
		}
	}
	return p.tocTargets
}

// unitTitle is the title of a chapter, a part or an appendix behind the word before its number.
var unitTitle = regexp.MustCompile(`(?s)^\s*\p{L}+\s+((?:\d+|[A-Z]|[IVXLCDM]+)[.:]?\s+\S.*)$`)

// bareAppendix is the title of an appendix whose opening prints no letter, as the contents do: "Appendix Formal type theory" is "A Formal type
// theory" (books/0007). The letters are counted.
var bareAppendix = regexp.MustCompile(`(?s)^\s*(?i:appendix)\s+(\S.*)$`)

// closingPeriod is a period or leader at the end of a number or of a title, "1.1. Sheaves.".
var closingPeriod = regexp.MustCompile(`[.·…]+(?:\s|$)`)

// entryWords are the words of a heading or of the entry that copies it. The classes set the two with other spaces, periods and
// capitals: "I. INTRODUCTION" over the section and "I. Introduction" in the contents (REVTeX).
func entryWords(text string) string {
	return strings.ToLower(strings.Join(strings.Fields(closingPeriod.ReplaceAllString(text, " ")), ""))
}

// contentsTarget is the heading an entry of a printed contents list leads to; "" for any other paragraph, for one with the words of several
// headings where the list does not name each of them ("References" of every chapter: the first leads to the first, and so on), and for one
// that names a heading out of the order of the list: it is the short title of another heading, \section[Results]{Preliminary results}.
func (p *Paper) contentsTarget(identifier string) string {
	if p.tocLinks == nil {
		p.tocLinks = p.contentsLinks()
	}
	return p.tocLinks[identifier]
}

// contentsLinks are the entries of the printed contents lists with the headings they lead to.
func (p *Paper) contentsLinks() map[string]string {
	links := map[string]string{}
	var entries, words []string // of the list, one after another
	copies := p.tocCopyNodes()
	for _, id := range p.doc.MainBlockOrder {
		node := p.node(id)
		if node.Type != "paragraph" || !copies[id] {
			p.linkList(links, entries, words)
			entries, words = nil, nil
			continue
		}
		if title, ok := tocEntryTitle(p.headingText(node)); ok {
			entries, words = append(entries, id), append(words, entryWords(title))
		}
	}
	p.linkList(links, entries, words)
	return links
}

// linkList adds the links of one list: the entries with the words of n headings, n of them, lead to these in order.
func (p *Paper) linkList(links map[string]string, entries, words []string) {
	if len(entries) == 0 {
		return
	}
	count, seen := map[string]int{}, map[string]int{}
	for _, own := range words {
		count[own]++
	}
	_, _, ids, _ := p.headingEntries()
	var named, targets []string
	var places []int
	for index, own := range words {
		headings := p.contentsTargets()[own]
		if len(headings) != count[own] {
			continue
		}
		target := headings[seen[own]]
		seen[own]++
		named, targets, places = append(named, entries[index]), append(targets, target), append(places, slices.Index(ids, target))
	}
	for index, out := range paperdoc.OutOfOrder(places) {
		if !out {
			links[named[index]] = targets[index]
		}
	}
}

// contentsEntry is the content of such an entry: a link around its title, and then its page number where that is a piece of its own.
func (p *Paper) contentsEntry(target string, spans []*paperdoc.Span) string {
	title := len(spans)
	if gap := lineFillGap(spans, 0, len(spans)); gap > 0 {
		return p.contentsEntry(target, spans[:gap]) + p.flushRightTail(spans[gap:])
	}
	for title > 1 && !spans[title-1].LineBreak && pageNumberOnly(spans[title-1]) {
		title--
	}
	entry, number := p.spans(spans[:title]), ""
	if title < len(spans) {
		number = p.spans(spans[title:])
	}
	if strings.Contains(entry, "<a ") {
		return entry + number
	}
	return `<a data-contents-link href="#` + htmlkit.Escape(target) + `">` + p.formulasInWords(entry, spans[:title]) + "</a>" + number
}

// pageNumberOnly is whether a piece of an entry holds nothing but its page number and the leaders before it.
func pageNumberOnly(span *paperdoc.Span) bool {
	if span.Type != "text" || span.Text == nil {
		return false
	}
	text := strings.TrimLeftFunc(*span.Text, func(r rune) bool { return r == '.' || r == '·' || r == '…' || unicode.IsSpace(r) })
	return text == "" || pageNumber.MatchString(strings.TrimSpace(text))
}

// flushRightTail is the gap before a page number and the number at the right edge.
func (p *Paper) flushRightTail(spans []*paperdoc.Span) string {
	return markFillGapHTML(p.spans(spans[:1])) + `<span data-join="flush-right">` + p.spans(spans[1:]) + "</span>"
}

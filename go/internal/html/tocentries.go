package html

import (
	"math"
	"regexp"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// contentsTitles are the titles of a printed contents page, as text.
var contentsTitles = map[string]bool{"contents": true, "table of contents": true}

// printedPage is the page number a contents entry ends with: digits or a roman numeral after a space.
var printedPage = regexp.MustCompile(`\S\s+(\d{1,4}|[ivxlcdm]{1,7})$`)

// tocEntryLine splits a printed contents entry into the heading text it copies and its page number.
var tocEntryLine = regexp.MustCompile(`^(.*\S)\s+(?:\d{1,4}|[ivxlcdm]{1,7})$`)

// contentsEntries are the ids of the paragraphs that make a printed contents list: the run of
// short paragraphs, each ending in a page number, right after a paragraph titled "Contents". The
// PDF sets them on consecutive lines, so they read as one tight list, not as separate paragraphs
// with the page's paragraph spacing. Found once.
func (p *Paper) contentsEntries() map[string]bool {
	if p.tocEntries != nil {
		return p.tocEntries
	}
	p.tocEntries = map[string]bool{}
	var run []string
	titled := false
	flush := func() {
		if len(run) >= 2 {
			for _, id := range run {
				p.tocEntries[id] = true
			}
		}
		run, titled = nil, false
	}
	for _, id := range p.doc.MainBlockOrder {
		node := p.node(id)
		if node.Type != "paragraph" {
			flush()
			continue
		}
		text := strings.TrimSpace(paragraphText(node))
		switch {
		case contentsTitles[strings.ToLower(strings.TrimRightFunc(text, unicode.IsPunct))]:
			flush()
			titled = true
		case titled && len(text) < 200 && printedPage.MatchString(text):
			run = append(run, id)
		default:
			flush()
		}
	}
	flush()
	return p.tocEntries
}

// tocCopyNodes are the paragraphs of a printed contents list: copies of heading content, not
// citing places. The list follows a "Contents" title (a paragraph or a heading) and holds
// page-numbered entry lines whose heading text matches a heading, or a run of two or more lines.
func (p *Paper) tocCopyNodes() map[string]bool {
	if p.tocCopies != nil {
		return p.tocCopies
	}
	copies := map[string]bool{}
	headings := p.headingTexts()
	entries := p.contentsEntries()
	var run []string
	flush := func() {
		if len(run) >= 2 {
			for _, id := range run {
				copies[id] = true
			}
		}
		run = nil
	}
	titled := false
	for _, id := range p.doc.MainBlockOrder {
		node := p.node(id)
		if titled && node.Type == "paragraph" {
			if title, ok := tocEntryTitle(paragraphText(node)); ok {
				run = append(run, id)
				if headings[title] || entries[id] {
					copies[id] = true
				}
				continue
			}
		}
		flush()
		if entries[id] {
			copies[id] = true
		}
		titled = namedContents(node, p.headingText)
	}
	flush()
	p.tocCopies = copies
	return copies
}

// namedContents is whether a block is the "Contents" title of a printed contents list.
func namedContents(node *paperdoc.Node, headingText func(*paperdoc.Node) string) bool {
	var text string
	switch node.Type {
	case "paragraph":
		text = paragraphText(node)
	case "heading":
		text = headingText(node)
	default:
		return false
	}
	text = strings.ToLower(strings.TrimRightFunc(strings.TrimSpace(text), unicode.IsPunct))
	return contentsTitles[text]
}

// tocEntryTitle is the heading text a printed contents entry copies: its line without dotted
// leaders and the trailing page number.
func tocEntryTitle(text string) (string, bool) {
	text = strings.TrimSpace(text)
	if len(text) >= 200 {
		return "", false
	}
	match := tocEntryLine.FindStringSubmatch(text)
	if match == nil {
		return "", false
	}
	title := strings.TrimRightFunc(match[1], func(r rune) bool { return r == '.' || r == '·' || r == '…' || unicode.IsSpace(r) })
	title = strings.Join(strings.Fields(title), " ")
	return title, title != ""
}

// headingTexts are the normalized texts of the main text's headings.
func (p *Paper) headingTexts() map[string]bool {
	texts := map[string]bool{}
	for _, id := range p.doc.MainBlockOrder {
		node := p.node(id)
		if node.Type != "heading" {
			continue
		}
		if text := strings.Join(strings.Fields(p.headingText(node)), " "); text != "" {
			texts[text] = true
		}
	}
	return texts
}

// repeatedCitationLinks are the citation links a printed contents list copies from headings:
// they have no citing place of their own.
func (p *Paper) repeatedCitationLinks() map[int64]bool {
	if p.repeatedCitations != nil {
		return p.repeatedCitations
	}
	links := map[int64]bool{}
	for id := range p.tocCopyNodes() {
		collectCitationLinks(p.node(id).Content, links)
	}
	p.repeatedCitations = links
	return links
}

// collectCitationLinks records the citation links of inline content, nested table cells too.
func collectCitationLinks(content []*paperdoc.Span, links map[int64]bool) {
	walkCitationPieces(content, func(span *paperdoc.Span) { links[*span.CitationLink] = true })
}

// walkCitationPieces visits the spans of inline content that carry a citation link, in reading
// order, nested table cells too.
func walkCitationPieces(content []*paperdoc.Span, visit func(*paperdoc.Span)) {
	walkSpans(content, func(span *paperdoc.Span) {
		if span.CitationLink != nil {
			visit(span)
		}
	})
}

// walkSpans visits the spans of a content list in reading order, a table's before those of its cells.
func walkSpans(content []*paperdoc.Span, visit func(*paperdoc.Span)) {
	for _, span := range content {
		if span == nil {
			continue
		}
		visit(span)
		if span.Type == "table_grid" && span.Grid != nil {
			for _, cell := range span.Grid.Cells {
				if cell != nil {
					walkSpans(cell.Content, visit)
				}
			}
		}
	}
}

// contentsLevels are how deep the entries of a printed contents list are set in: as the headings they copy, the highest at the edge. An
// entry without such a heading stands under the one before it.
func (p *Paper) contentsLevels() map[string]int {
	if p.tocLevels != nil {
		return p.tocLevels
	}
	p.tocLevels = map[string]int{}
	levels, _, _, texts := p.headingEntries()
	ranks := map[string]int{}
	for index, text := range texts {
		ranks[entryWords(text)] = levels[index]
	}
	copies := p.tocCopyNodes()
	top, last := math.MaxInt, 0
	for _, id := range p.doc.MainBlockOrder {
		if !copies[id] {
			continue
		}
		if title, ok := tocEntryTitle(p.headingText(p.node(id))); ok && ranks[entryWords(title)] > 0 {
			last = ranks[entryWords(title)]
			top = min(top, last)
		}
		p.tocLevels[id] = last
	}
	for id, level := range p.tocLevels {
		p.tocLevels[id] = max(level-top, 0)
	}
	return p.tocLevels
}

// contentsMark is the attribute of an entry of a printed contents list, with its depth.
func (p *Paper) contentsMark(identifier string) string {
	depth, entry := p.contentsLevels()[identifier]
	if !entry {
		return ""
	}
	return ` data-toc-entry="` + itoa(depth) + `"`
}

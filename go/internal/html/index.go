package html

import (
	"sort"
	"strings"

	"github.com/sarielhp/relatex/internal/bookindex"
	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/mathexport"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// The linked index (decision 084): an index anchor is an empty span at the start of the first
// text span of the block that issued its entry (the block's children stay its spans); a placed
// page number of the typeset index is a link to its term's first anchor on that page, its printed
// text unchanged.

// indexPlan is the document's index anchors and page-number links by span.
type indexPlan struct {
	anchors map[*paperdoc.Span][]map[string]any
	links   map[*paperdoc.Span][]map[string]any
}

func newIndexPlan(doc *paperdoc.Document, raw map[string]any) *indexPlan {
	plan := &indexPlan{anchors: map[*paperdoc.Span][]map[string]any{}, links: map[*paperdoc.Span][]map[string]any{}}
	if doc == nil || doc.Index == nil {
		return plan
	}
	bySpan := func(target map[*paperdoc.Span][]map[string]any, rows map[string][]map[string]any) {
		for block, items := range rows {
			node := doc.Nodes[block]
			if node == nil {
				failLookup(rubyInspect(block))
			}
			for _, item := range items {
				pos := int(fetchInt(item, "span"))
				if pos < 0 || pos >= len(node.Content) {
					continue
				}
				span := node.Content[pos]
				if _, ok := item["block"]; !ok {
					item["block"] = block
				}
				target[span] = append(target[span], item)
			}
		}
	}
	bySpan(plan.anchors, bookindex.Anchors(raw))
	bySpan(plan.links, bookindex.Links(raw))
	return plan
}

func (p *Paper) index() *indexPlan {
	if p.indexes == nil {
		p.indexes = newIndexPlan(p.doc, p.rawDoc())
	}
	return p.indexes
}

// withIndexAnchors opens a rendered span with the empty anchors it holds, after its opening tag
// (whose attribute values are escaped, so its first ">" ends it).
func (p *Paper) withIndexAnchors(html string, span *paperdoc.Span) string {
	anchors := p.index().anchors[span]
	if len(anchors) == 0 {
		return html
	}
	var builder strings.Builder
	for _, anchor := range anchors {
		builder.WriteString("<span id=\"" + htmlkit.Escape(fetchString(anchor, "id")) + "\" data-index-anchor=\"" +
			htmlkit.Escape(fetchString(anchor, "page")) + "\"></span>")
	}
	end := strings.IndexByte(html, '>') + 1
	return html[:end] + builder.String() + html[end:]
}

// indexLinkSpan is a text span with its page numbers linked, nil when it has none.
func (p *Paper) indexLinkSpan(span *paperdoc.Span) (string, bool) {
	links := p.index().links[span]
	if len(links) == 0 || span.Type != "text" {
		return "", false
	}
	sorted := append([]map[string]any(nil), links...)
	sort.SliceStable(sorted, func(a, b int) bool { return fetchInt(sorted[a], "start") < fetchInt(sorted[b], "start") })
	text := []rune(mustString(span.Text, "text"))
	cursor := 0
	var builder strings.Builder
	for _, link := range sorted {
		start := int(fetchInt(link, "start"))
		if start < cursor || start > len(text) {
			continue
		}
		printed := fetchString(link, "text")
		end := start + len([]rune(printed))
		if end > len(text) {
			continue
		}
		builder.WriteString(htmlkit.Escape(string(text[cursor:start])))
		label := ""
		if block, ok := link["block"].(string); ok {
			if term := p.indexTerm(block); term != "" {
				if p.english() {
					label = term + ", page " + printed
				} else {
					label = term + ", " + printed
				}
			}
		}
		builder.WriteString("<a data-kind=\"index-page\" href=\"#" + htmlkit.Escape(fetchString(link, "anchor")) + "\"")
		if label != "" {
			builder.WriteString(" aria-label=\"" + htmlkit.Escape(label) + "\"")
		}
		builder.WriteString(">" + htmlkit.Escape(printed) + "</a>")
		cursor = end
	}
	if cursor > len(text) {
		cursor = len(text)
	}
	return "<span data-kind=\"text\">" + builder.String() + htmlkit.Escape(string(text[cursor:])) + "</span>", true
}

func (p *Paper) indexSpanText(current *paperdoc.Span) string {
	switch current.Type {
	case "text":
		if current.Text != nil {
			return *current.Text
		}
	case "math":
		if current.Node != nil {
			mathNode := p.doc.Nodes[*current.Node]
			if mathNode != nil && mathNode.MathML != nil {
				return mathexport.AltText(mathexport.ParsePaper(*mathNode.MathML))
			}
		}
	}
	return ""
}

func linkedPrefix(current *paperdoc.Span, entryLinks []map[string]any) string {
	if current.Type != "text" || current.Text == nil {
		return ""
	}
	text := []rune(*current.Text)
	earliest := len(text)
	for _, link := range entryLinks {
		start := int(fetchInt(link, "start"))
		if start < earliest {
			earliest = start
		}
	}
	if earliest < 0 {
		earliest = 0
	}
	if earliest > len(text) {
		earliest = len(text)
	}
	return string(text[:earliest])
}

// indexTerm returns the entry's term as the block's spans show it.
func (p *Paper) indexTerm(block string) string {
	if p.doc == nil {
		return ""
	}
	node := p.doc.Nodes[block]
	if node == nil {
		return ""
	}
	links := p.index().links
	var builder strings.Builder
	for _, current := range node.Content {
		entryLinks := links[current]
		if len(entryLinks) == 0 {
			builder.WriteString(p.indexSpanText(current))
			continue
		}
		builder.WriteString(linkedPrefix(current, entryLinks))
		break
	}
	term := strings.Join(strings.Fields(builder.String()), " ")
	return strings.TrimRight(term, " ,;:")
}

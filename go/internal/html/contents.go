package html

import (
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/mathexport"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// headings are the main text's headings with their depth and link, the depth that their own levels on the page have (headingTag, runinLevel):
// a chapter stands under its part, and one of the back matter beside it. With them go the numbered run-in titles (a subsection of the AMS
// classes), which alone make no list. The lines of one heading (a chapter's "Chapter 1" above its title) are one entry.
func (p *Paper) headings() (levels []int, links []string) {
	levels, links, _, _ = p.headingEntries()
	return levels, links
}

// headingEntries are the headings with their ids and words too.
func (p *Paper) headingEntries() (levels []int, links, ids, texts []string) {
	var entities []*int64
	var htmls []string
	previous, parts := -2, 0
	for index, id := range p.doc.MainBlockOrder {
		node := p.node(id)
		var text, html string
		if node.Type == "heading" {
			text = p.headingText(node)
			html = p.headingContentsHTML(node)
			parts++
		} else {
			text = p.numberedRunin(node)
			if text == "" {
				continue
			}
			html = p.numberedRuninHTML(node)
		}
		var entity *int64
		if node.Semantics != nil {
			entity = node.Semantics.Entity
		}
		if entity != nil && previous == index-1 && len(entities) > 0 && entities[len(entities)-1] != nil && *entities[len(entities)-1] == *entity {
			texts[len(texts)-1] += " " + text
			htmls[len(htmls)-1] += " " + html
			previous = index
			continue
		}
		previous = index
		levels = append(levels, p.contentsDepth(id, node.Type == "heading"))
		entities = append(entities, entity)
		texts = append(texts, text)
		htmls = append(htmls, html)
		ids = append(ids, id)
	}
	if parts == 0 {
		return nil, nil, nil, nil
	}
	for index := range levels {
		links = append(links, "<a href=\"#"+ids[index]+"\""+p.contentsName(texts[index], ids[index])+">"+htmls[index]+"</a>")
	}
	return levels, links, ids, texts
}

// contentsDepth is how deep a heading or a numbered run-in title stands in the paper, 1 for one under no other.
func (p *Paper) contentsDepth(identifier string, heading bool) int {
	p.headingTag(identifier)
	if heading {
		return max(p.headingDepths[identifier], 1)
	}
	return p.headingDepths[identifier] + 1
}

// headingText is the text a contents entry shows for a heading: its words, image alternatives and, where the heading
// holds a formula, the formula's clean linear AltText (plain letters instead of raw math italic
// Unicode glyphs, with scripts and accents preserved).
func (p *Paper) headingText(node *paperdoc.Node) string {
	var text strings.Builder
	for _, span := range node.Content {
		switch {
		case span.Type == "image":
			if span.ExternalLink == nil && (span.Decorative == nil || !*span.Decorative) && !htmlkit.UndescribedSpan(span) {
				text.WriteString(*span.Alt)
			}
		case span.Text != nil:
			text.WriteString(*span.Text)
		case span.Type == "math":
			text.WriteString(p.mathAltText(mustString(span.Node, "node")))
		}
	}
	return text.String()
}

// headingContentsHTML is headingText formatted as inline HTML for <nav id="contents">, keeping
// subscripts and superscripts of heading formulas as <sub> and <sup>.
func (p *Paper) headingContentsHTML(node *paperdoc.Node) string {
	var out strings.Builder
	for _, span := range node.Content {
		switch {
		case span.Type == "image":
			if span.ExternalLink == nil && (span.Decorative == nil || !*span.Decorative) && !htmlkit.UndescribedSpan(span) {
				out.WriteString(htmlkit.Escape(*span.Alt))
			}
		case span.Text != nil:
			out.WriteString(htmlkit.Escape(*span.Text))
		case span.Type == "math":
			out.WriteString(p.mathContentsHTML(mustString(span.Node, "node")))
		}
	}
	return out.String()
}

func (p *Paper) mathAltText(id string) string {
	node := p.node(id)
	if node != nil && node.MathML != nil {
		if alt := mathexport.AltText(mathexport.ParsePaper(*node.MathML)); alt != "" {
			return alt
		}
	}
	return visibleText(p.renderMath(id))
}

func (p *Paper) mathContentsHTML(id string) string {
	node := p.node(id)
	if node != nil && node.MathML != nil {
		if html := mathexport.AltHTML(mathexport.ParsePaper(*node.MathML)); html != "" {
			return html
		}
	}
	return htmlkit.Escape(visibleText(p.renderMath(id)))
}

// contentsName is the aria-label of a contents entry whose heading has no text, only a formula
// (WCAG 2.4.4): the formula's clean AltText (falling back to visible text). An entry with text
// needs none.
func (p *Paper) contentsName(text string, id string) string {
	if strings.TrimSpace(text) != "" {
		return ""
	}
	name := mathHeadingName(p.spans(p.node(id).Content))
	if name == "" {
		name = "Heading"
	}
	return " aria-label=\"" + htmlkit.Escape(name) + "\""
}

// hasPrintedContents tells that the paper prints its own table of contents (\tableofcontents: a
// "Contents" title, a paragraph or a heading (a book's \chapter*), followed by two or more short
// paragraphs ending in page numbers).
func (p *Paper) hasPrintedContents() bool {
	if p.printedContents == nil {
		found := p.findPrintedContents()
		p.printedContents = &found
	}
	return *p.printedContents
}

func (p *Paper) findPrintedContents() bool {
	titled, run := false, 0
	for _, id := range p.doc.MainBlockOrder {
		node := p.node(id)
		var text string
		switch node.Type {
		case "paragraph":
			text = strings.TrimSpace(paragraphText(node))
		case "heading":
			text = strings.TrimSpace(p.headingText(node))
		}
		if titled && node.Type == "paragraph" && len(text) < 200 && printedPage.MatchString(text) {
			run++
			continue
		}
		if run >= 2 {
			return true
		}
		titled = text != "" && contentsTitles[strings.ToLower(strings.TrimRightFunc(text, unicode.IsPunct))]
		run = 0
	}
	return run >= 2
}

// contentsAtTop is the generated contents when the paper prints its own table of contents (the
// author, 2026-11-17, decision 095 amendment 3): it opens the page, before main.
func (p *Paper) contentsAtTop() string {
	if !p.hasPrintedContents() {
		return ""
	}
	return p.contents()
}

// contentsAtEnd is the generated contents after the text, for a paper without a printed one.
func (p *Paper) contentsAtEnd() string {
	if p.hasPrintedContents() {
		return ""
	}
	return p.contents()
}

// contentsLink is the banner's line that leads to the table of contents, also when the contents open the
// page (decision 095 amendment 4): the banner names the contents the same way on every page.
func (p *Paper) contentsLink() string {
	if levels, _ := p.headings(); len(levels) == 0 {
		return ""
	}
	return `<p class="page-links"><a href="#` + htmlkit.ContentsID + `">Contents</a></p>`
}

// contents is the table of contents after the text: the headings as nested lists by depth. Headings of one level stand in one list, also
// where the paper skips a level above them (papers/0116).
func (p *Paper) contents() string {
	levels, links := p.headings()
	if len(levels) == 0 {
		return ""
	}
	// A nested list may move into its own chapter's English navigation.
	// Mark each list so its entries keep their language after the split.
	openList := "<ol>"
	nav := `<nav id="` + htmlkit.ContentsID + `" aria-label="Contents" tabindex="-1"`
	if !p.english() {
		openList = `<ol lang="` + htmlkit.Escape(htmlkit.DocumentLanguageOf(p.doc)) + `">`
		nav += ` lang="en"`
	}
	var list strings.Builder
	var open []int // the levels of the lists that are open, the innermost last
	for index, link := range links {
		level := levels[index]
		for len(open) > 1 && open[len(open)-2] >= level {
			list.WriteString("</li></ol>")
			open = open[:len(open)-1]
		}
		if len(open) == 0 || open[len(open)-1] < level {
			list.WriteString(openList)
			open = append(open, level)
		} else {
			list.WriteString("</li>")
			open[len(open)-1] = level
		}
		list.WriteString("<li>" + link)
	}
	list.WriteString(strings.Repeat("</li></ol>", len(open)))
	return nav + `><h2>Contents</h2>` + list.String() + "</nav>"
}

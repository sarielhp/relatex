package html

import (
	"slices"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/mathexport"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// headingLevels are the ranks of the sectioning counters; the table of contents starts at the
// highest rank the paper uses (a paper's sections, a book's parts or chapters).
var headingLevels = map[string]int{"part": 0, "chapter": 1, "section": 2, "subsection": 3, "subsubsection": 4, "paragraph": 5}

// headings are the main text's headings with their depth and link. The lines of one heading
// (a chapter's "Chapter 1" above its title) are one entry.
func (p *Paper) headings() (levels []int, links []string) {
	var entities []*int64
	var texts []string
	var ids []string
	previous := -2
	for index, id := range p.doc.MainBlockOrder {
		node := p.node(id)
		if node.Type != "heading" {
			continue
		}
		text := p.headingText(node)
		var entity *int64
		counter := ""
		if node.Semantics != nil {
			entity = node.Semantics.Entity
			if node.Semantics.Counter != nil {
				counter = *node.Semantics.Counter
			}
		}
		if entity != nil && previous == index-1 && len(entities) > 0 && entities[len(entities)-1] != nil && *entities[len(entities)-1] == *entity {
			texts[len(texts)-1] += " " + text
			previous = index
			continue
		}
		previous = index
		level, ranked := headingLevels[counter]
		if !ranked {
			level = headingLevels["section"]
		}
		levels = append(levels, level)
		entities = append(entities, entity)
		texts = append(texts, text)
		ids = append(ids, id)
	}
	top := slices.Min(append(slices.Clone(levels), headingLevels["section"]))
	for index := range levels {
		levels[index] -= top - 1
		links = append(links, "<a href=\"#"+ids[index]+"\""+p.contentsName(texts[index], ids[index])+">"+htmlkit.Escape(texts[index])+"</a>")
	}
	return levels, links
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

func (p *Paper) mathAltText(id string) string {
	node := p.node(id)
	if node != nil && node.MathML != nil {
		if alt := mathexport.AltText(mathexport.ParsePaper(*node.MathML)); alt != "" {
			return alt
		}
	}
	return visibleText(p.renderMath(id))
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

// contents is the table of contents after the text: the headings as nested lists by depth.
func (p *Paper) contents() string {
	levels, links := p.headings()
	if len(levels) == 0 {
		return ""
	}
	var list strings.Builder
	depth := 0
	for index, link := range links {
		level := min(levels[index], depth+1)
		for depth > level {
			list.WriteString("</li></ol>")
			depth--
		}
		if depth == level {
			list.WriteString("</li>")
		} else {
			list.WriteString("<ol>")
			depth++
		}
		list.WriteString("<li>" + link)
	}
	for depth > 0 {
		list.WriteString("</li></ol>")
		depth--
	}
	return `<nav id="` + htmlkit.ContentsID + `" aria-label="Contents" tabindex="-1"><h2>Contents</h2>` + list.String() + "</nav>"
}

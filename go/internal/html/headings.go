package html

import (
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/pagetree"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// Heading levels, the title and the skip link (decision 088).

// SkipLink is the body's first element: a link to the main content, shown when it has the focus.
const SkipLink = `<a class="skip-link" href="#` + htmlkit.MainID + `">Skip to main content</a>`

// titleMarks are the marks a title may end with (a \thanks call) that the front matter's title
// leaves out.
const titleMarks = "∗*†‡§¶"

// headingTag is a heading's element: h(1 + the number of sections around it), from h2 for a
// top-level unit (a paper's \section, a book's \part or \chapter) to h6, so the levels follow
// the document's nesting and never skip; the title is the page's h1.
func (p *Paper) headingTag(identifier string) string {
	if p.headingDepths == nil {
		p.headingDepths = map[string]int{}
		p.nestHeadings(p.doc.Root, 0)
	}
	level := min(max(1+p.headingDepths[identifier], 2), 6)
	return "h" + strconv.Itoa(level)
}

// The split can hide a separate number and put its text in the next
// heading's name. Keep that first line free of focus attributes.
func (p *Paper) separateNumberCandidate(id string) bool {
	parent := p.doc.Nodes[p.parentMap()[id]]
	if parent == nil || len(parent.Children) < 2 || parent.Children[0] != id {
		return false
	}
	next := p.doc.Nodes[parent.Children[1]]
	return next != nil && next.Type == "heading"
}

// headingName is the accessible name a heading without text needs (axe and Ace's empty-heading):
// a heading of formulas only is named by the text its formulas show (as its contents entry is),
// and a heading of rules only (titlesec's rule after a title, a box before an appendix's title)
// is decoration, hidden from assistive technology. A heading with text needs nothing.
func headingName(node *paperdoc.Node, content string) string {
	decoration, picture, formula := true, false, false
	for _, span := range node.Content {
		if span.Text != nil && strings.TrimSpace(*span.Text) != "" {
			return ""
		}
		decoration = decoration && (span.Type == "rule" || span.Type == "text")
		picture = picture || span.Type == "image"
		formula = formula || span.Type == "math"
	}
	if picture && !formula {
		// The image already has a name. Its SVG may contain unrelated labels.
		return ""
	}
	name := mathHeadingName(content)
	if picture {
		var parts []string
		for _, child := range pagetree.Parse(content).Children {
			parts = append(parts, strings.Fields(child.HeadingText())...)
		}
		name = strings.Join(parts, " ")
	}
	if name != "" {
		return " aria-label=\"" + htmlkit.Escape(name) + "\""
	}
	if decoration {
		return " aria-hidden=\"true\""
	}
	return ""
}

// nestHeadings records the depth of each heading below a node: the sections that hold it.
func (p *Paper) nestHeadings(identifier string, depth int) {
	node := p.node(identifier)
	switch node.Type {
	case "heading":
		p.headingDepths[identifier] = depth
		return
	case "paragraph":
		if RuninSpansNode(node) > 0 {
			p.headingDepths[identifier] = depth
		}
		return
	case "section":
		depth++
	}
	for _, id := range node.Children {
		p.nestHeadings(id, depth)
	}
}

// titleBlock is the paragraph that can be promoted to a heading on its own.
func (p *Paper) titleBlock() string {
	if blocks := p.titleBlocks(); len(blocks) == 1 {
		return blocks[0]
	}
	return ""
}

// titleBlocks finds the consecutive paragraphs that print the complete front matter title.
// The kernel's \maketitle can print each explicit line break as a new paragraph.
func (p *Paper) titleBlocks() []string {
	if p.title != nil {
		return p.title
	}
	front, _ := p.doc.FrontmatterRecord()
	title, _ := front["title"].(string)
	words := strings.Fields(TitleText(title))
	p.title = []string{}
	if len(words) == 0 {
		return p.title
	}
	var blocks []string
	remaining := words
	for _, id := range p.doc.MainBlockOrder {
		node := p.node(id)
		if node.Type == "heading" {
			break
		}
		var line string
		if node.Type == "paragraph" {
			line = paragraphText(node)
		}
		count := titlePrefix(remaining, line)
		if count == 0 {
			blocks, remaining = nil, words
			count = titlePrefix(remaining, line)
			if count == 0 {
				continue
			}
		}
		blocks = append(blocks, id)
		remaining = remaining[count:]
		if len(remaining) == 0 {
			p.title = blocks
			return p.title
		}
	}
	return p.title
}

func titlePrefix(title []string, text string) int {
	line := strings.Fields(text)
	if len(line) <= len(title) && slices.EqualFunc(title[:len(line)], line, strings.EqualFold) {
		return len(line)
	}
	// A trailing note mark may be omitted only once this line completes the title.
	if slices.EqualFunc(title, strings.Fields(TitleText(text)), strings.EqualFold) {
		return len(title)
	}
	return 0
}

// paragraphText is the text of a paragraph's text spans.
func paragraphText(node *paperdoc.Node) string {
	var builder strings.Builder
	for _, span := range node.Content {
		if span.Type == "text" && span.Text != nil {
			builder.WriteString(*span.Text)
		}
	}
	return builder.String()
}

// TitleText is a title compared as text: white space runs as one space, trimmed, without the
// marks it ends with.
func TitleText(text string) string {
	return strings.TrimRight(strings.Join(strings.FieldsFunc(text, unicode.IsSpace), " "), titleMarks+" ")
}

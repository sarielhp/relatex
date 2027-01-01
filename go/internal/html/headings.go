package html

import (
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/frontpage"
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
		p.nestHeadings(p.doc.Root, 0, &runinRanks{})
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

// hideHeadingRules marks the drawn rules of a heading (titlesec decoration) as no content: a screen
// reader would announce each empty rule span as an object in the heading.
func hideHeadingRules(content string) string {
	return strings.ReplaceAll(content, `<span data-kind="rule"`, `<span aria-hidden="true" data-kind="rule"`)
}

// nestHeadings records the depth of each heading below a node: the sections that hold it, and for a run-in title the run-in titles of
// higher rank it stands under in its section.
func (p *Paper) nestHeadings(identifier string, depth int, open *runinRanks) {
	node := p.node(identifier)
	switch node.Type {
	case "heading":
		p.headingDepths[identifier] = depth
		return
	case "paragraph":
		if RuninSpansNode(node) > 0 {
			p.headingDepths[identifier] = depth + open.enter(rankOf(node))
		} else if identifier == p.abstractWord().Block {
			p.headingDepths[identifier] = depth
		}
		return
	case "section":
		depth, open = depth+1, &runinRanks{}
	}
	for _, id := range node.Children {
		p.nestHeadings(id, depth, open)
	}
}

// titleBlock is the paragraph that is the page's title heading: the first the document names (decision 213), or the only one that prints
// the title of a document that names none.
func (p *Paper) titleBlock() string {
	if blocks := p.titleBlocks(); len(blocks) == 1 || p.titleNamed {
		return blocks[0]
	}
	return ""
}

// titleLineCSS sets the lines of a title (`\\` in \title), paragraphs of their own, as the lines of one: at the distance of the lines of a
// heading, with no space of a paragraph between them.
const titleLineCSS = `p.title-line { line-height: 1.3; }
.title-line:has(+ .title-line) { margin-bottom: 0; }
.title-line + .title-line { margin-top: 0; }
`

// largeSize is from how many times the size of the page's text on the lines of a paragraph stand as near to each other as those of a heading.
const largeSize = 1.15

// largeText is whether all words of a paragraph are in letters larger than those of the text: a title the paper sets by hand.
func (p *Paper) largeText(node *paperdoc.Node) bool {
	words := false
	for _, span := range node.Content {
		if span.Type != "text" || paperdoc.BlankSpan(span) || span.Script != nil {
			continue
		}
		if float64(paperdoc.TextSize(span)) < largeSize*float64(p.base) {
			return false
		}
		words = true
	}
	return words && p.base > 0
}

// titleBlocks finds the consecutive paragraphs that print the complete front matter title.
// The kernel's \maketitle can print each explicit line break as a new paragraph.
func (p *Paper) titleBlocks() []string {
	if p.title != nil {
		return p.title
	}
	front, _ := p.doc.FrontmatterRecord()
	if blocks, _ := front["title_blocks"].([]any); len(blocks) > 0 {
		for _, block := range blocks {
			if id, ok := block.(string); ok {
				p.title, p.titleNamed = append(p.title, id), true
				p.titleInferred = front[frontpage.TitleInferredKey] == true
			}
		}
		return p.title
	}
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

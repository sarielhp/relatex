package html

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// A title set by hand (decision 216): the page's h1 is the paragraph the document prints, in its own letters, at its place and with the space
// of a paragraph around it. Its lines, when they are paragraphs, are blocks inside one h1.

// handTitleCSS takes back what a browser gives an h1 and gives the title the rules of a paragraph (pageStyle).
func (p *Paper) handTitleCSS() string {
	if len(p.handTitleLines()) == 0 {
		return ""
	}
	return `h1.hand-title, h1.hand-title-lines { font: inherit; overflow-wrap: anywhere; }
h1.hand-title-lines { margin: 0; }
.hand-title { display: block; margin: 1rem 0; white-space: pre-wrap; }
.hand-title[data-close] { margin-top: -1rem; }
.hand-title[data-large] { line-height: 1.3; }
.hand-title[data-flush-right] { display: flow-root; }
.hand-title[data-flush-right] [data-line-break] br { clear: right; }
`
}

// handTitleLines are the paragraphs of a title set by hand, nil when the document has none.
func (p *Paper) handTitleLines() []string {
	if lines := p.titleBlocks(); p.titleInferred {
		return lines
	}
	return nil
}

func (p *Paper) handTitle(identifier string) bool {
	return slices.Contains(p.handTitleLines(), identifier)
}

// handTitleTag is the element of a paragraph of the title: the heading itself, or a line in it.
func (p *Paper) handTitleTag() string {
	if len(p.handTitleLines()) > 1 {
		return "span"
	}
	return "h1"
}

// handTitleHeading is the heading of a title of several lines, written at its first; the others stand in it. A rule printed
// under a line stands behind the heading.
func (p *Paper) handTitleHeading(lines []string, identifier string) string {
	if identifier != lines[0] {
		return ""
	}
	shown, rules := make([]string, len(lines)), make([]string, len(lines))
	var spans []*paperdoc.Span
	for index, id := range lines {
		shown[index] = p.renderNode(id)
		rules[index] = printedRuleHTML(p.node(id).RuleAfter)
		spans = append(spans, p.node(id).Content...)
	}
	content := strings.Join(shown, " ")
	return `<h1 class="hand-title-lines"` + p.formulaName(content, spans) + ">" + content + "</h1>" + strings.Join(rules, "")
}

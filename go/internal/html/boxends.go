package html

import (
	"slices"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// boxEndsCSS sets the boxes of a paragraph (paperdoc.Span.BoxEnd) beside each other as far as the page is wide.
const boxEndsCSS = `span[data-join="box"] { display: inline-block; vertical-align: top; max-width: 100%; margin: 0 1.2em .8em; white-space: normal; text-align: center; text-indent: 0; }
`

func endsBox(span *paperdoc.Span) bool { return span.BoxEnd }

// boxEdge is the markup of the boxes of a paragraph before the span at index, or behind the last one.
func boxEdge(content []*paperdoc.Span, index int) string {
	switch {
	case !slices.ContainsFunc(content, endsBox):
		return ""
	case index == 0:
		return `<span data-join="box">`
	case index == len(content):
		return "</span>"
	case content[index-1].BoxEnd:
		return `</span><span data-join="box">`
	}
	return ""
}

func (p *Paper) boxEndCSS() string {
	if p.doc != nil {
		for _, node := range p.doc.Nodes {
			if node != nil && slices.ContainsFunc(node.Content, endsBox) {
				return boxEndsCSS
			}
		}
	}
	return ""
}

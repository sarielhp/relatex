package semantic

import (
	"strings"

	"github.com/sarielhp/relatex/internal/inline"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// spokenText is a text span's text, or for a glyph with no character but a name (marvosym's
// Tumbler) the name in brackets, since Markdown and Typst have no label to carry it beside U+FFFD.
func spokenText(span *paperdoc.Span) string {
	if span.GlyphName != nil {
		return "[" + inline.GlyphLabel(*span.GlyphName) + "]"
	}
	return mustString(span.Text, "text")
}

// renderedContent is a node's content spans rendered by a writer, and whether the node has any:
// a page total that carries its own printed content renders it instead of its count.
func renderedContent(node *paperdoc.Node, render func(*paperdoc.Span, *paperdoc.Node) string) (string, bool) {
	if len(node.Content) == 0 {
		return "", false
	}
	var rendered strings.Builder
	for _, span := range node.Content {
		rendered.WriteString(render(span, node))
	}
	return rendered.String(), true
}

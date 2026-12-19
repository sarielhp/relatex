package core

import (
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	"github.com/sarielhp/relatex/internal/typstsource/text"
	"github.com/sarielhp/relatex/internal/xmltree"
)

// MathText is a math span's text as spoken: its MathML's characters, each mspace read as a space, NFKC-normalised
// and stripped; "" for a formula with no MathML.
func (c *Ctx) MathText(span *paperdoc.Span) string {
	mathml := text.PtrText(c.Node(markup.ReqStr(span.Node, "node")).MathML)
	if mathml == "" {
		return ""
	}
	root, err := xmltree.Parse(mathml)
	if err != nil {
		stagefail.Fail("undefined method 'xpath' for nil")
	}
	var builder strings.Builder
	spacedText(root, &builder)
	return text.Strip(norm.NFKC.String(builder.String()))
}

// TextWithMath is the spans' text with each formula as its spoken text (MathText); other spans add nothing.
func (c *Ctx) TextWithMath(spans []*paperdoc.Span) string {
	var builder strings.Builder
	for _, span := range spans {
		switch span.Type {
		case "text":
			builder.WriteString(markup.ReqStr(span.Text, "text"))
		case "math":
			builder.WriteString(c.MathText(span))
		}
	}
	return builder.String()
}

// spacedText is the node's text with each mspace read as a space.
func spacedText(node *xmltree.Node, builder *strings.Builder) {
	if node.Name == "" {
		builder.WriteString(node.Text)
		return
	}
	if node.Name == "mspace" {
		builder.WriteByte(' ')
		return
	}
	for _, child := range node.Children {
		spacedText(child, builder)
	}
}

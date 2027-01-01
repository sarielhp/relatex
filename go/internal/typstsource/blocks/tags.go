package blocks

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/footnotes"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

// displayTag: a display's printed tag, first source winning: its tag paragraph's, a tagged
// row's, a text span's, a neighbouring math span's, or its formula's equation-label cells.
func displayTag(ctx *core.Ctx, node, math *paperdoc.Node, taggedRows []*paperdoc.Node, spans []*paperdoc.Span, index int) *string {
	tags := slices.Clone(ctx.Tags.Of(node.ID))
	for _, row := range taggedRows {
		tags = append(tags, rowTag(row))
	}
	tags = append(tags, spanTags(ctx, spans, index)...)
	for _, text := range ctx.Math.LabelTags(markup.ReqStr(math.MathML, "mathml")) {
		if text != "" {
			tags = append(tags, text)
		}
	}
	if len(tags) > 0 {
		return &tags[0]
	}
	return namedTag(node, spans[index+1:])
}

// namedTag is a tag of words, \tag*{Rule 1}: what an equation prints behind its formula.
func namedTag(node *paperdoc.Node, behind []*paperdoc.Span) *string {
	if node.Semantics == nil || !strings.HasPrefix(strtext.PtrText(node.Semantics.Environment), "equation") {
		return nil
	}
	var words strings.Builder
	for _, span := range behind {
		if span.Type != "text" {
			return nil
		}
		if !footnotes.IsMarkAgain(span) {
			words.WriteString(strtext.PtrText(span.Text))
		}
	}
	name := strtext.Strip(words.String())
	if name == "" {
		return nil
	}
	return &name
}

// Tag is the number or name LaTeX printed at an equation: its text, and its markup where it holds formulas
// (\tag{$P$} prints an italic P, papers2/0267), "" where the text says it all.
type Tag struct {
	Text, Markup string
}

// numbering is the tag as the value of a numbering function; its formulas stand in a box, one piece of the tag.
func (t *Tag) numbering() string {
	if t.Markup != "" {
		return "box[" + t.Markup + "]"
	}
	return strtext.TypstString(t.Text)
}

// equationTag is the display's tag with its markup, where the spans that print it hold formulas; index is the
// display's own formula among its spans.
func equationTag(ctx *core.Ctx, env core.Env, node *paperdoc.Node, index int, text *string) *Tag {
	if text == nil {
		return nil
	}
	return &Tag{Text: *text, Markup: tagMarkup(ctx, env, node, index, *text)}
}

// tagMarkup is the display's tag as Typst text where the spans that print it hold formulas or links, "" where its text says it all.
func tagMarkup(ctx *core.Ctx, env core.Env, node *paperdoc.Node, index int, text string) string {
	for _, spans := range [][]*paperdoc.Span{ctx.Tags.SpansOf(node.ID), node.Content[:index], node.Content[index+1:]} {
		more := slices.ContainsFunc(spans, func(span *paperdoc.Span) bool { return span.Type != "text" })
		if printed, ok := ctx.TagText(spans); ok && more && printed == text {
			return strtext.Strip(ctx.Renderer().Inline(ctx, spans, node.ID, 0, env))
		}
	}
	return ""
}

// spanTags: the tags printed by the spans before and after the display formula. A tag is one span ("(54)"), or
// several that print "(…)" together: one typeset with math, read as its characters ((A) for \tag{$A$}), or in more
// than one font ("(", an italic name and ") (14)", papers6/0519).
func spanTags(ctx *core.Ctx, spans []*paperdoc.Span, display int) []string {
	tags := []string{}
	for _, part := range [][]*paperdoc.Span{spans[:display], slices.DeleteFunc(slices.Clone(spans[display+1:]), footnotes.IsMarkAgain)} {
		single, bare := []string{}, []string{}
		for _, span := range part {
			text := strtext.Strip(strtext.PtrText(span.Text))
			switch {
			case span.Type != "text":
			case markup.TagPattern.MatchString(text):
				single = append(single, text)
			case markup.BareTagText(text):
				bare = append(bare, text)
			}
		}
		if tag, ok := ctx.TagText(part); ok && len(single) == 0 {
			single = append(single, tag)
		}
		tags = append(tags, append(single, bare...)...)
	}
	return tags
}

// rowTag: a math row's recorded tag as LaTeX printed it: a bare tag (\qedhere's □, a
// \tag* symbol) stays bare; only a tag recorded with its parentheses keeps them.
func rowTag(row *paperdoc.Node) string {
	return strtext.Strip(strtext.PtrText(row.Tag))
}

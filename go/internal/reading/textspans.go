package reading

import (
	"fmt"

	"github.com/sarielhp/relatex/internal/language"
)

// Text spans: their paint, their language and how a glyph run joins its block's last span.

// recordTextPaint is one shipout record of a glyph painted in a non-black fill. A slot shipped
// in two different colors has no single color and stays uncolored.
func (e *Evidence) recordTextPaint(row *DiagnosticRecord) {
	name := ruleKey{row.Owner, row.Slot}
	color := row.Color
	if known, seen := e.textPaint[name]; seen && known != color {
		color = ""
	}
	e.textPaint[name] = color
}

// textColor is the fill color of the glyph at the active slot, "" for black.
func (e *Evidence) textColor(owner *FlowCandidate) string {
	return e.textPaint[ruleKey{owner.Owner, e.activeSlot}]
}

// spanPaint is what the shipout recorded for a text item's slot beyond its font: its fill color
// ("" for black) and its language tag ("" for the document's language).
type spanPaint struct{ color, lang string }

// recordTextLanguage is one shipout record of a glyph set in another language than the
// document's. A slot shipped in two languages, or in one the table cannot map, carries none.
func (e *Evidence) recordTextLanguage(row *DiagnosticRecord) {
	name := ruleKey{row.Owner, row.Slot}
	tag := language.SpanTag(row.Language, e.mainTag)
	if known, seen := e.textLanguage[name]; seen && known != tag {
		tag = ""
	}
	e.textLanguage[name] = tag
}

// spanLanguage is the language tag of the glyph at the active slot, "" for the document's.
func (e *Evidence) spanLanguage(owner *FlowCandidate) string {
	return e.textLanguage[ruleKey{owner.Owner, e.activeSlot}]
}

func sameCitation(a, b Citation) bool {
	return a.HasCitation == b.HasCitation && a.HasCitationLink == b.HasCitationLink && a.HasBibEntry == b.HasBibEntry &&
		equalValues(a.Citation, b.Citation) && equalValues(a.CitationLink, b.CitationLink) && equalValues(a.BibliographyEntry, b.BibliographyEntry)
}

func (e *Evidence) appendText(block *Block, item *FlowItem, paint spanPaint, fallbackStyle *StyleValue) error {
	if space, rest, ok := foreignSpace(item); ok {
		if err := e.appendText(block, space, paint, fallbackStyle); err != nil {
			return err
		}
		item = rest
	}
	if space, rest, ok := undecoratedSpace(item, lastSpan(block)); ok {
		if err := e.appendText(block, space, paint, fallbackStyle); err != nil {
			return err
		}
		item = rest
	}
	text := item.Space + item.Text
	var style *StyleValue
	if e.textStyles != nil {
		var err error
		style, err = e.textStyles.itemStyle(item)
		if err != nil {
			return err
		}
	}
	if style == nil {
		style = fallbackStyle
	}
	if last := lastSpan(block); e.canMergeTextSpan(block, last, item, paint, style) {
		last.Text = withMark(last.Text, text)
		e.markTagSpan(last, item)
		return nil
	}
	span, err := e.newTextSpan(item, text, paint, style)
	if err != nil {
		return err
	}
	span = e.rememberTableSpan(span)
	e.markTagSpan(span, item)
	push(block, span)
	return nil
}

func (e *Evidence) canMergeTextSpan(block *Block, last *Span, item *FlowItem, paint spanPaint, style *StyleValue) bool {
	if last == nil || last.HasGlyphName || item.HasGlyphName || last.LineBreak || titleEdge(block, item) || e.startsTabPart() {
		return false
	}
	if last.Type != "text" && last.Type != "reference" {
		return false
	}
	return equalValues(last.Reference, item.Reference) && sameStyle(last.Style, style) &&
		last.Color == paint.color && last.Lang == paint.lang &&
		sameCitation(last.Citation, item.Citation) && e.sameTableOrigin(last) &&
		last.HasExternalLink == item.HasExternalLink && equalValues(last.ExternalLink, item.ExternalLinkRaw) &&
		last.HasDecoration == item.HasDecoration && last.Decoration == item.Decoration &&
		last.HasScript == item.HasScript && last.Script == item.Script
}

func (e *Evidence) newTextSpan(item *FlowItem, text string, paint spanPaint, style *StyleValue) (*Span, error) {
	// A text underline (relatex-external-math, text_underline) keeps its decoration on the span; a
	// citation number TeX set raised (relatex-flow, script) its superscript.
	span := &Span{
		Type: "text", Text: text, HasText: true, Style: style, Color: paint.color, Lang: paint.lang,
		Citation: item.Citation,
	}
	if item.HasExternalLink {
		span.ExternalLink, span.HasExternalLink = item.ExternalLinkRaw, true
	}
	if item.HasDecoration {
		span.Decoration, span.HasDecoration = item.Decoration, true
	}
	if item.HasScript {
		span.Script, span.HasScript = item.Script, true
	}
	if item.HasGlyphName {
		span.GlyphName, span.HasGlyphName = item.GlyphName, true
	}
	if truthy(item.Reference) {
		definition, ok := e.references.Get(item.Reference)
		if !ok {
			return nil, failure("Dangling reference execution")
		}
		e.referenceCnt++
		span.Type = "reference"
		span.ID = fmt.Sprintf("r%d", e.referenceCnt)
		span.Reference = item.Reference
		span.Target = definition.Target
	}
	return span, nil
}

// undecoratedSpace: the space before an underlined run (" \underline{word}") is set outside the
// underline box, so it is no part of the decoration; it joins the text before the run. After a
// formula (\underline{Procedure $P$ here}) the space may be inside the box: it keeps the decoration.
func undecoratedSpace(item *FlowItem, last *Span) (space, rest *FlowItem, ok bool) {
	if !item.HasDecoration || item.Space == "" {
		return nil, item, false
	}
	if last != nil && ((last.HasDecoration && last.Decoration == item.Decoration) || (last.Type != "text" && last.Type != "reference")) {
		return nil, item, false
	}
	if truthy(item.Reference) {
		return nil, item, false
	}
	space = item.Clone()
	space.Text, space.HasText, space.Space, space.HasSpace = item.Space, true, "", true
	space.Decoration, space.HasDecoration = "", false
	space.GlyphName, space.HasGlyphName = "", false
	// The space before a link's underlined text (\href{..}{\underline{debunked}}) is outside the link
	// too; inside a link (\href{..}{a \underline{b}}) it stays in it.
	if last == nil || last.HasExternalLink != item.HasExternalLink || !equalValues(last.ExternalLink, item.ExternalLinkRaw) {
		space.HasExternalLink, space.ExternalLink, space.ExternalLinkRaw = false, 0, nil
	}
	rest = item.Clone()
	rest.Space, rest.HasSpace = "", true
	return space, rest, true
}

// foreignSpace splits a word space set in another font than the glyphs on both sides of it
// (\texttt{repeat} \texttt{repeat}: a roman space between two typewriter words, papers4/0919;
// decided 2026-11-09; the collector's space_style) into a run of its own in that font, so the two
// runs stay apart. A reference's text stays one span.
func foreignSpace(item *FlowItem) (space, rest *FlowItem, ok bool) {
	if !item.HasSpaceStyle || item.Space != " " || truthy(item.Reference) {
		return nil, item, false
	}
	space = item.Clone()
	space.Text, space.HasText, space.Space, space.HasSpace = " ", true, "", true
	space.Style, space.HasStyle = item.SpaceStyle, true
	space.GlyphName, space.HasGlyphName = "", false
	space.SpaceStyle, space.HasSpaceStyle = nil, false
	rest = item.Clone()
	rest.Space, rest.HasSpace = "", true
	rest.GlyphName, rest.HasGlyphName = "", false
	rest.SpaceStyle, rest.HasSpaceStyle = nil, false
	return space, rest, true
}

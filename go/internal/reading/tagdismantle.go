package reading

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/mathml"
	"github.com/sarielhp/relatex/internal/notes"
	"github.com/sarielhp/relatex/internal/xmltree"
)

// dismantleMixedTagRow rewrites a tag-only row whose tag mixes words with math
// (\ctag{... $\forall$-quantification rule} on its own alignat row, papers6/0519
// TABLE II) from a display formula — which TeX never set as one: the row prints only
// the tag — into the tag line's spans: its words as text spans in their glyph styles
// and each inner formula as a math span of its own (the collector's inline record
// for $\forall$, held under a synthetic occurrence, tagOccurrences). The row's own
// formula is consumed with it. Refuses, keeping the display, when the tag holds
// references or an inner formula has no matching inline record.
// The dismantled spans join a neighbouring row of the same alignment when there is one
// (the row above, else the row below: the tag line prints with its alignment, its inner
// formula beside that row's formula as TeX set it beside the display), else the tag
// row's own block becomes the tag line as a paragraph.
func (e *Evidence) dismantleMixedTagRow(block, prev, next *Block) bool {
	span, _, class, parts, ok := e.tagOnlyRow(block)
	if !ok || len(parts) == 0 || e.hasEnclosingLink(span.Occurrence) || len(e.mathReferencesFor(span.Occurrence)) > 0 {
		return false
	}
	inners, ok := e.innerTagFormulas(parts, span)
	if !ok {
		return false
	}
	spans, occurrences, ok := e.mixedTagSpans(parts, span, inners)
	if !ok {
		return false
	}
	e.tagOccurrences = append(e.tagOccurrences, occurrences...)
	host, before := e.tagRowHost(block, class, prev, next)
	if host == nil {
		block.Type = "paragraph"
		block.Content = spans
		e.consumeTagRow(span.Occurrence)
		return true
	}
	// The tag block keeps the moved spans so FlowBlocks remaps its flow items to the host.
	block.Content = spans
	if before {
		host.Content = append(spans, host.Content...)
	} else {
		host.Content = append(host.Content, spans...)
	}
	for _, page := range block.Pages {
		host.Pages = union(host.Pages, page)
	}
	e.consumeTagRow(span.Occurrence)
	return true
}

// tagToken is one printed glyph of a mixed tag: a word rune or an inner formula's glyph.
type tagToken struct {
	r    rune
	math bool
}

// tagItem is one flow item of a tag row's formula, in position order: its glyph's text
// style (nil for a math glyph) and whether a space follows it.
type tagItem struct {
	style      *StyleValue
	spaceAfter bool
}

// tagItems are a tag row formula's tag-marked flow items in position order.
func (e *Evidence) tagItems(formula any) []tagItem {
	if e.textStyles == nil {
		return nil
	}
	type placed struct {
		position int64
		item     tagItem
	}
	var found []placed
	for _, candidate := range e.input.FlowCandidates {
		for _, item := range candidate.Items {
			if item.Type != "math" || !item.Tag || !equalValues(item.Formula, formula) {
				continue
			}
			var style *StyleValue
			if item.HasTagStyle {
				style = e.textStyles.values[item.TagStyle]
			}
			found = append(found, placed{asInt(item.Position), tagItem{style: style, spaceAfter: item.Space != ""}})
		}
	}
	slices.SortFunc(found, func(a, b placed) int {
		switch {
		case a.position < b.position:
			return -1
		case a.position > b.position:
			return 1
		}
		return 0
	})
	items := make([]tagItem, len(found))
	for i, entry := range found {
		items[i] = entry.item
	}
	return items
}

// tagTokens are a mixed tag's printed glyphs in order: word runes and inner glyphs.
func tagTokens(parts []tagPart) []tagToken {
	var tokens []tagToken
	for _, part := range parts {
		if part.math != "" {
			for _, r := range part.math {
				tokens = append(tokens, tagToken{r: r, math: true})
			}
		} else {
			for _, r := range part.text {
				tokens = append(tokens, tagToken{r: r})
			}
		}
	}
	return tokens
}

// alignTagStyles gives each word token of a mixed tag the style of its flow item.
// LuaMML drops a hyphen from a tag's items (mathrows.go): within a space-separated
// segment a hyphen with more printed glyphs than items left takes its neighbour's
// style and consumes no item. False when the items cannot be aligned to the glyphs.
func alignTagStyles(tokens []tagToken, items []tagItem) ([]*StyleValue, bool) {
	if len(items) == 0 {
		return nil, false
	}
	printed := make([]int, len(tokens))
	n := 0
	for i := len(tokens) - 1; i >= 0; i-- {
		if tokens[i].r == ' ' && !tokens[i].math {
			printed[i] = n
			n = 0
		} else {
			n++
			printed[i] = n
		}
	}
	itemRemain := make([]int, len(items))
	n = 0
	for i := len(items) - 1; i >= 0; i-- {
		n++
		itemRemain[i] = n
		if items[i].spaceAfter {
			n = 0
		}
	}
	assigned := make([]*StyleValue, len(tokens))
	itemAt := 0
	var prev *StyleValue
	for at, token := range tokens {
		switch {
		case token.math:
			itemAt++
		case token.r == ' ':
		case token.r == '-' && itemAt < len(items) && printed[at] > itemRemain[itemAt]:
			if prev != nil {
				assigned[at] = prev
			} else {
				assigned[at] = items[itemAt].style
			}
		case itemAt >= len(items):
			return nil, false
		default:
			assigned[at] = items[itemAt].style
			if assigned[at] != nil {
				prev = assigned[at]
			}
			itemAt++
		}
	}
	if itemAt != len(items) {
		return nil, false
	}
	return assigned, true
}

// mixedTagSpans builds a dismantled tag's spans (words in their glyph styles, inner
// formulas as math spans under synthetic occurrences) and those occurrences. Refuses
// when the tag prints nothing.
func (e *Evidence) mixedTagSpans(parts []tagPart, span *Span, inners []any) ([]*Span, []RetentionOccurrence, bool) {
	tokens := tagTokens(parts)
	assigned, aligned := alignTagStyles(tokens, e.tagItems(span.Formula))
	if !aligned {
		assigned = make([]*StyleValue, len(tokens))
	}
	spans := []*Span{}
	var occurrences []RetentionOccurrence
	at := 0
	innerAt := 0
	var prev *StyleValue
	for _, part := range parts {
		if part.math != "" {
			formula := inners[innerAt]
			occurrence := "tagf-" + toS(span.Occurrence) + "-" + toS(formula) + "-" + toS(span.Formula)
			occurrences = append(occurrences, RetentionOccurrence{ID: occurrence, Formula: formula})
			spans = append(spans, &Span{Type: "math", Formula: formula, Occurrence: occurrence})
			innerAt++
			at += len([]rune(part.math))
			continue
		}
		textSpans := styledTagText(part.text, assigned[at:at+len([]rune(part.text))], prev, e.tagStyle(span.Formula))
		at += len([]rune(part.text))
		prev = lastSpanStyle(textSpans, prev)
		spans = append(spans, textSpans...)
	}
	if len(spans) == 0 {
		return nil, nil, false
	}
	if spans[0].Type == "text" {
		spans[0].Text = " " + spans[0].Text
	} else {
		spans = append([]*Span{{Type: "text", Text: " ", HasText: true, Style: e.tagStyle(span.Formula)}}, spans...)
	}
	return spans, occurrences, true
}

func lastSpanStyle(spans []*Span, prev *StyleValue) *StyleValue {
	for _, span := range slices.Backward(spans) {
		if span.Style != nil {
			return span.Style
		}
	}
	return prev
}

// tagRowHost is the neighbouring row a dismantled tag joins, and whether its spans precede
// that row's own: the row above (appended) when it is a row of the same alignment in the
// same entity, else the row below (prepended), else nil.
func (e *Evidence) tagRowHost(block *Block, class string, prev, next *Block) (*Block, bool) {
	if prev != nil && equalValues(prev.Entity, block.Entity) && e.sameAlignRow(prev, class) {
		return prev, false
	}
	if next != nil && equalValues(next.Entity, block.Entity) && e.sameAlignRow(next, class) {
		return next, true
	}
	return nil, false
}

// innerTagFormulas are the collector's inline records of a mixed tag's inner formulas, in
// tag order: inline records of the tag row's entity, printing exactly the tag-formula
// mrow's text, whose flow items the collector tag-marked (the $\forall$ of \ctag{...} is
// converted as an inline formula of its own with tag-marked items, like \tag{$A$}'s math).
// Each inner formula is the nearest preceding matching record before the tag row's own
// record (the collector converts the tag's math as the row is built, before the row's
// display conversion at shipout), not yet taken by an earlier tag row.
func (e *Evidence) innerTagFormulas(parts []tagPart, span *Span) (ids []any, ok bool) {
	rowIndex := -1
	for i := range e.input.Maths {
		if equalValues(e.input.Maths[i].Formula, span.Formula) {
			rowIndex = i
			break
		}
	}
	if rowIndex < 0 {
		return nil, false
	}
	row := e.input.Maths[rowIndex]
	if e.tagInnerUsed == nil {
		e.tagInnerUsed = map[string]bool{}
	}
	tagged := e.tagMarkedFormulas()
	var maths []int
	for index, part := range parts {
		if part.math != "" {
			maths = append(maths, index)
		}
	}
	ids = make([]any, len(maths))
	bound := rowIndex
	for k := len(maths) - 1; k >= 0; k-- {
		found := e.innerBefore(parts[maths[k]].math, row.Entity, tagged, bound)
		if found < 0 {
			return nil, false
		}
		e.tagInnerUsed[toS(e.input.Maths[found].Formula)] = true
		ids[k] = e.input.Maths[found].Formula
		bound = found
	}
	return ids, true
}

// tagMarkedFormulas are the formulas with a tag-marked math flow item, by formula id.
func (e *Evidence) tagMarkedFormulas() map[string]bool {
	tagged := map[string]bool{}
	for _, candidate := range e.input.FlowCandidates {
		for _, item := range candidate.Items {
			if item.Type == "math" && item.Tag && item.Formula != nil {
				tagged[toS(item.Formula)] = true
			}
		}
	}
	return tagged
}

// innerBefore is the nearest record before bound (not yet taken for a tag row) of the
// tag row's entity, tag-marked, inline, printing exactly text; -1 when there is none.
func (e *Evidence) innerBefore(text string, entity any, tagged map[string]bool, bound int) int {
	for i := bound - 1; i >= 0; i-- {
		record := e.input.Maths[i]
		if e.tagInnerUsed[toS(record.Formula)] || !tagged[toS(record.Formula)] || !equalValues(record.Entity, entity) {
			continue
		}
		if strings.Contains(record.MathML, "<mtable") || strings.Contains(record.MathML, `display="block"`) {
			continue
		}
		if stripSpace(notes.MathMLText(record.MathML)) == stripSpace(text) {
			return i
		}
	}
	return -1
}

// styledTagText splits one mtext run of a mixed tag into spans per style run (styles are
// per-rune, from alignTagStyles, nil for the fallback style); spaces take the style of
// the glyph before them (prev, or the run's first styled glyph when none).
func styledTagText(text string, styles []*StyleValue, prev, fallback *StyleValue) []*Span {
	var spans []*Span
	var style *StyleValue
	for at, r := range []rune(text) {
		switch {
		case r == ' ' && style == nil && prev != nil:
			style = prev
		case r == ' ' && style == nil:
			style = nextStyle(styles, at)
			if style == nil {
				style = fallback
			}
		case r != ' ' && styles[at] != nil:
			style = styles[at]
		case r != ' ':
			style = fallback
		}
		if len(spans) == 0 || spans[len(spans)-1].Style != style {
			spans = append(spans, &Span{Type: "text", HasText: true, Style: style})
		}
		spans[len(spans)-1].Text += string(r)
	}
	return spans
}

func nextStyle(styles []*StyleValue, at int) *StyleValue {
	for ; at < len(styles); at++ {
		if styles[at] != nil {
			return styles[at]
		}
	}
	return nil
}

// attachMixedTagRow folds a word tag-only row onto a neighbouring row of its alignment
// (the row above, or for a leading tag row the row below) as text spans on the host block.
// A mixed tag is dismantled on its own block instead (dismantleMixedTagRow).
func (e *Evidence) attachMixedTagRow(host, block *Block, before bool) bool {
	span, tag, class, parts, ok := e.tagOnlyRow(block)
	if !ok || len(parts) > 0 || !equalValues(host.Entity, block.Entity) || !e.sameAlignRow(host, class) {
		return false
	}
	if e.hasEnclosingLink(span.Occurrence) {
		return false
	}
	tagSpans, ok := e.tagRowSpans(tag, span)
	if !ok {
		return false
	}
	if before {
		host.Content = append(tagSpans, host.Content...)
	} else {
		host.Content = append(host.Content, tagSpans...)
	}
	for _, page := range block.Pages {
		host.Pages = union(host.Pages, page)
	}
	e.consumeTagRow(span.Occurrence)
	return true
}

// tagParts are a label cell's pieces in print order for a tag mixing words with an inner
// formula (the dismantled form), nil for a plain word tag. A tag typesetting math in any
// other way is no tag-only row (false): math alone (\tag{$A$}) stays a display formula.
func tagParts(cell *xmltree.Node) ([]tagPart, bool) {
	var parts []tagPart
	words, formulas := false, false
	for _, child := range cell.Elements() {
		switch {
		case child.Name == "mtext":
			text := strings.ReplaceAll(child.Content(), " ", " ")
			words = words || strings.TrimSpace(text) != ""
			parts = append(parts, tagPart{text: text})
		case child.Name == "mrow" && child.Attrs["class"] == mathml.TagFormulaClass:
			parts = append(parts, tagPart{math: child.Content()})
			formulas = true
		default:
			return nil, !hasTagFormula(cell)
		}
	}
	switch {
	case !formulas:
		return nil, true
	case !words:
		return nil, false
	}
	return parts, true
}

// hasTagFormula: the label cell typesets math (not a word tag to flatten into a text span).
func hasTagFormula(cell *xmltree.Node) bool {
	for _, child := range cell.Elements() {
		if child.Name == "mrow" && child.Attrs["class"] == mathml.TagFormulaClass {
			return true
		}
	}
	return false
}

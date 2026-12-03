package reading

import (
	"github.com/sarielhp/relatex/internal/canonjson"
	"testing"

	"github.com/sarielhp/relatex/internal/omap"
	"github.com/sarielhp/relatex/internal/textstyle"
)

// A flush-left equation set in a smaller size (papers2/0254, fleqn equations at 9pt in a 10pt
// paper): its number is text in the style its glyphs are set in (the collector's tag_style), not the
// body's most common style. Without that evidence the body style stays the fallback.
func TestFlushLeftNumberKeepsItsGlyphStyle(t *testing.T) {
	const tag = `<math display="block" xmlns="http://www.w3.org/1998/Math/MathML"><mtext> (4)</mtext></math>`
	body := map[string]any{"font_id": int64(1), "family": "ptm", "series": "m", "shape": "n", "size_sp": int64(655360)}
	small := map[string]any{"font_id": int64(2), "family": "ptm", "series": "m", "shape": "n", "size_sp": int64(589824)}
	for name, item := range map[string]*FlowItem{
		"glyph style": {Tag: true, Formula: int64(2), TagStyle: 2, HasTagStyle: true},
		"no evidence": {Tag: true, Formula: int64(2)},
	} {
		prose := &Block{ID: "p", Type: "paragraph", Entity: int64(1), Pages: []any{int64(1)},
			Content: []*Span{{Type: "text", Text: "Body", HasText: true, Style: testStyle(body)}}}
		e := testEvidence(tagRecords(2, tag), []*Block{prose, mathBlock("f", "paragraph", int64(3), 1, "o1"), mathBlock("n", "display_math", int64(3), 2, "o2")})
		e.textStyles = testCatalog(textstyle.Catalog{1: body, 2: small})
		e.markTagFormula(item)
		e.attachFlushLeftNumbers()
		spans := e.blocks[1].Content
		number := spans[len(spans)-1]
		want := body
		if item.HasTagStyle {
			want = small
		}
		if number.Text != " (4)" || number.Style == nil || !canonjson.Equal(number.Style.record(), want) {
			t.Errorf("%s: number %+v, want style %v", name, number, want)
		}
	}
}

// An equation whose formula sets its own number (amsmath's split inside equation, papers2/0441
// "(1.2)" at 10.95pt in an 11pt paper whose abstract is \small): the number is read from the
// formula's MathML when the formula opens, before its tag glyphs arrive. When the formula closes,
// the number takes the style its glyphs named, not the most common style read so far.
func TestDisplayTagTakesItsGlyphStyleWhenTheFormulaCloses(t *testing.T) {
	small := map[string]any{"font_id": int64(1), "family": "lmr", "series": "m", "shape": "n", "size_sp": int64(655360)}
	body := map[string]any{"font_id": int64(2), "family": "lmr", "series": "m", "shape": "n", "size_sp": int64(717619)}
	e := &Evidence{
		textStyles: testCatalog(textstyle.Catalog{1: small, 2: body}),
		retention:  &MathRetention{Occurrences: []RetentionOccurrence{{ID: "m-6", Formula: int64(6), Fragments: []any{"f6"}}}},
		fragments:  omap.New[any, *MathFragment](),
		mathNodes:  []nodeKey{{int64(6), "f6", int64(1)}, {int64(6), "f6", int64(2)}},
	}
	e.fragments.Set("f6", &MathFragment{Fragment: "f6", Nodes: 2})
	tag := &Span{Type: "text", Text: " (1.2)", HasText: true, Style: testStyle(small)}
	e.pending = &pendingMath{formula: int64(6), remaining: 2, nested: map[any]int64{}, block: &Block{Pages: []any{}}, tag: tag}
	requireReadingSuccess(t, e.observeMath(&FlowItem{Formula: int64(6), Fragment: "f6", Position: int64(1)}, &FlowCandidate{}, int64(1)))
	requireReadingSuccess(t, e.observeMath(&FlowItem{Formula: int64(6), Fragment: "f6", Position: int64(2), Tag: true, TagStyle: 2, HasTagStyle: true},
		&FlowCandidate{}, int64(1)))
	if e.pending != nil || tag.Style == nil || !canonjson.Equal(tag.Style.record(), body) {
		t.Errorf("number style %v, want %v (pending %v)", tag.Style, body, e.pending)
	}
}

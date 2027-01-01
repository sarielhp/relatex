package html

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func formulaPicturePaper(nodes map[string]any, blockOrder []any, asset map[string]any) *Paper {
	raw := map[string]any{
		"schema_version": "paper-document-1.1",
		"root":           "doc",
		"block_order":    blockOrder,
		"note_order":     []any{},
		"labels":         map[string]any{},
		"assets":         map[string]any{"status": "verified", "items": map[string]any{toS(asset["sha256"]): asset}},
	}
	p := testPaper(raw, nodes)
	p.figureFile = func(*paperdoc.Span) string { return "figs/fig-1.svg" }
	return p
}

func formulaImageSpan(id, sha string, w, h int64, alt string) map[string]any {
	return map[string]any{
		"type":      "image",
		"id":        id,
		"asset":     sha,
		"source":    "rendered/" + sha + ".pdf",
		"width_sp":  w,
		"height_sp": h,
		"alt":       alt,
	}
}

func TestFormulaPicturesInAlignAndEquation(t *testing.T) {
	fig := figure("", "24")
	sha := toS(fig.asset["sha256"])
	const slot = `<mpadded depth="3.188042pt" height="11.383672pt" voffset="-3.188042pt" width="23.075302pt">` +
		`<mspace depth="0.000000pt" height="14.571714pt" width="23.075302pt"/></mpadded>`
	alignMath := `<math display="block" xmlns="http://www.w3.org/1998/Math/MathML"><mtable class="align"><mtr>` +
		`<mtd intent=":equation-label"><mtext>(1)</mtext></mtd>` +
		`<mtd columnalign="right"><mrow><mi>u</mi><mo>=</mo>` + slot + `<mo>=</mo><mi>e</mi></mrow></mtd>` +
		`<mtd columnalign="left"></mtd></mtr></mtable></math>`
	eqMath := `<math display="block" xmlns="http://www.w3.org/1998/Math/MathML"><mi>u</mi><mo>=</mo>` + slot + `<mo>=</mo><mi>e</mi></math>`
	inlineMath := `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>a</mi>` + slot + `<mi>b</mi></math>`

	w, h := int64(1578762), int64(986726) // ~24.09pt x 15.06pt (fits 23.08pt x 14.57pt slot)
	nodes := map[string]any{
		"doc": map[string]any{"id": "doc", "type": "document", "children": []any{"d-align", "d-eq", "p-inline"}},
		"d-align": map[string]any{
			"id": "d-align", "type": "display_math",
			"semantics": map[string]any{"entity": int64(10)},
			"content":   []any{map[string]any{"type": "math", "node": "m-align"}, formulaImageSpan("img-align", sha, w, h, "Gate diagram")},
		},
		"m-align": map[string]any{"id": "m-align", "type": "math", "mathml": alignMath},
		"d-eq": map[string]any{
			"id": "d-eq", "type": "display_math",
			"content": []any{
				map[string]any{"type": "math", "node": "m-eq"},
				formulaImageSpan("img-eq", sha, w, h, "Circuit gate"),
				map[string]any{"type": "text", "text": "(2)"},
			},
		},
		"m-eq": map[string]any{"id": "m-eq", "type": "math", "mathml": eqMath},
		"p-inline": map[string]any{
			"id": "p-inline", "type": "paragraph",
			"content": []any{
				map[string]any{"type": "text", "text": "See "},
				map[string]any{"type": "math", "node": "m-inline"},
				formulaImageSpan("img-inline", sha, w, h, "Inline gate"),
				map[string]any{"type": "text", "text": "."},
			},
		},
		"m-inline": map[string]any{"id": "m-inline", "type": "math", "mathml": inlineMath},
	}
	rendered := formulaPicturePaper(nodes, []any{"d-align", "d-eq", "p-inline"}, fig.asset).Render()

	for _, want := range []string{
		`id="d-align" data-block="display_math" class="display_math" data-aligned-row`,
		`#d-align{position:relative}`,
		`#m-align > :nth-child(1) > :nth-child(1) > :nth-child(1) > :nth-child(1) > :nth-child(4){anchor-name:--fp-1}`,
		`#img-align{position:absolute;position-anchor:--fp-1;align-self:anchor-center;justify-self:anchor-center;max-width:none}`,
		`#d-eq{position:relative}`,
		`#m-eq > :nth-child(3){anchor-name:--fp-2}`,
		`#img-eq{position:absolute;position-anchor:--fp-2;align-self:anchor-center;justify-self:anchor-center;max-width:none}`,
		`#p-inline{position:relative}`,
		`#m-inline > :nth-child(2){anchor-name:--fp-3}`,
		`#img-inline{position:absolute;position-anchor:--fp-3;align-self:anchor-center;justify-self:anchor-center;max-width:none}`,
		`alt="Gate diagram"`,
		`alt="Circuit gate"`,
		`alt="Inline gate"`,
		`src="figs/fig-1.svg"`,
		`data-kind="text">(2)</span>`,
		`<mtext>(1)</mtext>`,
	} {
		if !strings.Contains(rendered, want) {
			t.Errorf("rendered HTML missing %q\nCSS tail: %s", want, rendered[strings.LastIndex(rendered, "#d-align"):strings.Index(rendered, "</style>")])
		}
	}
}

func TestFormulaPicturesSiblingParagraphAndNonMatching(t *testing.T) {
	fig := figure("", "24")
	sha := toS(fig.asset["sha256"])
	const slot = `<mpadded depth="3pt" height="11pt" voffset="-3pt" width="23pt">` +
		`<mspace depth="0.000000pt" height="14pt" width="23pt"/></mpadded>`
	const rule = `<mpadded depth="0pt" height="14pt" width="23pt">` +
		`<mspace depth="0.000000pt" height="14pt" mathbackground="#000000" width="23pt"/></mpadded>`
	w, h := int64(1578762), int64(986726)
	bigW, bigH := int64(6553600), int64(6553600)

	nodes := map[string]any{
		"doc": map[string]any{"id": "doc", "type": "document", "children": []any{"p-before", "d-sib", "p-after", "d-rule"}},
		"p-before": map[string]any{
			"id": "p-before", "type": "paragraph",
			"content": []any{formulaImageSpan("img-left", sha, w, h, "Left gate")},
		},
		"d-sib": map[string]any{
			"id": "d-sib", "type": "display_math",
			"content": []any{map[string]any{"type": "math", "node": "m-sib"}},
		},
		"m-sib": map[string]any{"id": "m-sib", "type": "math", "mathml": `<math display="block" xmlns="http://www.w3.org/1998/Math/MathML">` + slot + `<mo>=</mo>` + slot + `</math>`},
		"p-after": map[string]any{
			"id": "p-after", "type": "paragraph",
			"content": []any{formulaImageSpan("img-right", sha, w, h, "Right gate")},
		},
		"d-rule": map[string]any{
			"id": "d-rule", "type": "display_math",
			"content": []any{
				map[string]any{"type": "math", "node": "m-rule"},
				formulaImageSpan("img-big", sha, bigW, bigH, "Big figure"),
			},
		},
		"m-rule": map[string]any{"id": "m-rule", "type": "math", "mathml": `<math display="block" xmlns="http://www.w3.org/1998/Math/MathML">` + rule + `</math>`},
	}
	rendered := formulaPicturePaper(nodes, []any{"p-before", "d-sib", "p-after", "d-rule"}, fig.asset).Render()

	for _, want := range []string{
		`#doc{position:relative}`,
		`#p-before{margin:0;line-height:0}`,
		`#p-after{margin:0;line-height:0}`,
		`#m-sib > :nth-child(1){anchor-name:--fp-1}`,
		`#img-left{position:absolute;position-anchor:--fp-1;align-self:anchor-center;justify-self:anchor-center;max-width:none}`,
		`#m-sib > :nth-child(3){anchor-name:--fp-2}`,
		`#img-right{position:absolute;position-anchor:--fp-2;align-self:anchor-center;justify-self:anchor-center;max-width:none}`,
	} {
		if !strings.Contains(rendered, want) {
			t.Errorf("rendered HTML missing %q\nCSS tail: %s", want, rendered[strings.LastIndex(rendered, "#d-align"):strings.Index(rendered, "</style>")])
		}
	}
	if strings.Contains(rendered, "#img-big{") || strings.Contains(rendered, "#m-rule ") {
		t.Errorf("non-matching image or colored rule must not get anchor CSS")
	}
}

// The letters that imitate a diagram in its box are not shown beside the diagram, which stands over the box (books/0007).
func TestADiagramDrawnWithCharacters(t *testing.T) {
	fig := figure("", "24")
	sha := toS(fig.asset["sha256"])
	const mark = `<mpadded depth="0pt" height="0pt" lspace="2pt" voffset="0pt" width="0pt"><mspace depth="0pt" height="0pt" width="0pt"/></mpadded>`
	const letter = `<mpadded depth="0pt" height="0pt" lspace="6pt" voffset="0pt" width="0pt"><mtext>C</mtext></mpadded>`
	box := `<mpadded depth="3pt" height="11pt" width="23pt"><mrow>` + mark + letter + mark + `</mrow></mpadded>`
	nodes := map[string]any{
		"doc":     map[string]any{"id": "doc", "type": "document", "children": []any{"d", "p-after"}},
		"d":       map[string]any{"id": "d", "type": "display_math", "content": []any{map[string]any{"type": "math", "node": "m"}}},
		"m":       map[string]any{"id": "m", "type": "math", "mathml": `<math display="block" xmlns="http://www.w3.org/1998/Math/MathML"><mi>D</mi><mo>=</mo>` + box + `</math>`},
		"p-after": map[string]any{"id": "p-after", "type": "paragraph", "content": []any{formulaImageSpan("img", sha, 1578762, 986726, "A diagram")}},
	}
	rendered := formulaPicturePaper(nodes, []any{"d", "p-after"}, fig.asset).Render()
	for _, want := range []string{
		"#m > :nth-child(3) > *{visibility:hidden}\n#m > :nth-child(3){anchor-name:--fp-1}\n#img{position:absolute;position-anchor:--fp-1;",
		"#p-after{margin:0;line-height:0}",
		"<mtext>C</mtext>",
	} {
		if !strings.Contains(rendered, want) {
			t.Errorf("rendered HTML lacks %q", want)
		}
	}
	if strings.Contains(rendered, "data-picture-box") {
		t.Error("the mark of the box is left in the page")
	}
}

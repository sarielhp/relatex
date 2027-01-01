package html

import (
	"strings"
	"testing"
)

const testColWidth = int64(22609920)

func TestAlgorithmFloatRulesSpanBlock(t *testing.T) {
	nodes := map[string]any{
		"r": map[string]any{"id": "r", "type": "document", "children": []any{"f"}},
		"f": map[string]any{
			"id": "f", "type": "figure_float",
			"semantics": map[string]any{"kind": "float", "category": "algorithm", "width_sp": testColWidth},
			"children":  []any{"top", "cap", "l1", "l2"},
		},
		"top": programParagraph("top", []any{map[string]any{"indent_sp": int64(0)}},
			programRuleSpan(testColWidth, 52429, 0)),
		"cap": map[string]any{"id": "cap", "type": "float_caption", "children": []any{"cap-p"}},
		"cap-p": map[string]any{
			"id": "cap-p", "type": "paragraph",
			"content": []any{
				programTextSpan("Algorithm 1"), programTextSpan(" A short one"),
				programRuleSpan(testColWidth, 26214, 0),
			},
		},
		"l1": programParagraph("l1", []any{map[string]any{"indent_sp": int64(testEm)}}, programTextSpan("1: for i")),
		"l2": programParagraph("l2", []any{map[string]any{"indent_sp": int64(testEm)}},
			programTextSpan("2: end for"), programTextSpan(" "), programRuleSpan(testColWidth, 26214, 0)),
	}
	paper := testPaper(map[string]any{"root": "r", "main_block_order": []any{"top", "cap-p", "l1", "l2"}}, nodes)
	paper.base = testEm
	html := paper.RenderNode("f")

	wantParts(t, html,
		`<figure id="f" data-structure="figure_float" class="figure_float" style="margin:0" data-ruled aria-label="Algorithm 1">`,
		`id="top"`, `data-across-rule="only"`, `border-top:1.062686px solid currentColor`, `data-frame-hidden`,
		`id="cap-p"`, `data-across-rule="bottom"`, `border-bottom:0.531333px solid currentColor`, `data-frame-hidden`,
		`id="l2"`, `data-across-rule="bottom"`, `border-bottom:0.531333px solid currentColor`, `data-frame-hidden`,
	)
	if strings.Count(html, `data-frame-hidden`) != 3 {
		t.Fatalf("expected 3 hidden rules, got %d in %s", strings.Count(html, `data-frame-hidden`), html)
	}
	if strings.Contains(html, `data-program-across`) {
		t.Fatalf("column-width bottom rule should not use data-program-across: %s", html)
	}
}

func TestTwoColumnAndDeltaColumnWidthRules(t *testing.T) {
	const textW, colSep = int64(33180549), int64(1572864)
	const colW = (textW - colSep) / 2 // 15803842, matching papers/0097
	nodes := map[string]any{
		"r": map[string]any{"id": "r", "type": "document", "children": []any{"p1", "p2"}},
		"p1": programParagraph("p1", []any{map[string]any{"indent_sp": int64(0)}},
			programTextSpan(" "), programRuleSpan(colW, 52429, 0)),
		"p2": programParagraph("p2", []any{map[string]any{"indent_sp": int64(testEm)}},
			programTextSpan("end"), programRuleSpan(colW, 26214, 0)),
	}
	doc := map[string]any{
		"root":             "r",
		"main_block_order": []any{"p1", "p2"},
		"page_geometry": map[string]any{
			"text_width_sp":   textW,
			"column_width_sp": textW,
			"column_sep_sp":   colSep,
			"two_column":      false,
			"deltas":          []any{map[string]any{"page": int64(1), "two_column": true}},
		},
	}
	paper := testPaper(doc, nodes)
	paper.base = testEm
	html := paper.RenderNode("r")

	wantParts(t, html,
		`id="p1"`, `data-across-rule="only"`, `border-top:1.062686px solid currentColor`,
		`id="p2"`, `data-across-rule="bottom"`, `border-bottom:0.531333px solid currentColor`,
	)
}

func TestUntitledAndAlgorithm2eCaptionBreakRules(t *testing.T) {
	br := map[string]any{"type": "text", "text": " ", "line_break": true}
	nodes := map[string]any{
		"r": map[string]any{"id": "r", "type": "document", "children": []any{"f1", "f2"}},
		"f1": map[string]any{
			"id": "f1", "type": "figure_float",
			"semantics": map[string]any{"kind": "float", "category": "algocf", "width_sp": testColWidth},
			"children":  []any{"u-top", "u-end"},
		},
		// Untitled algorithm2e emits two consecutive column-width rules in its top paragraph.
		"u-top": programParagraph("u-top", []any{map[string]any{"indent_sp": int64(0)}},
			programTextSpan(" "), programRuleSpan(testColWidth, 52429, 0), programRuleSpan(testColWidth, 52429, 0)),
		"u-end": programParagraph("u-end", []any{map[string]any{"indent_sp": int64(testEm)}},
			programTextSpan("1 end"), programRuleSpan(testColWidth, 52429, 0)),
		// float.sty ruled float without program_lines, with algorithm2e-style trailing <br> in caption.
		"f2": map[string]any{
			"id": "f2", "type": "figure_float",
			"semantics": map[string]any{"kind": "float", "category": "myprog", "width_sp": testColWidth},
			"children":  []any{"m-top", "m-cap", "m-body"},
		},
		"m-top": map[string]any{"id": "m-top", "type": "paragraph", "content": []any{programRuleSpan(testColWidth, 52429, 0)}},
		"m-cap": map[string]any{"id": "m-cap", "type": "float_caption", "children": []any{"m-cap-p"}},
		"m-cap-p": map[string]any{
			"id": "m-cap-p", "type": "paragraph",
			"content": []any{programTextSpan("Program 1: Title"), programRuleSpan(testColWidth, 26214, 0), br},
		},
		"m-body": map[string]any{
			"id": "m-body", "type": "paragraph",
			"content": []any{programTextSpan("Body line."), programRuleSpan(testColWidth, 26214, 0)},
		},
	}
	paper := testPaper(map[string]any{"root": "r", "main_block_order": []any{"u-top", "u-end", "m-top", "m-cap-p", "m-body"}}, nodes)
	paper.base = testEm
	html := paper.RenderNode("r")

	wantParts(t, html,
		`id="f1"`, `data-ruled`,
		`id="u-top"`, `data-across-rule="only"`, `data-frame-hidden`, `data-frame-hidden`,
		`id="u-end"`, `data-across-rule="bottom"`, `data-frame-hidden`,
		`id="f2"`, `data-ruled`,
		`id="m-top"`, `data-across-rule="only"`, `data-frame-hidden`,
		`id="m-cap-p"`, `data-across-rule="bottom"`, `data-frame-hidden`,
		`id="m-body"`, `data-across-rule="bottom"`, `data-frame-hidden`,
	)
}

func TestNonColumnAndProseRulesKeepSize(t *testing.T) {
	const fixed3cm = int64(5594039)
	const footnoteW = testColWidth * 4 / 10
	fillRule := map[string]any{
		"type": "rule", "width_sp": testColWidth, "height_sp": int64(12 * 65536), "depth_sp": int64(0),
		"color": "#eeeeee", "margin_left_sp": int64(0), "margin_right_sp": -testColWidth,
	}
	nodes := map[string]any{
		"r": map[string]any{"id": "r", "type": "document", "children": []any{"prose-hrule", "prose-fixed", "f"}},
		// Plain prose rule of full column width (\hrule / \rule{\linewidth}) keeps its size.
		"prose-hrule": map[string]any{"id": "prose-hrule", "type": "paragraph", "content": []any{programRuleSpan(testColWidth, 26214, 0)}},
		"prose-fixed": map[string]any{
			"id": "prose-fixed", "type": "paragraph",
			"content": []any{programTextSpan("a "), programRuleSpan(fixed3cm, 26214, 0), programTextSpan(" b")},
		},
		// Inside a float: fixed 3cm rule, 40% footnote-width rule, and tall fill box must all stay untouched.
		"f": map[string]any{
			"id": "f", "type": "figure_float",
			"semantics": map[string]any{"kind": "float", "category": "algorithm", "width_sp": testColWidth},
			"children":  []any{"f-fixed", "f-foot", "f-fill"},
		},
		"f-fixed": programParagraph("f-fixed", []any{map[string]any{"indent_sp": int64(0)}},
			programTextSpan("x"), programRuleSpan(fixed3cm, 26214, 0)),
		"f-foot": map[string]any{"id": "f-foot", "type": "paragraph", "content": []any{programRuleSpan(footnoteW, 26214, 0)}},
		"f-fill": map[string]any{"id": "f-fill", "type": "paragraph", "content": []any{fillRule, programTextSpan("shaded")}},
	}
	doc := map[string]any{
		"root":             "r",
		"main_block_order": []any{"prose-hrule", "prose-fixed", "f-fixed", "f-foot", "f-fill"},
		"page_geometry":    map[string]any{"text_width_sp": testColWidth, "column_width_sp": testColWidth},
	}
	paper := testPaper(doc, nodes)
	paper.base = testEm
	html := paper.RenderNode("r")

	if strings.Contains(html, `data-across-rule`) || strings.Contains(html, `data-ruled`) || strings.Contains(html, `data-frame-hidden`) {
		t.Fatalf("non-column or prose rules were unexpectedly promoted: %s", html)
	}
}

func TestARuleAsWideAsTheColumnBehindWordsHasALineOfItsOwn(t *testing.T) {
	paper := testPaper(map[string]any{"page_geometry": map[string]any{"text_width_sp": testColWidth, "column_width_sp": testColWidth}}, map[string]any{
		"p": map[string]any{"id": "p", "type": "paragraph", "content": []any{programTextSpan("Key words: waves."), programRuleSpan(testColWidth*15/16, 26214, 0)}},
	})
	paper.base = testEm
	if html := paper.RenderNode("p"); !strings.Contains(html, `data-across-rule="bottom"`) {
		t.Error(html)
	}
}

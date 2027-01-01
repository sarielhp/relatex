package html

import (
	"strings"
	"testing"
)

// A formula in a heading is part of its contents entry: "5. Spectral α(C) for ..." keeps the
// formula's characters (papers/0208's contents and EPUB navigation lost them).
func TestContentsEntryKeepsAHeadingsFormula(t *testing.T) {
	heading := map[string]any{"type": "heading", "semantics": map[string]any{"counter": "section"}, "content": []any{
		map[string]any{"type": "text", "text": "5. Spectral "},
		map[string]any{"type": "math", "node": "m"},
		map[string]any{"type": "text", "text": " for hypercones"}}}
	math := map[string]any{"type": "math", "children": []any{}, "mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML"><mrow><mi>α</mi><mo>(</mo><mi>C</mi><mo>)</mo></mrow></math>`}
	paper := testPaper(map[string]any{"main_block_order": []any{"h1"}}, map[string]any{"h1": heading, "m": math})
	got := paper.contents()
	if !strings.Contains(got, `<a href="#h1">5. Spectral α(C) for hypercones</a>`) {
		t.Errorf("contents %s", got)
	}
}

// A contents entry whose heading shows no text gets a name; an entry with text needs none.
func TestContentsEntryWithoutTextIsNamed(t *testing.T) {
	nodes := map[string]any{"h1": headingNode(" ", "section"), "h2": headingNode("2 Next", "section")}
	paper := testPaper(map[string]any{"main_block_order": []any{"h1", "h2"}}, nodes)
	got := paper.contents()
	if !strings.Contains(got, `<a href="#h1" aria-label="Heading"> </a>`) || !strings.Contains(got, `<a href="#h2">2 Next</a>`) {
		t.Errorf("contents %s", got)
	}
}

// Math italic letters in headings flatten to plain ASCII letters and scripts render as sub/sup in TOC entries.
func TestContentsEntryUsesCleanAltTextForMath(t *testing.T) {
	heading := map[string]any{"type": "heading", "semantics": map[string]any{"counter": "section"}, "content": []any{
		map[string]any{"type": "text", "text": "1.3. The "},
		map[string]any{"type": "math", "node": "mk"},
		map[string]any{"type": "text", "text": "-enclosing disk in "},
		map[string]any{"type": "math", "node": "mlp"}}}
	mathK := map[string]any{"type": "math", "children": []any{}, "mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>𝑘</mi></math>`}
	mathLP := map[string]any{"type": "math", "children": []any{}, "mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML"><msup><mi>𝐿</mi><mi>𝑝</mi></msup></math>`}
	paper := testPaper(map[string]any{"main_block_order": []any{"h1"}}, map[string]any{"h1": heading, "mk": mathK, "mlp": mathLP})
	got := paper.contents()
	if !strings.Contains(got, `<a href="#h1">1.3. The k-enclosing disk in L<sup>p</sup></a>`) {
		t.Errorf("contents %s", got)
	}
	if strings.ContainsRune(got, '𝑘') {
		t.Errorf("raw math italic k leaked into contents: %s", got)
	}
}

// Subscripts and superscripts in section, subsection and numbered run-in headings render as <sub>/<sup>
// in <nav id="contents">, while fractions and roots stay linear and headingText keeps plain AltText.
func TestContentsRendersScriptsAsSubAndSup(t *testing.T) {
	mathNode := func(body string) map[string]any {
		return map[string]any{"type": "math", "children": []any{}, "mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML">` + body + `</math>`}
	}
	h1 := map[string]any{"type": "heading", "semantics": map[string]any{"counter": "section"}, "content": []any{
		map[string]any{"type": "text", "text": "1 Generator of "},
		map[string]any{"type": "math", "node": "mpi"},
		map[string]any{"type": "text", "text": " and "},
		map[string]any{"type": "math", "node": "mH"}}}
	h2 := map[string]any{"type": "heading", "semantics": map[string]any{"counter": "subsection"}, "content": []any{
		map[string]any{"type": "text", "text": "1.1 From "},
		map[string]any{"type": "math", "node": "mR3"},
		map[string]any{"type": "text", "text": " to "},
		map[string]any{"type": "math", "node": "mRP3"}}}
	h3 := map[string]any{"type": "heading", "semantics": map[string]any{"counter": "section"}, "content": []any{
		map[string]any{"type": "text", "text": "2 The case "},
		map[string]any{"type": "math", "node": "mfrac"},
		map[string]any{"type": "text", "text": " and "},
		map[string]any{"type": "math", "node": "msqrt"}}}
	runin := map[string]any{"type": "paragraph",
		"semantics": map[string]any{"counter": "subsubsection", "kind": "heading", "runin": true, "title_spans": int64(3), "printed_number": "2.1.1"},
		"content": []any{
			map[string]any{"type": "text", "text": "2.1.1. On "},
			map[string]any{"type": "math", "node": "mR3"},
			map[string]any{"type": "text", "text": "."},
			map[string]any{"type": "text", "text": " Body."}}}
	nodes := map[string]any{
		"h1": h1, "h2": h2, "h3": h3, "r1": runin,
		"mpi":   mathNode(`<msub><mi>𝜋</mi><mn>1</mn></msub><mo>(</mo><mi>𝐿</mi><mo>(</mo><mi>𝑝</mi><mo>,</mo><mi>𝑞</mi><mo>)</mo><mo>)</mo>`),
		"mH":    mathNode(`<msub><mi>𝐻</mi><mn>1</mn></msub><mo>(</mo><mi>𝐿</mi><mo>(</mo><mi>𝑝</mi><mo>,</mo><mi>𝑞</mi><mo>)</mo><mo>)</mo>`),
		"mR3":   mathNode(`<msup><mi>ℝ</mi><mn>3</mn></msup>`),
		"mRP3":  mathNode("<msup><mrow><mi>ℝ</mi><mo>\u2062</mo><mi>ℙ</mi></mrow><mn>3</mn></msup>"),
		"mfrac": mathNode(`<mi>𝛼</mi><mo>≥</mo><mfrac><mn>1</mn><mn>2</mn></mfrac>`),
		"msqrt": mathNode(`<msqrt><mi>𝑛</mi></msqrt>`),
	}
	paper := testPaper(map[string]any{"main_block_order": []any{"h1", "h2", "h3", "r1"}}, nodes)
	got := paper.contents()
	for _, want := range []string{
		`<a href="#h1">1 Generator of π<sub>1</sub>(L(p, q)) and H<sub>1</sub>(L(p, q))</a>`,
		`<a href="#h2">1.1 From ℝ<sup>3</sup> to ℝℙ<sup>3</sup></a>`,
		`<a href="#h3">2 The case α ≥ 1/2 and √(n)</a>`,
		`<a href="#r1">2.1.1. On ℝ<sup>3</sup></a>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("contents missing %s\ngot: %s", want, got)
		}
	}
	if _, _, _, texts := paper.headingEntries(); texts[0] != "1 Generator of π_1(L(p, q)) and H_1(L(p, q))" || texts[1] != "1.1 From ℝ^3 to ℝℙ^3" {
		t.Errorf("headingEntries plain texts changed: %v", texts)
	}
}

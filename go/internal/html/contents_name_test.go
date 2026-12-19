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

// Math italic letters in headings flatten to plain ASCII letters and scripts stay intact in TOC entries.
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
	if !strings.Contains(got, `<a href="#h1">1.3. The k-enclosing disk in L^p</a>`) {
		t.Errorf("contents %s", got)
	}
	if strings.ContainsRune(got, '𝑘') {
		t.Errorf("raw math italic k leaked into contents: %s", got)
	}
}

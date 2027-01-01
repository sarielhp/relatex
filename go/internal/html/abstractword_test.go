package html

import (
	"strings"
	"testing"
)

func abstractPaper(above, first []any) *Paper {
	paragraph := func(id string, content []any) map[string]any {
		return map[string]any{"id": id, "type": "paragraph", "content": content}
	}
	nodes := map[string]any{
		"root":  map[string]any{"id": "root", "type": "document", "children": []any{"above", "first", "s1"}},
		"s1":    map[string]any{"id": "s1", "type": "section", "children": []any{"h1"}},
		"h1":    map[string]any{"id": "h1", "type": "heading", "content": []any{map[string]any{"type": "text", "text": "Start"}}},
		"above": paragraph("above", above), "first": paragraph("first", first),
	}
	return testPaper(map[string]any{"root": "root", "main_block_order": []any{"above", "first", "h1"},
		"frontmatter": map[string]any{"title": "", "abstract_blocks": []any{"first"}}}, nodes)
}

func fontText(font int64, value string) any {
	return map[string]any{"type": "text", "text": value, "style": map[string]any{"source": "nfss-font-id", "font_id": font, "font_name": "ec-lmr10", "size_sp": int64(655360), "generic": "serif", "family": "lmr", "series": "m", "shape": "n", "encoding": "T1"}}
}

// The word over the abstract is a heading of the sections' rank on its own paragraph, whose element stays, and is not in
// the contents.
func TestTheWordOverTheAbstractIsAHeading(t *testing.T) {
	paper := abstractPaper([]any{fontText(1, "Abstract")}, []any{fontText(2, "We count.")})
	page := paper.RenderNode("root")
	if !strings.Contains(page, `<p id="above" data-block="paragraph" class="paragraph" role="heading" aria-level="2">`) {
		t.Errorf("the word is no heading: %s", page)
	}
	if strings.Count(page, `role="heading"`) != 1 {
		t.Errorf("one heading: %s", page)
	}
	if contents := paper.contents(); strings.Contains(contents, "Abstract") || !strings.Contains(contents, "Start") {
		t.Errorf("contents: %s", contents)
	}
}

// A word run in is a run-in title of the abstract's first paragraph.
func TestTheWordRunIntoTheAbstractIsAHeading(t *testing.T) {
	page := abstractPaper([]any{fontText(2, "Ann")}, []any{fontText(1, "Abstract"), fontText(2, "—We count.")}).RenderNode("root")
	open := `<p id="first" data-block="paragraph" class="paragraph"><span class="runin-heading" role="heading" aria-level="2">`
	if !strings.Contains(page, open) || strings.Count(page, `role="heading"`) != 1 {
		t.Errorf("run-in word: %s", page)
	}
}

// A class that prints no word gets none.
func TestAnAbstractWithoutAWordGetsNoHeading(t *testing.T) {
	page := abstractPaper([]any{fontText(2, "Ann")}, []any{fontText(2, "We count.")}).RenderNode("root")
	if strings.Contains(page, `role="heading"`) {
		t.Errorf("a heading nobody printed: %s", page)
	}
}

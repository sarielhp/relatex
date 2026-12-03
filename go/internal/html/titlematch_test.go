package html

import (
	"strings"
	"testing"
)

// titlePaper is a document with a front matter title and one paragraph that shows it.
func titlePaper(title, paragraph string) *Paper {
	nodes := map[string]any{
		"root": map[string]any{"id": "root", "type": "document", "children": []any{"t"}},
		"t": map[string]any{"id": "t", "type": "paragraph",
			"content": []any{map[string]any{"type": "text", "text": paragraph}}},
	}
	document := map[string]any{"root": "root", "nodes": nodes, "frontmatter": map[string]any{"title": title},
		"main_block_order": []any{"t"}}
	return testPaper(document, nil)
}

// A title the class typesets in upper case (amsart's \uppercasenonmath) is still the page's h1,
// and the heading keeps the paragraph's own text, not the front matter's.
func TestTitleBlockMatchesIgnoringCase(t *testing.T) {
	paper := titlePaper("Anisotropic 2D FUP and quantum open baker’s map",
		" ANISOTROPIC 2D FUP AND QUANTUM OPEN BAKER’S MAP")
	if got := paper.titleBlock(); got != "t" {
		t.Fatalf("title block %q, want t", got)
	}
	page := paper.RenderNode("root")
	if !strings.Contains(page, `<h1 id="t" data-block="paragraph" class="paragraph title">`) ||
		!strings.Contains(page, "ANISOTROPIC 2D FUP AND QUANTUM OPEN BAKER’S MAP") {
		t.Errorf("title heading: %s", page)
	}
}

// A paragraph that only begins with the title is not the title.
func TestTitleBlockRequiresTheWholeTitle(t *testing.T) {
	paper := titlePaper("Anisotropic 2D FUP and quantum open baker’s map", "ANISOTROPIC 2D FUP")
	if got := paper.titleBlock(); got != "" {
		t.Fatalf("title block %q, want none", got)
	}
}

func TestSplitTitleLinesHaveTheTitleAlignment(t *testing.T) {
	nodes := map[string]any{
		"first":  map[string]any{"id": "first", "type": "paragraph", "align": "center", "content": []any{map[string]any{"type": "text", "text": "A longer first line"}}},
		"last":   map[string]any{"id": "last", "type": "paragraph", "content": []any{map[string]any{"type": "text", "text": "Short last line"}}},
		"author": map[string]any{"id": "author", "type": "paragraph", "content": []any{map[string]any{"type": "text", "text": "A. Author"}}},
	}
	paper := testPaper(map[string]any{"main_block_order": []any{"first", "last", "author"},
		"frontmatter": map[string]any{"title": "A longer first line Short last line"}}, nodes)
	for _, id := range []string{"first", "last"} {
		if got := paper.RenderNode(id); !strings.Contains(got, `class="paragraph title-line"`) {
			t.Errorf("%s should be styled as one of the title lines: %s", id, got)
		}
	}
	if got := paper.RenderNode("author"); strings.Contains(got, "title-line") {
		t.Errorf("author was styled as title: %s", got)
	}
	if !strings.Contains(pageStyle, `.title-line:not([data-align]) { text-align: center; }`) {
		t.Error("title lines without recorded alignment should be centered")
	}
}

func TestSplitTitleKeepsMarksWithinTheTitle(t *testing.T) {
	nodes := map[string]any{
		"first": map[string]any{"id": "first", "type": "paragraph", "content": []any{map[string]any{"type": "text", "text": "C*"}}},
		"last":  map[string]any{"id": "last", "type": "paragraph", "content": []any{map[string]any{"type": "text", "text": "algebras †"}}},
	}
	paper := testPaper(map[string]any{"main_block_order": []any{"first", "last"},
		"frontmatter": map[string]any{"title": "C* algebras"}}, nodes)
	for _, id := range []string{"first", "last"} {
		if got := paper.RenderNode(id); !strings.Contains(got, `class="paragraph title-line"`) {
			t.Errorf("%s should be centered as a title line: %s", id, got)
		}
	}
}

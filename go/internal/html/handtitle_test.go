package html

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func handTitlePaper(lines ...string) *Paper {
	paragraph := func(id, text string) map[string]any {
		return map[string]any{"id": id, "type": "paragraph", "align": "center", "content": []any{map[string]any{"type": "text", "text": text}}}
	}
	nodes, order, named := map[string]any{}, []any{}, []any{}
	for index, text := range lines {
		id := string(rune('s' + index))
		nodes[id] = paragraph(id, text)
		order, named = append(order, id), append(named, id)
	}
	nodes["a"], order = paragraph("a", "Ada Lovelace"), append(order, "a")
	nodes["root"] = map[string]any{"id": "root", "type": "document", "children": order}
	return testPaper(map[string]any{"root": "root", "main_block_order": order, "frontmatter": map[string]any{
		"title": strings.Join(lines, " "), "title_blocks": named, "title_inferred": true}}, nodes)
}

// A title set by hand is the page's h1 and keeps the look of its paragraph: none of the classes of a typed title.
func TestATitleSetByHandIsTheHeading(t *testing.T) {
	paper := handTitlePaper("Paths under catastrophes")
	page := paper.RenderNode("root")
	if strings.Count(page, "<h1") != 1 || !strings.Contains(page, `<h1 id="s" data-block="paragraph" class="paragraph hand-title" data-align="center">`) {
		t.Errorf("page %s", page)
	}
	if !strings.Contains(page, `<p id="a" data-block="paragraph" class="paragraph" data-align="center">`) {
		t.Errorf("the author's line changed: %s", page)
	}
	if css := paper.handTitleCSS(); !strings.Contains(css, "font: inherit") {
		t.Errorf("style %q", css)
	}
}

// The lines of a title set by hand are blocks in one heading.
func TestTheLinesOfATitleSetByHandAreOneHeading(t *testing.T) {
	page := handTitlePaper("Paths under", "catastrophes").RenderNode("root")
	heading := page[strings.Index(page, "<h1"):strings.Index(page, "</h1>")]
	if strings.Count(page, "<h1") != 1 || strings.Count(heading, `class="paragraph hand-title"`) != 2 || strings.Count(page, `id="t"`) != 1 {
		t.Errorf("page %s", page)
	}
}

// A rule printed under a title of several lines stands behind the heading, not in it.
func TestTheRuleUnderATitleSetByHandStandsBehindIt(t *testing.T) {
	paper := handTitlePaper("Paths under", "catastrophes")
	paper.node("t").RuleAfter = &paperdoc.RuleAfter{Width: 1, ThicknessPt: 1, Align: "center"}
	if page := paper.RenderNode("root"); !strings.Contains(page, `</h1><hr role="presentation"`) {
		t.Errorf("page %s", page)
	}
}

func TestATypedTitleHasNoStyleOfAHandSetOne(t *testing.T) {
	if css := titlePaper("Paths", "Paths").handTitleCSS(); css != "" {
		t.Errorf("style %q", css)
	}
}

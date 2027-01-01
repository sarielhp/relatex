package html

import (
	"strconv"
	"strings"
	"testing"
)

// A run-in heading's title is a span with role heading one level below its section's heading,
// inside its paragraph; a paragraph whose title is all of it closes the span at its end.
func TestRuninTitleIsAHeadingInItsParagraph(t *testing.T) {
	text := func(values ...string) []any {
		spans := []any{}
		for _, value := range values {
			spans = append(spans, map[string]any{"type": "text", "text": value})
		}
		return spans
	}
	runin := func(count int64) map[string]any {
		return map[string]any{"kind": "heading", "counter": "paragraph", "level": int64(4), "runin": true, "title_spans": count}
	}
	nodes := map[string]any{
		"root":  map[string]any{"id": "root", "type": "document", "children": []any{"s1"}},
		"s1":    map[string]any{"id": "s1", "type": "section", "children": []any{"h1", "p1", "p2", "p3"}},
		"h1":    map[string]any{"id": "h1", "type": "heading", "content": text("1 Intro")},
		"p1":    map[string]any{"id": "p1", "type": "paragraph", "content": text("Setup.", " We start."), "semantics": runin(1)},
		"p2":    map[string]any{"id": "p2", "type": "paragraph", "content": text("Alone."), "semantics": runin(1)},
		"p3":    map[string]any{"id": "p3", "type": "paragraph", "content": text("Plain."), "semantics": runin(2)},
		"after": map[string]any{"id": "after", "type": "paragraph", "content": text("Body")},
	}
	paper := testPaper(map[string]any{"root": "root", "main_block_order": []any{"h1", "p1", "p2", "p3"}}, nodes)
	page := paper.RenderNode("root")
	open := `<span class="runin-heading" role="heading" aria-level="3">`
	if !strings.Contains(page, `<p id="p1" data-block="paragraph" class="paragraph">`+open) {
		t.Errorf("run-in title: %s", page)
	}
	if strings.Count(page, open) != 2 || strings.Count(page, "</span></span>") != 2 {
		t.Errorf("titles and their ends: %s", page)
	}
	if strings.Contains(paper.RenderNode("p3"), "runin-heading") {
		t.Errorf("a title of more spans than the paragraph has is no title")
	}
}

// amsart's 2.1, 2.1.1 and a \paragraph open paragraphs of one section, and stand under each other as LaTeX ranks them.
func TestRuninTitlesNestByTheirRank(t *testing.T) {
	children, nodes := []any{"h"}, map[string]any{"h": map[string]any{"id": "h", "type": "heading", "content": []any{map[string]any{"type": "text", "text": "2 Theory"}}}}
	for index, rank := range []int64{2, 3, 4, 3, 2, 4} {
		id := "p" + strconv.Itoa(index)
		children = append(children, id)
		nodes[id] = map[string]any{"id": id, "type": "paragraph", "content": []any{map[string]any{"type": "text", "text": "Title."}, map[string]any{"type": "text", "text": " Text."}},
			"semantics": map[string]any{"kind": "heading", "level": rank, "runin": true, "title_spans": int64(1)}}
	}
	nodes["root"] = map[string]any{"id": "root", "type": "document", "children": []any{"s"}}
	nodes["s"] = map[string]any{"id": "s", "type": "section", "children": children}
	page := testPaper(map[string]any{"root": "root", "main_block_order": children}, nodes).RenderNode("root")
	got := ""
	for _, part := range strings.Split(page, `aria-level="`)[1:] {
		got += part[:1]
	}
	if got != "345434" {
		t.Errorf("levels %s, want 345434", got)
	}
}

func TestRuninHeadingDoesNotCrossNestWithJoinRun(t *testing.T) {
	mathNode := map[string]any{"id": "m1", "type": "math", "mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>k</mi></math>`}
	runin := func(count int64) map[string]any {
		return map[string]any{"kind": "heading", "counter": "paragraph", "level": int64(4), "runin": true, "title_spans": count}
	}
	nodes := map[string]any{
		"root": map[string]any{"id": "root", "type": "document", "children": []any{"s1"}},
		"s1":   map[string]any{"id": "s1", "type": "section", "children": []any{"h1", "p1", "p2"}},
		"h1":   map[string]any{"id": "h1", "type": "heading", "content": []any{map[string]any{"type": "text", "text": "1 Intro"}}},
		"m1":   mathNode,
		"p1": map[string]any{
			"id": "p1", "type": "paragraph", "semantics": runin(2),
			"content": []any{
				map[string]any{"type": "text", "text": "Case "},
				map[string]any{"type": "math", "node": "m1"},
				map[string]any{"type": "text", "text": ". Body follows."},
			},
		},
		"p2": map[string]any{
			"id": "p2", "type": "paragraph", "semantics": runin(2),
			"content": []any{
				map[string]any{"type": "text", "text": "Case ("},
				map[string]any{"type": "math", "node": "m1"},
				map[string]any{"type": "text", "text": ") body."},
			},
		},
	}
	paper := testPaper(map[string]any{"root": "root", "main_block_order": []any{"h1", "p1", "p2"}}, nodes)
	p1 := paper.RenderNode("p1")
	if strings.Contains(p1, "data-join") {
		t.Errorf("p1 should not open data-join across run-in boundary: %s", p1)
	}
	if !strings.Contains(p1, `</span><span data-kind="text">. Body follows.</span>`) {
		t.Errorf("p1 did not close run-in heading before period: %s", p1)
	}
	p2 := paper.RenderNode("p2")
	if !strings.Contains(p2, `</span></span><span data-kind="text">) body.</span>`) {
		t.Errorf("p2 did not close data-join before run-in heading end: %s", p2)
	}
}

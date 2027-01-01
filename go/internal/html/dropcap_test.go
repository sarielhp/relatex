package html

import (
	"strings"
	"testing"
)

const dropCapBody = " tracking is a task of many parts, and this text about it is long enough to fill several lines of the narrow column of the page."

func dropCapSpan(text string, sizeSP int64, source, series, shape string) any {
	return map[string]any{
		"type": "text", "text": text,
		"style": map[string]any{
			"source": source, "font_id": int64(1), "font_name": "ptmr8t", "size_sp": sizeSP,
			"generic": "serif", "family": "ptm", "series": series, "shape": shape, "encoding": "T1",
		},
	}
}

func dropCapPaper(paragraphs ...map[string]any) *Paper {
	nodes := map[string]any{
		"root": map[string]any{"id": "root", "type": "document", "children": []any{"s1"}},
		"h1":   map[string]any{"id": "h1", "type": "heading", "content": []any{dropCapSpan("1 Intro", 655360, "nfss-font-id", "b", "n")}},
	}
	children, order := []any{"h1"}, []any{"h1"}
	for _, para := range paragraphs {
		id := para["id"].(string)
		nodes[id] = para
		children, order = append(children, id), append(order, id)
	}
	nodes["s1"] = map[string]any{"id": "s1", "type": "section", "children": children}
	doc := map[string]any{"root": "root", "main_block_order": order, "block_order": order, "nodes": nodes}
	paper := testPaper(doc, nodes)
	paper.base = 655360
	return paper
}

func TestDropCapFloatedAndJoinsSyntheticSpace(t *testing.T) {
	p1 := map[string]any{"id": "p1", "type": "paragraph", "content": []any{
		dropCapSpan("M", 1874560, "unobserved-tex-font-id", "b", "n"),
		dropCapSpan(" ULTI-OBJECT"+dropCapBody, 655360, "nfss-font-id", "m", "n"),
	}}
	p2 := map[string]any{"id": "p2", "type": "paragraph", "content": []any{
		dropCapSpan("D", 1827648, "unobserved-tex-font-id", "m", "n"),
		dropCapSpan(" ue", 655360, "nfss-font-id", "m", "sc"),
		dropCapSpan(" to the growth of networks"+dropCapBody, 655360, "nfss-font-id", "m", "n"),
	}}
	page := dropCapPaper(p1, p2).Render()
	if !strings.Contains(page, `[data-drop-cap]::before { content: attr(data-initial); content: attr(data-initial) / ""; float: left;`) || strings.Count(page, `data-drop-cap="2"`) != 2 {
		t.Fatalf("missing drop-cap CSS or marks:\n%s", page)
	}
	if !strings.Contains(page, `data-kind="text"><span hidden="hidden" aria-hidden="true"> </span>ULTI-OBJECT`) ||
		!strings.Contains(page, `data-kind="text"><span hidden="hidden" aria-hidden="true"> </span>ue</span>`) {
		t.Errorf("synthetic separator space not hidden:\n%s", page)
	}
}

func TestDropCapLettrineTwoAndThreeLines(t *testing.T) {
	p2 := map[string]any{"id": "p2", "type": "paragraph", "content": []any{
		dropCapSpan("D", 1726017, "nfss-font-id", "m", "n"),
		dropCapSpan("ue to", 655360, "nfss-font-id", "m", "sc"),
		dropCapSpan(" the growth of networks"+dropCapBody, 655360, "nfss-font-id", "m", "n"),
	}}
	p3 := map[string]any{"id": "p3", "type": "paragraph", "content": []any{
		dropCapSpan("T", 2796070, "nfss-font-id", "m", "n"),
		dropCapSpan("his three-line", 655360, "nfss-font-id", "m", "sc"),
		dropCapSpan(" dropped initial over three lines"+dropCapBody, 655360, "nfss-font-id", "m", "n"),
	}}
	page := dropCapPaper(p2, p3).Render()
	if !strings.Contains(page, `data-drop-cap="2"`) || !strings.Contains(page, `data-drop-cap="3"`) || strings.Contains(page, `hidden="hidden"`) {
		t.Fatalf("lettrine 2/3-line rendering unexpected:\n%s", page)
	}
}

func TestNonDropCapAndSingleLetterWord(t *testing.T) {
	nonCaps := []map[string]any{
		{"id": "p1", "type": "paragraph", "content": []any{dropCapSpan("A", 1630536, "nfss-font-id", "b", "n"), dropCapSpan(" big capital in a title.", 655360, "nfss-font-id", "b", "n")}},
		{"id": "p2", "type": "paragraph", "align": "center", "content": []any{dropCapSpan("A", 1874560, "nfss-font-id", "b", "n"), dropCapSpan(" centered"+dropCapBody, 655360, "nfss-font-id", "m", "n")}},
		{"id": "p3", "type": "paragraph", "content": []any{dropCapSpan("T", 2400000, "nfss-font-id", "b", "n"), dropCapSpan("itle"+dropCapBody, 943718, "nfss-font-id", "b", "n")}},
		{"id": "p4", "type": "paragraph", "content": []any{dropCapSpan("A", 1630536, "nfss-font-id", "m", "n"), dropCapSpan(" regular big letter"+dropCapBody, 655360, "nfss-font-id", "m", "n")}},
	}
	if page := dropCapPaper(nonCaps...).Render(); strings.Contains(page, "data-drop-cap") {
		t.Errorf("non-drop-cap paragraph was marked:\n%s", page)
	}
	single := map[string]any{"id": "p5", "type": "paragraph", "content": []any{
		dropCapSpan("A", 1874560, "unobserved-tex-font-id", "b", "n"),
		dropCapSpan(" method for tracking objects"+dropCapBody, 655360, "nfss-font-id", "m", "n"),
	}}
	if page := dropCapPaper(single).Render(); !strings.Contains(page, `data-drop-cap="2"`) || strings.Contains(page, `hidden="hidden"`) ||
		!strings.Contains(page, `data-drop-cap="2" data-initial="A" data-kind="text"><span>A</span></span>`) {
		t.Errorf("single-letter word drop cap must keep word space:\n%s", page)
	}
}

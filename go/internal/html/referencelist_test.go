package html

import (
	"strings"
	"testing"
)

// listPaper is a section with a heading and paragraphs, one for each text; those marked "*" are entries the model marks,
// which print no label, and those marked "+" go on with the entry before.
func listPaper(texts ...string) *Paper {
	children, order := []any{"h"}, []any{"h"}
	nodes := map[string]any{"h": map[string]any{"id": "h", "type": "heading", "content": []any{map[string]any{"type": "text", "text": "References"}}}}
	entry := int64(0)
	for index, text := range texts {
		id := string(rune('a' + index))
		span := map[string]any{"type": "text", "text": text}
		if plain, marked := strings.CutPrefix(text, "*"); marked {
			entry++
			span["text"], span["bibliography_entry"] = plain, entry
		} else if plain, further := strings.CutPrefix(text, "+"); further {
			span["text"], span["bibliography_entry"] = plain, entry
		}
		kind := "paragraph"
		if text == "heading" {
			kind = "heading"
		}
		nodes[id] = map[string]any{"id": id, "type": kind, "content": []any{span}}
		children, order = append(children, id), append(order, id)
	}
	nodes["s"] = map[string]any{"id": "s", "type": "section", "children": children}
	nodes["root"] = map[string]any{"id": "root", "type": "document", "children": []any{"s"}}
	return testPaper(map[string]any{"root": "root", "nodes": nodes, "main_block_order": order, "citations": map[string]any{"entries": []any{}}}, nodes)
}

// lists are the ids of the items of each list of the page, those of one item joined by "+".
func lists(page string) string {
	found := []string{}
	for _, part := range strings.Split(page, `<div role="list">`)[1:] {
		items := []string{}
		for _, item := range strings.Split(part[:strings.Index(part, "</div></div>")], `<div role="listitem"><p id="`)[1:] {
			blocks := []string{}
			for block := range strings.SplitSeq(item, `<p id="`) {
				blocks = append(blocks, block[:1])
			}
			items = append(items, strings.Join(blocks, "+"))
		}
		found = append(found, strings.Join(items, " "))
	}
	return strings.Join(found, " | ")
}

func TestReferencesAreAList(t *testing.T) {
	for want, texts := range map[string][]string{
		"a b":       {"[1] One", "[Gup00] Two", "Address"},
		"b c d":     {"Text", "*Author, one", "*Author, two", "*Author, three"},
		"a b | d e": {"[1] One", "[2] Two", "heading", "[3] Three", "[4] Four"},
		"a+b c+d":   {"*[1] One", "+its address", "*[2] Two", "+[Preprint] see also"},
		"":          {"[1] alone", "Text", "[2] alone"},
		"a b | d+e": {"*One", "*Two", "heading", "*Three", "+its address"},
		"a b ":      {"*One", "*Two", "Text", "*Three", "heading", "[4] no entry"},
		" ":         {"*One", "heading", "*Two"},
	} {
		if page := listPaper(texts...).RenderNode("root"); lists(page) != strings.TrimSpace(want) || strings.Count(page, "listitem") != len(strings.Fields(strings.ReplaceAll(want, "|", ""))) {
			t.Errorf("%v: lists %q in\n%s", texts, lists(page), page)
		}
	}
}

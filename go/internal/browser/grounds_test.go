package browser

import (
	"reflect"
	"testing"

	"github.com/sarielhp/relatex/internal/stagefail"
)

var blackBox = map[string]any{"type": "rule", "color": "#000000", "width_sp": int64(9000000), "height_sp": int64(600000), "depth_sp": int64(0),
	"margin_left_sp": int64(0), "margin_right_sp": int64(-9000000)}

func whiteText(text string) map[string]any {
	return map[string]any{"type": "text", "text": text, "color": "#ffffff"}
}

// shownOn is a row of the inventory with a ground, "" for none.
func shownOn(ground string) map[string]any {
	if ground == "" {
		return map[string]any{}
	}
	return map[string]any{"ground": ground}
}

func checkedGrounds(rows, content []any, document map[string]any) (plain []any, err error) {
	defer stagefail.Recover(&err)
	block := readNode(map[string]any{"id": "b", "type": "paragraph", "content": content}, "content")
	plain = asList(asMap(verifyGrounds([]any{map[string]any{"content": rows}}, []projectedNode{block}, document)[0])["content"])
	return plain, nil
}

// The check takes exactly the fill behind white text and no ground behind black text on the same rule.
func TestBlockGroundsAreExact(t *testing.T) {
	content := []any{blackBox, whiteText("white"), map[string]any{"type": "text", "text": "plain"}}
	cases := map[string]struct {
		white, plain string
		refused      bool
	}{
		"exact":          {"#000000", "", false},
		"missing":        {"", "", true},
		"another colour": {"#0000ff", "", true},
		"mixed pieces":   {"mixed", "", true},
		"needless":       {"#000000", "#000000", true},
	}
	for name, c := range cases {
		rows := []any{shownOn(""), shownOn(c.white), shownOn(c.plain)}
		if _, err := checkedGrounds(rows, content, map[string]any{"nodes": map[string]any{}}); (err != nil) != c.refused {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// In a table's cells too, on a rule and on the fill the PDF paints behind the words, but not on a filled cell; a rule in
// one block of a cell is behind nothing in the next.
func TestCellGroundsAreExact(t *testing.T) {
	cells := []any{
		map[string]any{"id": "a", "content": []any{whiteText("words")}},
		map[string]any{"id": "b", "content": []any{whiteText("words")}, "fill": "#0000ff"},
		map[string]any{"id": "c", "content": []any{blackBox, whiteText("one"), whiteText("two")}, "children": []any{"p", "q"}},
	}
	document := map[string]any{
		"nodes":      map[string]any{"p": map[string]any{"range": []any{int64(0), int64(2)}}, "q": map[string]any{"range": []any{int64(2), int64(3)}}},
		"text_paint": map[string]any{"backdrops": []any{map[string]any{"ink": "#ffffff", "fill": "#000099", "text": "words"}}},
	}
	shown := func(a, b, one, two string) []any {
		row := func(id string, content ...any) any { return map[string]any{"id": id, "content": content} }
		return []any{map[string]any{"grid": map[string]any{"cells": []any{
			row("a", shownOn(a)), row("b", shownOn(b)), row("c", shownOn(""), shownOn(one), shownOn(two)),
		}}}}
	}
	content := []any{map[string]any{"type": "table_grid", "grid": map[string]any{"cells": cells}}}
	plain, err := checkedGrounds(shown("#000099", "", "#000000", ""), content, document)
	if err != nil || !reflect.DeepEqual(plain, shown("", "", "", "")) {
		t.Errorf("exact grounds: %v, %v", plain, err)
	}
	for name, rows := range map[string][]any{
		"backdrop missing":     shown("", "", "#000000", ""),
		"backdrop in another":  shown("#000000", "", "#000000", ""),
		"ground on own cell":   shown("#000099", "#0000ff", "#000000", ""),
		"rule's fill missing":  shown("#000099", "", "", ""),
		"rule of a block over": shown("#000099", "", "#000000", "#000000"),
	} {
		if _, err := checkedGrounds(rows, content, document); err == nil {
			t.Errorf("%s is accepted", name)
		}
	}
}

package html

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// bulletList is a document with one list whose items open with the formulas' signs, each before a word.
func bulletList(signs ...string) *paperdoc.Document {
	nodes := map[string]any{}
	items := []any{}
	for index, sign := range signs {
		id := string(rune('a' + index))
		items = append(items, id)
		nodes[id] = map[string]any{"id": id, "type": "list_item", "children": []any{id + "p"}}
		nodes[id+"p"] = map[string]any{"id": id + "p", "type": "paragraph", "children": []any{},
			"content": []any{map[string]any{"type": "math", "node": id + "m"}, map[string]any{"type": "text", "text": " word"}}}
		nodes[id+"m"] = map[string]any{"id": id + "m", "type": "math", "children": []any{}, "mathml": "<math><mo>" + sign + "</mo></math>"}
	}
	nodes["list"] = map[string]any{"id": "list", "type": "unordered_list", "children": items}
	return paperdoc.FromMap(map[string]any{"nodes": nodes})
}

// The formula of a bullet every item has is decoration; a sign that tells the items apart, or means something, is not.
func TestBulletLabels(t *testing.T) {
	for _, test := range []struct {
		signs []string
		want  int
	}{{[]string{"▶", "▶"}, 2}, {[]string{"•"}, 1}, {[]string{"⋆", "•"}, 0}, {[]string{"✓", "✓"}, 0}, {[]string{"x"}, 0}, {[]string{"→"}, 0}} {
		if got := bulletLabels(bulletList(test.signs...)); len(got) != test.want {
			t.Errorf("%v: %v, want %d bullets", test.signs, got, test.want)
		}
	}
}

func TestHiddenBulletKeepsTheFormula(t *testing.T) {
	paper, id := &Paper{bullets: map[string]bool{"m": true}}, "m"
	got := paper.hiddenBullet(`<span data-kind="math"><math><mo>▶</mo></math></span>`, &paperdoc.Span{Type: "math", Node: &id})
	if got != `<span data-kind="math"><span aria-hidden="true"><math><mo>▶</mo></math></span></span>` {
		t.Errorf("html = %s", got)
	}
	other := "n"
	if shown := paper.hiddenBullet("<math></math>", &paperdoc.Span{Type: "math", Node: &other}); strings.Contains(shown, "aria-hidden") {
		t.Errorf("a formula was hidden: %s", shown)
	}
}

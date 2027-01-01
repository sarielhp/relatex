package html

import (
	"strings"
	"testing"
)

// A float is named by what its captions print first; without a printed label the browser names it.
func TestAFloatIsNamedByItsPrintedLabels(t *testing.T) {
	for _, tc := range []struct {
		captions []string
		want     string
	}{
		{[]string{"Figure 2: The path"}, ` aria-label="Figure 2">`},
		{[]string{"Figure 2: Left", "Figure 3: Right"}, ` aria-label="Figure 2, Figure 3">`},
		{[]string{"(d) An error"}, ` style="margin:0">`},
		{nil, ` style="margin:0">`},
	} {
		nodes, children := map[string]any{}, []any{}
		for i, text := range tc.captions {
			id := "c" + itoa(i)
			nodes[id] = map[string]any{"id": id, "type": "float_caption", "children": []any{id + "-p"}}
			nodes[id+"-p"] = map[string]any{"id": id + "-p", "type": "paragraph", "children": []any{},
				"content": []any{map[string]any{"type": "text", "text": text}}}
			children = append(children, id)
		}
		nodes["f"] = map[string]any{"id": "f", "type": "figure_float", "children": children}
		page := testPaper(map[string]any{}, nodes).RenderNode("f")
		if head, _, _ := strings.Cut(page, ">"); !strings.HasSuffix(head+">", tc.want) {
			t.Errorf("%v: %s>, want %s", tc.captions, head, tc.want)
		}
	}
}

package browser

import "testing"

func TestFloatCaptions(t *testing.T) {
	for _, tc := range []struct {
		name     string
		children []any
		tag      string
		label    any
		want     string
	}{
		{"inline division", []any{"p", "c", "q"}, "div", nil, ""},
		{"inline figcaption", []any{"p", "c", "q"}, "figcaption", nil, "Browser changed semantic float/caption associations"},
		{"native caption", []any{"c", "p"}, "figcaption", nil, ""},
		{"redundant label", []any{"c", "p"}, "figcaption", "c", "Browser changed semantic float/caption associations"},
	} {
		nodes := decoded(t, `{"f":{"id":"f","type":"figure_float"},"c":{"id":"c","type":"float_caption","children":[]},"p":{"type":"paragraph"},"q":{"type":"paragraph"}}`).Plain()
		figure, caption := fetchMap(nodes, "f"), fetchMap(nodes, "c")
		figure["children"] = tc.children
		shown := decoded(t, `{"floats":[{"id":"f","type":"figure_float","tag":"figure","caption":null,"role":null,"float_parent":null},
			{"id":"c","type":"float_caption","tag":"figcaption","caption":null,"role":null,"float_parent":"f"}]}`).Plain()
		rows := fetchList(shown, "floats")
		asMap(rows[0])["caption"], asMap(rows[1])["tag"] = tc.label, tc.tag
		got := failure(func() {
			validateFloats("../../..", readDOM(shown), []projectedNode{readNode(figure, "children"), readNode(caption, "children")}, nodes)
		})
		if got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}

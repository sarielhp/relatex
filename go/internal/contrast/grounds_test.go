package contrast

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// A span on a fill rule carries the fill when an ink of it, as shown on the fill, does not read on the page behind the
// text: white on black does, red and black on yellow read anywhere, and nothing off a rule carries one.
func TestGroundsCarryTheInksThatDoNotReadOffTheRule(t *testing.T) {
	document := func(canvas string) map[string]any {
		doc := map[string]any{"nodes": map[string]any{
			"p": map[string]any{"type": "paragraph", "content": []any{map[string]any{"type": "math", "node": "m"}}},
			"m": map[string]any{"type": "math", "mathml": "<math><mi>x</mi></math>", "math_colors": []any{map[string]any{"path": "/math", "color": "#ffffff"}}},
		}, Field: map[string]any{"items": []any{map[string]any{"ink": "#cc0000", "fill": "#0000ff", "adjusted": "#ffd0d0"}}}}
		if canvas != "" {
			doc["text_paint"] = map[string]any{"canvas": canvas}
		}
		return doc
	}
	text := func(color string) map[string]any { return map[string]any{"type": "text", "text": "a", "color": color} }
	formula := map[string]any{"type": "math", "node": "m"}
	cases := map[string]struct {
		span         map[string]any
		fill, canvas string
		want         bool
	}{
		"white on black":           {text("#ffffff"), "#000000", "", true},
		"formula on black":         {formula, "#000000", "", true},
		"formula on no rule":       {formula, "", "", false},
		"red on yellow":            {text("#cc0000"), "#ffff00", "", false},
		"red lightened on blue":    {text("#cc0000"), "#0000ff", "", true},
		"black on yellow":          {text("#000000"), "#ffff00", "", false},
		"uncoloured":               {map[string]any{"type": "text", "text": "a"}, "#000000", "", false},
		"white on a dark canvas":   {text("#ffffff"), "#0000ff", "#101010", false},
		"dark red on a dark sheet": {text("#660000"), "#ffff00", "#101010", true},
		"a rule":                   {map[string]any{"type": "rule", "color": "#ffffff"}, "#000000", "", false},
	}
	for name, c := range cases {
		grounds := GroundsOf(paperdoc.FromMap(document(c.canvas)))
		if got := grounds.Carries(paperdoc.SpanFromMap(c.span), c.fill); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}

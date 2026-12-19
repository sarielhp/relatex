package typstsource

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/typstsource/markup"
)

// A captioned float whose caption holds two \labels (papers/0161, 0098): the first labels the
// figure, the second follows it as a link target.
func TestCaptionedFloatKeepsEverySecondLabel(t *testing.T) {
	top := []map[string]any{{"id": "f1", "type": "figure_float", "children": []any{"c1"}}}
	extra := []map[string]any{
		{"id": "c1", "type": "float_caption", "children": []any{"c1-text"}},
		{"id": "c1-text", "type": "paragraph", "content": []any{boldText("Fig. 1"), text(" A picture.")}},
	}
	labels := map[string][2]string{"fig:a": {"c1-text", "1"}, "fig:b": {"c1-text", "1"}}
	output, placed := renderTest(t, testDocument(top, extra, labels))
	wantPlaced(t, placed, map[string]string{"fig:a": markup.Element, "fig:b": markup.Anchor})
	if !strings.Contains(output, "<fig:b>") {
		t.Errorf("second label missing:\n%s", output)
	}
}

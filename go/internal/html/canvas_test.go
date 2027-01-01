package html

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/contrast"
)

// A deck the PDF fills black before its text (beamer's background canvas, slides 0007; decision
// 105) shows its white text on that canvas: the text is painted, never hidden, its inks are read
// against the canvas (a dark brown is lightened for it, white is not adjusted) and the page paints
// the canvas behind the main text and its structures. Without the canvas the same white is ink the
// author hid.
func TestTextOnTheCanvasReadsAgainstIt(t *testing.T) {
	nodes := func() map[string]any {
		return map[string]any{
			"title": map[string]any{"type": "paragraph", "content": []any{map[string]any{"type": "text", "text": "Lee Cho", "color": "#ffffff"}}},
			"brown": map[string]any{"type": "paragraph", "content": []any{map[string]any{"type": "text", "text": "x", "color": "#332d14"}, map[string]any{"type": "text", "text": " y"}}},
		}
	}
	paint := map[string]any{"inks": []any{"#332d14", "#ffffff"}, "canvas": "#000000"}
	document := map[string]any{"nodes": nodes(), "text_paint": paint}
	document[contrast.Field] = contrast.Adjustments(document)
	if hidden := contrast.Hidden(document); len(hidden) != 0 {
		t.Errorf("hidden inks on the canvas: %v", hidden)
	}
	items := fetchList(asMap(document[contrast.Field]), "items")
	if len(items) != 1 || asMap(items[0])["ink"] != "#332d14" || asMap(items[0])["fill"] != "#000000" {
		t.Errorf("canvas adjustments = %v", items)
	}
	paper := testPaper(document, nil)
	title := paper.spans(paper.doc.Nodes["title"].Content)
	if strings.Contains(title, "aria-hidden") || !strings.Contains(title, "var(--ink-ffffff-on-000000)") {
		t.Errorf("white on the canvas = %s", title)
	}
	brown := paper.spans(paper.doc.Nodes["brown"].Content)
	if !strings.Contains(brown, `data-fill="000000"`) {
		t.Errorf("uncoloured text on the canvas is not marked: %s", brown)
	}
	css := inksCSS(paper.doc)
	for _, want := range []string{"--fill-000000: #000000;", "--ink-ffffff-on-000000: #ffffff;", "main, main .theorem, main .proof { background: var(--fill-000000); }",
		"main img, main svg[data-kind=\"image\"] { background: transparent; }", "main .long-description summary { color: var(--muted-on-canvas); }", "--muted-on-canvas: #"} {
		if !strings.Contains(css, want) {
			t.Errorf("missing %s in %s", want, css)
		}
	}
	white := map[string]any{"nodes": nodes(), "text_paint": map[string]any{"inks": []any{"#332d14", "#ffffff"}}}
	if !contrast.Hidden(white)["#ffffff"] || strings.Contains(inksCSS(testDoc(white)), "main, main .theorem") {
		t.Errorf("white on white paper is not hidden, or the paper is painted as a canvas")
	}
}

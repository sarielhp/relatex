package html

import "testing"

// White is hidden on the page's paper and painted on an author's fill; Markdown's tables name no ink of the stylesheet.
func TestFormulaInksOnThePaperAndOnAFill(t *testing.T) {
	document := map[string]any{"nodes": map[string]any{"p": map[string]any{"type": "paragraph",
		"content": []any{map[string]any{"type": "text", "text": "hidden", "color": "#ffffff"}}}}}
	paper := testPaper(document, nil)
	if ink := paper.mathInk("#ffffff"); ink != "" {
		t.Errorf("white on the paper = %q", ink)
	}
	paper.fill = "#0000ff"
	if ink := paper.mathInk("#ffffff"); ink != "var(--ink-ffffff-on-0000ff)" {
		t.Errorf("white on blue = %q", ink)
	}
	if ink := paper.PixelTables().mathInk("#ffffff"); ink != "" {
		t.Errorf("in Markdown = %q", ink)
	}
}

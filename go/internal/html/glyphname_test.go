package html

import (
	"testing"
)

// A glyph with no character but a name shows U+FFFD and is an image named by the glyph's words.
func TestRenderSpanNamesAnUnmappedGlyph(t *testing.T) {
	paper := testPaper(nil, nil)
	got := paper.renderSpan(testSpan(map[string]any{"type": "text", "text": "\ufffd", "glyph_name": "WashCotton"}))
	want := `<span role="img" aria-label="Wash cotton" data-glyph-name="WashCotton" data-kind="text">` + "\ufffd</span>"
	if got != want {
		t.Errorf("named glyph = %s", got)
	}
}

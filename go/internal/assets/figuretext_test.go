package assets

import (
	"strings"
	"testing"
)

// Picture mode's arrows (LINEW10) are drawn, not read: a figure page that gives one an unreadable character keeps its
// letters' text and empties the drawing glyphs'. The trace is asked for only then, and one that does not pair with the
// SVG changes nothing.
func TestDrawnFigureEmptiesDrawingGlyphs(t *testing.T) {
	const svg = "<svg xmlns='http://www.w3.org/2000/svg'><use data-text=\"\ufffd\" href='#a'/><use data-text=\"p\" href='#b'/></svg>"
	page := func(glyphs string) func() []byte {
		return func() []byte { return []byte("<document><page>" + glyphs + "</page></document>") }
	}
	arrow := `<fill_text><span font="XXGVCM+LINEW10"><g unicode="&#x15;" glyph="a21" x="1" y="1" adv="1"/></span></fill_text>`
	letter := `<fill_text><span font="ABCDEF+CMR10"><g unicode="p" glyph="p" x="9" y="1" adv="1"/></span></fill_text>`
	drawn := string(drawnFigure([]byte(svg), page(arrow+letter)))
	if strings.Contains(drawn, "\ufffd") || !strings.Contains(drawn, "data-text='p'") || !strings.Contains(drawn, "data-text=''") {
		t.Errorf("drawn figure: %s", drawn)
	}
	if got := string(drawnFigure([]byte(svg), page(arrow))); got != svg {
		t.Errorf("a trace of one glyph changed the figure: %s", got)
	}
	readable := strings.ReplaceAll(svg, "\ufffd", "x")
	never := func() []byte { t.Error("traced a figure whose text is readable"); return nil }
	if got := string(drawnFigure([]byte(readable), never)); got != readable {
		t.Errorf("a readable figure changed: %s", got)
	}
}

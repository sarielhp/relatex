package epub

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/contrast"
)

func TestReaderShadeReadsOnWhiteAndNearBlack(t *testing.T) {
	white, _ := contrast.Parse(whitePage)
	dark, _ := contrast.Parse(darkPage)
	for _, hex := range []string{"#ff0000", "#00ff00", "#0000ff", "#ffff00", "#00ffff", "#ff00ff", "#000080", "#f58a4d", "#104010", "#ffe0e0"} {
		shade, ok := readerShade(hex)
		color, parsed := contrast.Parse(shade)
		if !ok || !parsed || contrast.Ratio(color, white) < 4.5 || contrast.Ratio(color, dark) < 4.05 {
			t.Errorf("%s -> %q: %.2f on white, %.2f on dark", hex, shade, contrast.Ratio(color, white), contrast.Ratio(color, dark))
		}
	}
	for _, hex := range []string{"#000000", "#ffffff", "#808080", "#d9d9d9"} {
		if shade, ok := readerShade(hex); ok {
			t.Errorf("%s has no hue, got %s", hex, shade)
		}
	}
}

func TestStylesheetKeepsAuthorColoursInPairs(t *testing.T) {
	css := `:root { --ink: #e9e6df; }
:root[data-theme="light"] { --ink: rgb(0, 0, 0); }
:root { --ink-ffffff-on-000000: #ffffff; --fill-000000: #000000; --ink-on-000000: #e9e6df; --ink-ff0000: #ff2b1f; }
:root[data-theme="light"] { --ink-ffffff-on-000000: #ffffff; --fill-000000: #000000; --ink-on-000000: var(--ink); --ink-ff0000: #e80000; --ink-808080: #737373; --fill-ffeedd: #ffeedd; --ink-on-ffeedd: var(--ink); --ink-0000ff-on-ffeedd: #0000ff; --muted-on-canvas: #555555; }
[data-fill-box="ffeedd"] { background: var(--fill-ffeedd) !important; }
main, main .theorem, main .proof { background: var(--fill-ffeedd); }
main .long-description summary { color: var(--muted-on-canvas); }
`
	got := epubStylesheet(css)
	shade, _ := readerShade("#ff0000")
	blue, _ := readerShade("#0000ff")
	for _, want := range []string{
		"--fill-000000: #000000;", "--ink-on-000000: #000000;", "--ink-ffffff-on-000000: #ffffff;",
		"--ink-ff0000: " + shade + ";", "--ink-0000ff-on-ffeedd: " + blue + ";",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	// the canvas is the reader's, and greys are the reader's text colour
	for _, unwanted := range []string{"--fill-ffeedd:", "--ink-on-ffeedd:", "--ink-808080", "--muted-on-canvas:", "main, main .theorem", "#e9e6df", "#ff2b1f"} {
		if strings.Contains(got, unwanted) {
			t.Errorf("unexpected %q in:\n%s", unwanted, got)
		}
	}
}

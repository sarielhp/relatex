package mathexport

// suite: unit

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// A page brings the font for a sign Latin Modern Math lacks, and only then.
func TestAPageBringsTheFontOfItsSigns(t *testing.T) {
	document := func(mathml string) map[string]any {
		return map[string]any{"nodes": map[string]any{"a": map[string]any{"type": "math", "mathml": "<math>" + mathml + "</math>"}}}
	}
	for source, want := range map[string]bool{
		"<mo>⩓</mo>": true, "<mi>𝒸</mi>": true, "<mtext>a ★</mtext>": true,
		"<mi>x</mi>": false, "<mo>∧</mo>": false, "<mi>𝒞</mi>": false, "<mover><mi>x</mi><mo>‾</mo></mover>": false,
		`<mi title="⩓">x</mi>`: false, "<mtext>汉</mtext>": false,
	} {
		if got := slices.Contains(PageFonts(document(source)), SignsFile); got != want {
			t.Errorf("%s brings the font: %v", source, got)
		}
	}
	wedge, root, directory := document("<mo>⩓</mo>"), "../../..", t.TempDir()
	if css := PageFontsCSS(wedge, root); !strings.Contains(css, `font-family:'STIX Two Math';src:url("fonts/STIXTwoMath-Regular.otf")`) {
		t.Errorf("no face: %s", css)
	}
	WritePageFonts(wedge, directory, root)
	if _, err := os.Stat(filepath.Join(directory, "fonts", SignsFile)); err != nil {
		t.Error(err)
	}
}

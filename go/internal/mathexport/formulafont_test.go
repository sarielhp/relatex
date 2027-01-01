package mathexport

// suite: unit

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestThePageBringsItsFormulaFont(t *testing.T) {
	document := func(kind, mathml string) map[string]any {
		return map[string]any{"nodes": map[string]any{"a": map[string]any{"type": kind, "mathml": mathml}}}
	}
	plain := document("math", "<math><mi>x</mi></math>")
	if names := PageFonts(plain); !slices.Equal(names, []string{FormulaFile}) {
		t.Errorf("fonts of a formula: %v", names)
	}
	if names := PageFonts(document("math", "<math><mover><mi>x</mi><mo>^</mo></mover></math>")); len(names) != 3 {
		t.Errorf("fonts of an accent: %v", names)
	}
	if names := PageFonts(document("paragraph", "")); len(names) > 0 {
		t.Errorf("fonts without a formula: %v", names)
	}
	root := "../../.."
	if css := PageFontsCSS(plain, root); !strings.Contains(css, `font-family:'Latin Modern Math';src:url("fonts/latinmodern-math.otf")`) {
		t.Errorf("no face: %s", css)
	}
	directory := t.TempDir()
	WritePageFonts(plain, directory, root)
	if _, err := os.Stat(filepath.Join(directory, "fonts", FormulaFile)); err != nil {
		t.Error(err)
	}
}

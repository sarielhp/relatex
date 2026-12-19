package a11ylint

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const hintedMathSource = "%% relatex speech: \\Im = \"image\"\n%% relatex speech: \\Re = \"real part\"\n$\\Im f + \\frac{\\Re}{g}$"

func speechPaper(t *testing.T, status string) Paper {
	t.Helper()
	paper := hintPaper(t, hintedMathSource)
	paper.SourceMap = map[string]any{"source_files": map[string]any{"main.tex": fmt.Sprintf("%x", sha256.Sum256([]byte(hintedMathSource)))}}
	formula := map[string]any{"id": "m", "type": "math", "tex": map[string]any{"status": status, "text": `\Im f + \frac{\Re}{g}`},
		"mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>ℐ</mi><mi>f</mi><mo>+</mo><mfrac><mi>ℛ</mi><mi>g</mi></mfrac></math>`}
	doc := map[string]any{"math_speech": map[string]any{"Im": "image", "Re": "real part"},
		"assets": map[string]any{"items": map[string]any{}}, "block_order": []any{"p"}, "nodes": map[string]any{"m": formula,
			"p": map[string]any{"id": "p", "type": "paragraph", "content": []any{map[string]any{"type": "math", "node": "m"}}}}}
	return paper.WithConversion(doc)
}

func TestUnappliedSpeechHints(t *testing.T) {
	check := Options{Root: testRepoRoot, Math: true}
	paper := speechPaper(t, "verified")
	items := Lint(paper, check)
	item := hintOf(t, items, "no matching")
	if item == nil || !item.Advisory || item.File != "main.tex" || item.Line != 2 ||
		!strings.Contains(item.Message, "Re") || !strings.Contains(item.Fix, "argument") {
		t.Fatalf("no advice for an operator without a matching argument: %+v", items)
	}
	if hintOf(t, items, "Im") != nil {
		t.Error("reported a hint that was applied to a symbol")
	}
	unverified := hintOf(t, Lint(speechPaper(t, "unverified"), check), "no matching")
	if unverified == nil || !strings.Contains(unverified.Fix, "--author-math") {
		t.Fatalf("missing conversion advice: %+v", unverified)
	}
	if hintOf(t, Lint(paper, Options{Root: testRepoRoot}), "no matching") != nil {
		t.Error("unexpected advice without --math")
	}
	paper.Files = oneFile(t, "main.tex", hintedMathSource+" and $\\Re g$")
	for _, p := range []Paper{paper, hintPaper(t, hintedMathSource)} {
		if hintOf(t, Lint(p, check), "no matching") != nil {
			t.Error("reported an unused hint without a current conversion")
		}
	}
}

func TestUnappliedSpeechHintFromSettings(t *testing.T) {
	paper := speechPaper(t, "verified")
	paper.Directory = t.TempDir()
	if err := os.Mkdir(filepath.Join(paper.Directory, "relatex"), 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(paper.Directory, "relatex/hints.json")
	settings := []byte(`{"speech":{"Re":"real part"}}`)
	if err := os.WriteFile(file, settings, 0o600); err != nil {
		t.Fatal(err)
	}
	check := Options{Root: testRepoRoot, Math: true}
	if hintOf(t, Lint(paper, check), "no matching") != nil {
		t.Error("used a hint file absent from the conversion")
	}
	paper.SourceMap["source_files"].(map[string]any)["relatex/hints.json"] = fmt.Sprintf("%x", sha256.Sum256(settings))
	item := hintOf(t, Lint(paper, check), "no matching")
	if item == nil || item.File != "relatex/hints.json" || !item.Advisory {
		t.Fatalf("missing settings location: %+v", item)
	}
	if err := os.WriteFile(file, []byte(`{"speech":{"Re":"real component"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if hintOf(t, Lint(paper, check), "no matching") != nil {
		t.Error("used stale hint settings")
	}
}

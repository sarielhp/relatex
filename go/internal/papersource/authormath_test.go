package papersource

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// TestCheckFormulaTeXUsesTheProjectCache: the project directory threaded through checkFormulaTeX
// holds the paper's verdicts in _cache/formula-tex.jsonl, and a second check of the same project
// typesets nothing — every verdict is reused.
func TestCheckFormulaTeXUsesTheProjectCache(t *testing.T) {
	if testing.Short() {
		t.Skip("a real TeX or OCR run: the full gate runs it (go test without -short)")
	}
	engine := command.TeXLiveBin("lualatex")
	if _, err := os.Stat(engine); err != nil {
		t.Skip("LuaLaTeX not available")
	}
	root, _ := filepath.Abs("../../..")
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	mathml := `<math xmlns="http://www.w3.org/1998/Math/MathML"><msub><mi>𝑥</mi><mi>𝑖</mi></msub><mo lspace="0.222em" rspace="0.222em">+</mo><mn>1</mn></math>`
	document := &paperdoc.Document{Nodes: map[string]*paperdoc.Node{
		"m": {ID: "m", Type: "math", MathML: &mathml},
	}}
	project := t.TempDir()
	summary, err := checkFormulaTeX(root, document, t.TempDir(), engine, project)
	if err != nil {
		t.Fatal(err)
	}
	if summary.Typeset != 1 || summary.Verified != 1 {
		t.Fatalf("first check = %+v", summary)
	}
	if got := document.Nodes["m"].FormulaTeX["text"]; got != "x_i+1" {
		t.Fatalf("formula TeX = %q", got)
	}
	cacheFile := filepath.Join(project, "_cache", "formula-tex.jsonl")
	data, readErr := os.ReadFile(cacheFile)
	if readErr != nil {
		t.Fatal(readErr)
	} else if len(data) == 0 {
		t.Fatal("the project cache file is empty")
	}
	again, err := checkFormulaTeX(root, document, t.TempDir(), engine, project)
	if err != nil {
		t.Fatal(err)
	}
	if again.Typeset != 0 || again.Verified != 1 {
		t.Fatalf("second check = %+v, want every verdict reused", again)
	}
}

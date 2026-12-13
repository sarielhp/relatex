package formulatex

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sarielhp/relatex/internal/command"
)

// TestCheckRoundTripsAndCaches typesets three formulas with LuaLaTeX: the two the serializer
// writes faithfully get their TeX (a bold italic letter through bm), the third does not, and a
// second run answers them all from the cache.
func TestCheckRoundTripsAndCaches(t *testing.T) {
	if testing.Short() {
		t.Skip("a real TeX or OCR run: the full gate runs it (go test without -short)")
	}
	engine := command.TeXLiveBin("lualatex")
	if _, err := os.Stat(engine); err != nil {
		t.Skip("LuaLaTeX not available")
	}
	root, _ := filepath.Abs("../../..")
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	project := t.TempDir()
	good := inline(`<msub><mi>𝑥</mi><mi>𝑖</mi></msub><mo lspace="0.222em" rspace="0.222em">+</mo><mn>1</mn>`)
	// A bold italic letter: amsmath's own \boldsymbol sets it in an mpadded, bm's does not.
	bold := inline(`<mi>𝑨</mi><mo lspace="0.222em" rspace="0.222em">+</mo><mi>𝝀</mi>`)
	// An operator marked bold: TeX sets no mathvariant on an operator, so the round trip fails.
	tight := inline(`<mi>𝑥</mi><mo mathvariant="bold" lspace="0.222em" rspace="0.222em">+</mo><mi>𝑦</mi>`)
	nodes := []map[string]any{{"type": "math", "mathml": good}, {"type": "math", "mathml": tight}, {"type": "math", "mathml": good},
		{"type": "math", "mathml": bold}}
	summary := Check(nodes, root, t.TempDir(), engine, project)
	if summary.Formulas != 4 || summary.Verified != 3 || summary.Typeset != 3 {
		t.Fatalf("summary = %+v", summary)
	}
	tex, ok := nodes[0]["formula_tex"].(map[string]any)
	if !ok || tex["text"] != "x_i+1" {
		t.Errorf("formula_tex = %v", nodes[0]["formula_tex"])
	}
	if tex, ok := nodes[3]["formula_tex"].(map[string]any); !ok || tex["text"] != `\boldsymbol{A}+\boldsymbol{\lambda}` {
		t.Errorf("bold italic formula_tex = %v", nodes[3]["formula_tex"])
	}
	if _, ok := nodes[1]["formula_tex"]; ok {
		t.Errorf("unverified formula has TeX")
	}
	again := []map[string]any{{"type": "math", "mathml": good}, {"type": "math", "mathml": tight}, {"type": "math", "mathml": bold}}
	if summary := Check(again, root, t.TempDir(), engine, project); summary.Typeset != 0 || summary.Verified != 2 {
		t.Errorf("cached summary = %+v", summary)
	}
}

// TestCheckDoesNotKeepARunThatTypesetNothing: a run that failed as a whole (here the collector is
// missing; under amendment 6 it was luaotfload refusing its cache) leaves no outcome in the cache, so
// the next run, which works, typesets the formula again and verifies it.
func TestCheckDoesNotKeepARunThatTypesetNothing(t *testing.T) {
	if testing.Short() {
		t.Skip("a real TeX or OCR run: the full gate runs it (go test without -short)")
	}
	engine := command.TeXLiveBin("lualatex")
	if _, err := os.Stat(engine); err != nil || command.Executable("bwrap") == "" {
		t.Skip("LuaLaTeX or bubblewrap not available")
	}
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	project := t.TempDir()
	good := inline(`<msub><mi>𝑥</mi><mi>𝑖</mi></msub><mo lspace="0.222em" rspace="0.222em">+</mo><mn>1</mn>`)
	root, _ := filepath.Abs("../../..")
	missingRoot := t.TempDir()
	if summary := Check([]map[string]any{{"type": "math", "mathml": good}}, missingRoot, t.TempDir(), engine, project); summary.Verified != 0 ||
		summary.Failures["not typeset"] != 1 {
		t.Fatalf("without the collector: %+v", summary)
	}
	if summary := Check([]map[string]any{{"type": "math", "mathml": good}}, root, t.TempDir(), engine, project); summary.Typeset != 1 ||
		summary.Verified != 1 {
		t.Fatalf("the failed run was kept: %+v", summary)
	}
}

// TestCheckIgnoresTheCallersOpenoutAny: the retypesetting run is a sandboxed TeX run (decision 129,
// amendment 7), so TeX Live's default openout_any=p in the caller's shell does not stop luaotfload
// from writing its font cache, and the formula is still verified.
func TestCheckIgnoresTheCallersOpenoutAny(t *testing.T) {
	if testing.Short() {
		t.Skip("a real TeX or OCR run: the full gate runs it (go test without -short)")
	}
	engine := command.TeXLiveBin("lualatex")
	if _, err := os.Stat(engine); err != nil || command.Executable("bwrap") == "" {
		t.Skip("LuaLaTeX or bubblewrap not available")
	}
	root, _ := filepath.Abs("../../..")
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("openout_any", "p")
	good := inline(`<msub><mi>𝑥</mi><mi>𝑖</mi></msub><mo lspace="0.222em" rspace="0.222em">+</mo><mn>1</mn>`)
	nodes := []map[string]any{{"type": "math", "mathml": good}}
	if summary := Check(nodes, root, t.TempDir(), engine, t.TempDir()); summary.Typeset != 1 || summary.Verified != 1 {
		t.Fatalf("summary under openout_any=p = %+v", summary)
	}
}

// TestCheckSurvivesACachePathThatIsADirectory: the cache is best-effort — a directory where
// _cache/formula-tex.jsonl belongs is a warning and an empty in-memory cache, never a failed
// conversion: the formula is typeset and verified exactly as with a working cache.
func TestCheckSurvivesACachePathThatIsADirectory(t *testing.T) {
	if testing.Short() {
		t.Skip("a real TeX or OCR run: the full gate runs it (go test without -short)")
	}
	engine := command.TeXLiveBin("lualatex")
	if _, err := os.Stat(engine); err != nil {
		t.Skip("LuaLaTeX not available")
	}
	root, _ := filepath.Abs("../../..")
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	project := t.TempDir()
	if err := os.MkdirAll(cacheFile(project), 0o755); err != nil {
		t.Fatal(err)
	}
	good := inline(`<msub><mi>𝑥</mi><mi>𝑖</mi></msub><mo lspace="0.222em" rspace="0.222em">+</mo><mn>1</mn>`)
	nodes := []map[string]any{{"type": "math", "mathml": good}}
	summary := Check(nodes, root, t.TempDir(), engine, project)
	if summary.Typeset != 1 || summary.Verified != 1 {
		t.Fatalf("summary with a directory for a cache = %+v", summary)
	}
	if tex, ok := nodes[0]["formula_tex"].(map[string]any); !ok || tex["text"] != "x_i+1" {
		t.Fatalf("formula_tex = %v", nodes[0]["formula_tex"])
	}
}

// TestCheckSurvivesAReadOnlyProjectCache: the cache is best-effort — a read-only project
// cache (its file needs the compaction a dirty line asks for, and nothing in it can be
// rewritten) still gives the same verdicts, typeset fresh this run.
func TestCheckSurvivesAReadOnlyProjectCache(t *testing.T) {
	if testing.Short() {
		t.Skip("a real TeX or OCR run: the full gate runs it (go test without -short)")
	}
	engine := command.TeXLiveBin("lualatex")
	if _, err := os.Stat(engine); err != nil || os.Geteuid() == 0 {
		t.Skip("LuaLaTeX not available, or read-only does not bind root")
	}
	root, _ := filepath.Abs("../../..")
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	project := t.TempDir()
	good := inline(`<msub><mi>𝑥</mi><mi>𝑖</mi></msub><mo lspace="0.222em" rspace="0.222em">+</mo><mn>1</mn>`)
	nodes := []map[string]any{{"type": "math", "mathml": good}}
	if summary := Check(nodes, root, t.TempDir(), engine, project); summary.Verified != 1 {
		t.Fatalf("populating check = %+v", summary)
	}
	path := cacheFile(project)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	// A duplicate line: the next load would have to rewrite the file to compact it away.
	if _, err := file.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o444); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Dir(path), 0o555); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(project, 0o555); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = os.Chmod(project, 0o755)
		_ = os.Chmod(filepath.Dir(path), 0o755)
		_ = os.Chmod(path, 0o644)
	}()
	again := []map[string]any{{"type": "math", "mathml": good}}
	summary := Check(again, root, t.TempDir(), engine, project)
	if summary.Typeset != 1 || summary.Verified != 1 {
		t.Fatalf("summary with a read-only project cache = %+v", summary)
	}
	if tex, ok := again[0]["formula_tex"].(map[string]any); !ok || tex["text"] != "x_i+1" {
		t.Fatalf("formula_tex = %v", again[0]["formula_tex"])
	}
}

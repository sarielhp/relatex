package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sarielhp/relatex/internal/papersource"
	"github.com/sarielhp/relatex/internal/pipeline"
)

// TestRunConversionSetsTheFormulaTeXProjectDir: the package-level directory the
// formula-TeX cache lives under is set to this conversion's project scratch for the
// duration of pipeline.Convert (papersource.Options and Source, which a field would
// thread through, are outside this fix round's allowed paths, so the global stays —
// see REPORT.md "Round 2"), and the previous value is restored afterwards.
func TestRunConversionSetsTheFormulaTeXProjectDir(t *testing.T) {
	root := repositoryRoot(t)
	input := t.TempDir()
	if _, err := os.Stat(input); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("RELATEX_CACHE_ROOT", "")
	t.Setenv("RELATEX_PROJECTS_DIR", "")
	saved := papersource.FormulaTeXProjectDir
	papersource.FormulaTeXProjectDir = "previous-project"
	var during string
	adjustConversion = func(*pipeline.Options) { during = papersource.FormulaTeXProjectDir }
	defer func() {
		adjustConversion = nil
		papersource.FormulaTeXProjectDir = saved
	}()
	options := &convertOptions{output: new(filepath.Join(t.TempDir(), "out")), cache: new("off")}
	// An empty input directory fails the conversion fast, after the options (and the
	// directory) are in place; runConversion panics on that failure, hence the recover.
	func() {
		defer func() { _ = recover() }()
		_ = runConversion(root, options, input)
	}()
	if during != projectScratch(input) {
		t.Fatalf("project dir during the conversion = %q, want %q", during, projectScratch(input))
	}
	if papersource.FormulaTeXProjectDir != "previous-project" {
		t.Fatalf("project dir after the conversion = %q, want the restored previous value", papersource.FormulaTeXProjectDir)
	}
}

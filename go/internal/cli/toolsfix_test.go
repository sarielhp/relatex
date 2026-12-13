package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/command"
)

// The spans cover only the top-level "tools" members, past comments, strings with braces and the
// "browser" section that shares a tool's name.
func TestToolValueSpans(t *testing.T) {
	text := []rune(`{
  // "tools": {"qpdf": "/commented"}
  "browser": {"endpoint": null},
  "alt_text": {"command": "a } { \" b"},
  "tools": {"browser": null, /* "qpdf": x */ "qpdf": "/old/qpdf", "verapdf": "/é/verapdf",},
  "cache": "/c"
}`)
	spans := toolValueSpans(text)
	want := map[string]string{"browser": "null", "qpdf": `"/old/qpdf"`, "verapdf": `"/é/verapdf"`}
	if len(spans) != len(want) {
		t.Fatalf("spans %v", spans)
	}
	for name, value := range want {
		if got := string(text[spans[name].start:spans[name].end]); got != value {
			t.Errorf("%s: %q, want %q", name, got, value)
		}
	}
}

// --fix-tools sets a configured path that names no program to the installed one, keeps the
// comments and the old file, leaves a working path and a path with no replacement alone, and
// doctor's note says to run it.
func TestFixToolsRewritesBrokenPaths(t *testing.T) {
	directory := t.TempDir()
	verapdf := fakeProgram(t, filepath.Join(directory, "path"), "verapdf")
	qpdf := fakeProgram(t, filepath.Join(directory, "config"), "qpdf")
	t.Setenv("PATH", filepath.Dir(verapdf))
	for _, name := range []string{"RELATEX_VERAPDF", "RELATEX_QPDF", "RELATEX_TYPST"} {
		t.Setenv(name, "")
	}
	gone := filepath.Join(directory, "gone")
	globalConfig(t, "{\n  // keep me\n  \"tools\": {\"verapdf\": "+jsonPath(filepath.Join(gone, "verapdf"))+
		", \"qpdf\": "+jsonPath(qpdf)+", \"typst\": "+jsonPath(filepath.Join(gone, "typst"))+"}\n}\n")
	spec := toolSpec{"verapdf", "", resolved("verapdf"), false, "", ""}
	if note := spec.check("").Note; !strings.Contains(note, verapdf) || !strings.Contains(note, fixToolsFlag) {
		t.Errorf("note %q", note)
	}
	lines := strings.Join(fixTools(), "\n")
	if !strings.Contains(lines, "tools.verapdf: ") || !strings.Contains(lines, "tools.typst: ") || strings.Contains(lines, "tools.qpdf") {
		t.Errorf("lines:\n%s", lines)
	}
	if got := command.Resolve("verapdf"); got != verapdf {
		t.Errorf("after the fix verapdf is %q, want %q", got, verapdf)
	}
	written, err := os.ReadFile(globalConfigPath())
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{"// keep me", jsonPath(verapdf), jsonPath(qpdf), jsonPath(filepath.Join(gone, "typst"))} {
		if !strings.Contains(string(written), part) {
			t.Errorf("written file lacks %s:\n%s", part, written)
		}
	}
	backups, _ := filepath.Glob(globalConfigPath() + ".bak-*")
	if len(backups) != 1 {
		t.Errorf("backups %v", backups)
	}
	if again := fixTools(); len(again) != 1 || !strings.Contains(again[0], "tools.typst") {
		t.Errorf("second run %v", again)
	}
}

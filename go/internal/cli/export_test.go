package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTypstBytesExportOptionIsHidden(t *testing.T) {
	if _, err := parseLine("export", "DOC.json", "-o", "D", "--typst-bytes"); err != nil {
		t.Fatal(err)
	}
	_, stdout, _ := run(t, "export", "--help")
	if strings.Contains(stdout, "typst-bytes") {
		t.Error("export --help shows --typst-bytes")
	}
	if _, err := parseLine("reconstruct", "B", "-o", "D", "--typst-bytes"); err == nil {
		t.Error("reconstruct accepted --typst-bytes")
	}
}

func TestReadUncheckedBundleAttachesTheLayoutDirectory(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "document.json")
	data := `{"payload":{"document":{},"layout":{"parts":[]},"source_map":{},"losses":[],"capabilities":{}},"schema_version":"bundle-1.2"}`
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	layout, _ := readUncheckedBundle(t.TempDir(), path)["layout"].(map[string]any)
	if layout["directory"] != dir {
		t.Errorf("layout directory = %v, wants %s", layout["directory"], dir)
	}
}

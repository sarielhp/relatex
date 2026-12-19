package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sarielhp/relatex/internal/glyphowner"
)

// A bundle's glyph owners are beside it (document.json.gz in an export) or, for the json format's
// own directory, in the export one up; any other directory one up is not the bundle's export.
func TestBundleGlyphOwners(t *testing.T) {
	export := t.TempDir()
	for _, directory := range []string{"json", "other"} {
		if err := os.MkdirAll(filepath.Join(export, directory), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if got := bundleGlyphOwners(filepath.Join(export, "document.json.gz")); got != "" {
		t.Errorf("without glyph owners = %q, want none", got)
	}
	if err := os.WriteFile(filepath.Join(export, glyphowner.File), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{
		filepath.Join(export, "document.json.gz"):       export,
		filepath.Join(export, "json", "document.json"):  export,
		filepath.Join(export, "other", "document.json"): "",
	} {
		if got := bundleGlyphOwners(path); got != want {
			t.Errorf("bundleGlyphOwners(%q) = %q, want %q", path, got, want)
		}
	}
}

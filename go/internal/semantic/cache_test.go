package semantic

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func writeResource(t *testing.T, root, name, content string) {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestResourceCachesAreKeyedByRoot: the KaTeX profile and the Typst layouts are cached per root, so
// two roots never see each other's resources, and concurrent loads are race free.
func TestResourceCachesAreKeyedByRoot(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	writeResource(t, first, "profiles/katex-support.json", `{"commands":["first"],"environments":["firstenv"]}`)
	writeResource(t, second, "profiles/katex-support.json", `{"commands":["second"],"environments":["secondenv"]}`)
	writeResource(t, first, "lib/relatex/math_layout.typ", "first math")
	writeResource(t, first, "lib/relatex/table_layout.typ", "first table")
	writeResource(t, second, "lib/relatex/math_layout.typ", "second math")
	writeResource(t, second, "lib/relatex/table_layout.typ", "second table")

	var group sync.WaitGroup
	for range 8 {
		group.Go(func() {
			if !loadKaTeX(first).commands["first"] || loadKaTeX(first).commands["second"] {
				t.Error("first root saw the second root's KaTeX profile")
			}
			if !loadKaTeX(second).commands["second"] || loadKaTeX(second).commands["first"] {
				t.Error("second root saw the first root's KaTeX profile")
			}
			if layouts := readLayouts(first); layouts.math != "first math" || layouts.table != "first table" {
				t.Errorf("first root layouts = %+v", layouts)
			}
			if layouts := readLayouts(second); layouts.math != "second math" || layouts.table != "second table" {
				t.Errorf("second root layouts = %+v", layouts)
			}
		})
	}
	group.Wait()
}

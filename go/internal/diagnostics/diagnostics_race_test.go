package diagnostics

import (
	"path/filepath"
	"sync"
	"testing"
)

// raceCodes are shipped entries at distinct levels, one per catalog lookup path.
var raceCodes = []struct{ code, level string }{
	{"input.unsafe", "fatal"}, {"math.unmapped_glyph", "error"}, {"math.untreed", "alert"},
	{"typst.bibliography_literal", "warning"}, {"typst.bibliography_unstyled", "whatever"},
}

// TestConcurrentCatalogLookupAndFormatting: independent collectors share or reload one profile
// and format their own entries concurrently.
func TestConcurrentCatalogLookupAndFormatting(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	profile, err := LoadProfile(root)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			diags := New(profile, nil, false)
			for step := range 25 {
				for _, entry := range raceCodes {
					if got := diags.Level(entry.code, nil); got != entry.level {
						t.Errorf("Level(%q) = %q, want %q", entry.code, got, entry.level)
					}
					diags.Add(entry.code, "same message", nil, Place{Key: "block", Value: "b1"})
				}
				if lines := diags.Lines("whatever"); len(lines) != len(raceCodes) {
					t.Errorf("Lines length = %d, want %d", len(lines), len(raceCodes))
					return
				}
				for _, entry := range raceCodes {
					if got := diags.Counts()[entry.level]; got != int64(step+1) {
						t.Errorf("Counts()[%q] = %v, want %d", entry.level, got, step+1)
					}
				}
			}
			_ = diags.Map()
		})
	}
	wg.Wait()
}

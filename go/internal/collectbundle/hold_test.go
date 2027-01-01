package collectbundle

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// One conversion exports from the bundle while another wants to replace it, and the cache wants to prune it.
func TestAHeldBundleStays(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "bundle")
	mustWrite(t, filepath.Join(dir, ManifestFile), "{}")
	first, err := Hold(dir)
	if err != nil {
		t.Fatal(err)
	}
	second, err := Hold(dir) // two exports read one bundle side by side
	if err != nil {
		t.Fatal(err)
	}
	report, err := PruneLRUWithOptions(root, 0, 0, time.Now().Add(time.Hour))
	if err != nil || report.SkippedActive != 1 {
		t.Fatalf("pruned a bundle in use: %+v %v", report, err)
	}
	replaced := make(chan error, 1)
	go func() { replaced <- WithDirLock(dir, func() error { return os.RemoveAll(dir) }) }()
	first()
	select {
	case <-replaced:
		t.Fatal("replaced a bundle in use")
	case <-time.After(100 * time.Millisecond):
	}
	second()
	if err := <-replaced; err != nil {
		t.Fatal(err)
	}
}

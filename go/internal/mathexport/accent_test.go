package mathexport

import (
	"path/filepath"
	"testing"
)

// The accent font is cached per repository root, never shared between roots.
func TestAccentFaceCachesByRoot(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	face := AccentFace(root)
	if face == "" || AccentFace(root) != face {
		t.Fatal("the accent font face is not stable for one root")
	}
	defer func() {
		if recover() == nil {
			t.Fatal("a missing root reused another root's cached accent font")
		}
	}()
	AccentFace(filepath.Join(root, "internal", "mathexport", "missing-root"))
}

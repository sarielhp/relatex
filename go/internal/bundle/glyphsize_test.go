package bundle

import (
	"testing"
)

func glyphOf(size float64, ink []any) map[string]any {
	quad := []any{0.0, 0.0, 1.0, 0.0, 1.0, 1.0, 0.0, 1.0}
	return map[string]any{"metric_quad": quad, "ink_quad": ink, "baseline": []any{0.0, 0.0}, "size": size}
}

func rejected(glyph map[string]any) (failed bool) {
	defer func() { failed = recover() != nil }()
	validateGlyph(glyphFromRecord(glyph))
	return false
}

// A glyph of size 0 whose ink has no area paints nothing; any other bad size, or a size-0 glyph
// that still has ink, stays invalid.
func TestValidateGlyphSizeZero(t *testing.T) {
	flat := []any{2.0, 3.0, 2.0, 3.0, 2.0, 3.0, 2.0, 3.0}
	area := []any{0.0, 0.0, 1.0, 0.0, 1.0, 1.0, 0.0, 1.0}
	if rejected(glyphOf(0, flat)) {
		t.Fatal("size-0 glyph without ink rejected")
	}
	if !rejected(glyphOf(0, area)) {
		t.Fatal("size-0 glyph with ink accepted")
	}
	if !rejected(glyphOf(-1, flat)) {
		t.Fatal("negative size accepted")
	}
	if rejected(glyphOf(9, area)) {
		t.Fatal("ordinary glyph rejected")
	}
}

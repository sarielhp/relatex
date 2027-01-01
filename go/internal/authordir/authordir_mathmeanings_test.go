package authordir

import (
	"path/filepath"
	"testing"
)

func TestMathMeanings(t *testing.T) {
	if MathMeanings != "relatex/math-meanings.toml" {
		t.Fatalf("MathMeanings = %q, want %q", MathMeanings, "relatex/math-meanings.toml")
	}
	if filepath.Dir(MathMeanings) != Dir {
		t.Fatalf("filepath.Dir(MathMeanings) = %q, want %q", filepath.Dir(MathMeanings), Dir)
	}
}

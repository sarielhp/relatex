package alttext

import (
	"strings"
	"testing"
)

func TestReviewStyleTextareaControlColor(t *testing.T) {
	for _, want := range []string{
		"--control:#767676",
		"--control:#8a8a8a",
		"textarea{width:100%;box-sizing:border-box;font:inherit;color:var(--fg);background:var(--bg);border:1px solid var(--control)}",
	} {
		if !strings.Contains(reviewStyle, want) {
			t.Errorf("reviewStyle missing %q", want)
		}
	}
}

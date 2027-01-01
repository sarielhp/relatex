package a11ylint

import (
	"strings"
	"testing"
)

func TestSaveReviewLinksAfterPatchableSuggestions(t *testing.T) {
	_, _, page, _ := decisionsPaper(t)

	if got := strings.Count(page, `id="save-review"`); got != 1 {
		t.Fatalf("save-review target count = %d, want 1", got)
	}
	if got := strings.Count(page, `</label> <a href="#save-review">Go to the Save button</a>`); got != 2 {
		t.Fatalf("save-review link count outside labels = %d, want 2", got)
	}
}

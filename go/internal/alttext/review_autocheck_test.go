package alttext

import (
	"strings"
	"testing"
)

func TestReviewScriptAutoSelectionNotice(t *testing.T) {
	controls := reviewControls(true) + reviewControls(false)
	if got := strings.Count(controls, `role="status"`); got != 1 {
		t.Fatalf("review controls have %d live regions, want 1", got)
	}
	if !strings.Contains(reviewScript, "var notice='Description selected for saving.';") || !strings.Contains(reviewScript, "notify(notice)") {
		t.Fatal("review script does not announce auto-selection through notify")
	}
}

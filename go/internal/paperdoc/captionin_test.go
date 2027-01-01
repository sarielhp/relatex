package paperdoc

import "testing"

func TestCaptionInSub(t *testing.T) {
	if got := (CaptionIn{Entity: 3, Sub: 2}).Sub; got != 2 {
		t.Fatalf("CaptionIn.Sub = %d, want 2", got)
	}
	var zero CaptionIn
	if zero.Sub != 0 {
		t.Fatalf("zero CaptionIn.Sub = %d, want 0", zero.Sub)
	}
}

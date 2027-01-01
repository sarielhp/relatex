package core

import (
	"slices"
	"testing"
)

// The description of a picture waits for the block after it once, and is not written twice.
func TestDescriptionsWaitForTheCaption(t *testing.T) {
	descriptions := &Descriptions{}
	_, end := descriptions.Block()
	descriptions.Add("a box")
	if left := end(true); len(left) != 0 {
		t.Errorf("left with the picture: %q", left)
	}
	waited, end := descriptions.Block()
	if left := end(false); len(left) != 0 || !slices.Equal(waited, []string{"a box"}) {
		t.Errorf("waiting = %q, left with the caption: %q", waited, left)
	}
	if again, _ := descriptions.Block(); len(again) != 0 {
		t.Errorf("written twice: %q", again)
	}
}

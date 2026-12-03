package reading

import "testing"

// TestSetHelpersIgnoreOddPairs checks that an odd-length variadic call cannot index past
// the end of the pairs slice.
func TestSetHelpersIgnoreOddPairs(t *testing.T) {
	m := map[string]any{}
	setNonNil(m, "a", 1, "dangling")
	if m["a"] != 1 {
		t.Fatalf("setNonNil kept %v, want a=1", m)
	}
	if len(m) != 1 {
		t.Fatalf("setNonNil wrote %d keys, want 1: %v", len(m), m)
	}

	empty := map[string]any{}
	setNonEmpty(empty, "b", "x", "dangling")
	if empty["b"] != "x" {
		t.Fatalf("setNonEmpty kept %v, want b=x", empty)
	}
	if len(empty) != 1 {
		t.Fatalf("setNonEmpty wrote %d keys, want 1: %v", len(empty), empty)
	}
}

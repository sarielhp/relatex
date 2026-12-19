package main

import "testing"

func TestRunHelpExitsCleanly(t *testing.T) {
	if err := run([]string{"--help"}); err != nil {
		t.Fatalf("run(--help) returned error %v, want nil", err)
	}
}

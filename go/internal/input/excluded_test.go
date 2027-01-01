package input

import "testing"

// An output directory that was not given is no excluded directory: made absolute, it would be the current one, often the paper's.
func TestNoPathExcludesNothing(t *testing.T) {
	if got := excludedPaths([]string{"", ""}); len(got) != 0 {
		t.Errorf("excluded %v", got)
	}
}

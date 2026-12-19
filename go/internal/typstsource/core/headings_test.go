package core

import "testing"

// Until the headings unit installs its state, no node is a heading.
func TestDefaultHeadingsKnowNoHeading(t *testing.T) {
	if level, ok := New(DocFacts{}, nil).Headings.Level("h"); ok || level != 0 {
		t.Fatalf("Level = %d, %v", level, ok)
	}
}

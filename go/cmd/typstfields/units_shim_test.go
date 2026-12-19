package main

import "testing"

func TestShimUsesDoNotBlockAPort(t *testing.T) {
	clean := unitSummary{UsesOut: []identifierUse{{Name: "strip", Unit: shimUnit}}}
	if got := unitPortClass(&clean); got != "ember" {
		t.Errorf("a unit using only shims: %s, want ember", got)
	}
	blocked := unitSummary{UsesOut: []identifierUse{{Name: "strip", Unit: shimUnit}, {Name: "pageSetup", Unit: "pagesetup"}}}
	if got := unitPortClass(&blocked); got != "split-or-claude" {
		t.Errorf("a unit using another unit's type: %s, want split-or-claude", got)
	}
}

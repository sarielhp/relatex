package roles

import (
	"slices"
	"sync"
	"testing"
)

// TestConcurrentRoleLookups reads the registry from many workers at once: its name index and
// role list are built once and never written again.
func TestConcurrentRoleLookups(t *testing.T) {
	paragraph, ok := Lookup("paragraph")
	if !ok || paragraph.Name != "paragraph" {
		t.Fatalf("Lookup(paragraph) = %+v, %v", paragraph, ok)
	}
	var wait sync.WaitGroup
	for range 8 {
		wait.Go(func() {
			for range 50 {
				if role, ok := Lookup("paragraph"); !ok || role.Name != "paragraph" {
					t.Errorf("Lookup(paragraph) = %+v, %v", role, ok)
					return
				}
				if _, ok := Lookup("no such role"); ok {
					t.Error("Lookup found an unknown role")
					return
				}
				if _, ok := Lookup(""); ok {
					t.Error("Lookup found the empty name")
					return
				}
				if containers := Documents("container"); len(containers) == 0 || containers[0] != "document" {
					t.Errorf("containers = %v", containers)
					return
				}
				if !slices.Contains(Documents("block"), "paragraph") {
					t.Error("paragraph is no document block")
					return
				}
				if BlockAs("section") != "heading" || BlockAs("") != "" || BlockAs("no such role") != "no such role" {
					t.Errorf("BlockAs = %q, %q, %q", BlockAs("section"), BlockAs(""), BlockAs("no such role"))
					return
				}
				if len(All) == 0 {
					t.Error("the registry is empty")
					return
				}
			}
		})
	}
	wait.Wait()
}

// TestRoleEdgeInputs: an unknown or empty name has no role, an unknown document kind has an empty
// (non-nil) list, and the registry names are unique and non-empty.
func TestRoleEdgeInputs(t *testing.T) {
	if role, ok := Lookup("no such role"); ok || role != (Role{}) {
		t.Errorf("unknown role = %+v, %v", role, ok)
	}
	if got := Documents("no such kind"); got == nil || len(got) != 0 {
		t.Errorf("Documents = %v, want an empty list", got)
	}
	if got := BlockAs(""); got != "" {
		t.Errorf("BlockAs of nothing = %q", got)
	}
	seen := make(map[string]bool, len(All))
	for _, role := range All {
		if role.Name == "" || seen[role.Name] {
			t.Errorf("role name %q is empty or repeated", role.Name)
		}
		seen[role.Name] = true
	}
}

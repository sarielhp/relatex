package tablemodel

import (
	"path/filepath"
	"testing"
)

// TestContractCopiesTheCache: a caller's edits to a contract, at any depth, must not reach the
// cached schema that every later record is validated against.
func TestContractCopiesTheCache(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	name := "table-grid.schema.json"
	first := Contract(root, name)
	first["type"] = "mutated"
	first["properties"].(map[string]any)["preamble"].(map[string]any)["type"] = "number"
	first["required"].([]any)[0] = "mutated"

	second := Contract(root, name)
	if second["type"] != "object" {
		t.Errorf("top-level type = %v, want object", second["type"])
	}
	if got := second["properties"].(map[string]any)["preamble"].(map[string]any)["type"]; got != "string" {
		t.Errorf("nested property type = %v, want string", got)
	}
	if got := second["required"].([]any)[0]; got != "preamble" {
		t.Errorf("nested list entry = %v, want preamble", got)
	}
}

func TestCloneContractPreservesNilContainers(t *testing.T) {
	if got := cloneContract(nil); got != nil {
		t.Errorf("cloneContract(nil) = %#v, want nil", got)
	}
	empty := cloneContract(map[string]any{})
	if empty == nil || len(empty) != 0 {
		t.Errorf("cloneContract(empty) = %#v, want non-nil empty map", empty)
	}

	input := map[string]any{
		"nil_map":     map[string]any(nil),
		"nil_slice":   []any(nil),
		"empty_slice": []any{},
	}
	cloned := cloneContract(input)
	if nilMap, ok := cloned["nil_map"].(map[string]any); !ok || nilMap != nil {
		t.Errorf("nil_map = %#v (ok=%v), want typed nil map[string]any", cloned["nil_map"], ok)
	}
	if nilSlice, ok := cloned["nil_slice"].([]any); !ok || nilSlice != nil {
		t.Errorf("nil_slice = %#v (ok=%v), want typed nil []any", cloned["nil_slice"], ok)
	}
	if emptySlice, ok := cloned["empty_slice"].([]any); !ok || emptySlice == nil || len(emptySlice) != 0 {
		t.Errorf("empty_slice = %#v (ok=%v), want non-nil empty []any", cloned["empty_slice"], ok)
	}
}

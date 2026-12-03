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

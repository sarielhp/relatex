package schema

import (
	"strings"
	"sync"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
)

// TestConcurrentValidateSharesSchema: concurrent readers validate against one shared schema;
// no call may mutate it or observe another call's refusal.
func TestConcurrentValidateSharesSchema(t *testing.T) {
	shared := map[string]any{"type": "object", "required": []any{"name"}, "properties": map[string]any{
		"name": map[string]any{"type": "string", "pattern": "^[0-9a-f]{64}$"},
		"size": map[string]any{"type": "integer", "minimum": int64(1), "maximum": int64(9)}}}
	valid := map[string]any{"name": strings.Repeat("a", 64), "size": int64(3)}
	invalid := map[string]any{"name": "nope", "size": int64(10)}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 100 {
				if !Valid(valid, shared, "$") || Valid(invalid, shared, "$") {
					t.Error("valid record refused or invalid record accepted")
				}
				if err := Check(invalid, shared, "$"); err == nil {
					t.Error("Check accepted an invalid record")
				} else if !strings.Contains(err.Error(), "at $") {
					t.Errorf("refusal does not name the path: %v", err)
				}
			}
		})
	}
	wg.Wait()
}

// TestConcurrentAlternatives: the kind that tells alternatives apart is found once for each list, by whichever reader is first.
func TestConcurrentAlternatives(t *testing.T) {
	kind := func(name string) map[string]any {
		return map[string]any{"required": []any{"kind"}, "properties": map[string]any{"kind": map[string]any{"const": name}}}
	}
	shared := map[string]any{"oneOf": []any{kind("a"), kind("b")}}
	other := map[string]any{"oneOf": []any{kind("c"), kind("d")}}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 100 {
				value := map[string]any{"kind": "b"}
				if !Valid(value, shared, "$") || Valid(value, other, "$") {
					t.Error("alternative not told apart")
				}
			}
		})
	}
	wg.Wait()
}

// TestMalformedSchemaInputs: truncated JSON and unsupported vocabulary are refused, not panics.
func TestMalformedSchemaInputs(t *testing.T) {
	for _, text := range []string{`{"type":`, `{"type":"object"`, `{"type":"object"} trailing`} {
		if _, err := canonjson.Decode(strings.NewReader(text)); err == nil {
			t.Errorf("decoded malformed schema %q", text)
		}
	}
	for _, schema := range []map[string]any{
		{"unsupported": true}, {"type": "object", "pattern": "^.*$"},
		{"type": "no-such-type"}, {"properties": "not an object"}} {
		if err := Check(map[string]any{}, schema, "$"); err == nil {
			t.Errorf("Check accepted malformed schema %#v", schema)
		}
	}
}

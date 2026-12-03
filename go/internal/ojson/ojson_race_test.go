package ojson

import (
	"reflect"
	"strings"
	"sync"
	"testing"
)

// TestConcurrentMarshalPretty races the ordered-JSON writers over shared objects.
func TestConcurrentMarshalPretty(t *testing.T) {
	object := Object{
		{"z", int64(1)},
		{"a", Object{{"nested", true}, {"list", []any{int64(2), "x", nil}}}},
		{"m", map[string]any{"b": int64(3), "a": "y"}},
	}
	document := `{"z":1,"a":{"nested":true,"list":[2,"x",null]},"m":{"b":3,"a":"y"}}`
	compact, pretty := string(Marshal(object)), string(Pretty(object))
	var wait sync.WaitGroup
	for range 8 {
		wait.Go(func() {
			for range 50 {
				if got := string(Marshal(object)); got != compact {
					t.Errorf("Marshal = %q, want %q", got, compact)
					return
				}
				if got := string(Pretty(object)); got != pretty {
					t.Errorf("Pretty = %q, want %q", got, pretty)
					return
				}
				decoded, err := Decode(strings.NewReader(document))
				if err != nil || !reflect.DeepEqual(Plain(decoded), Plain(object)) {
					t.Errorf("Decode = %v, %v", decoded, err)
					return
				}
			}
		})
	}
	wait.Wait()
}

func TestDecodeAdversarialInputs(t *testing.T) {
	for _, input := range []string{
		`{"a": [1,`, `{"a" 1}`, `{"a":1} trailing`, `NaN`, `"a\q"`, `"a`, ``,
		strings.Repeat("[", 20000) + strings.Repeat("]", 20000),
	} {
		if _, err := Decode(strings.NewReader(input)); err == nil {
			t.Errorf("Decode(%.40q) succeeded, want an error", input)
		}
	}
	value, err := Decode(strings.NewReader(`-123456789012345678901234567890`))
	if err != nil || string(Marshal(value)) != "-123456789012345678901234567890" {
		t.Fatalf("huge integer = %q, %v", Marshal(value), err)
	}
}

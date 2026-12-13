package accessibility

import (
	"bytes"
	"encoding/json"
	"reflect"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/reportclone"
	"github.com/sarielhp/relatex/internal/stagefail"
)

// JSONFields contains extension fields and fields whose original wire type differs from the schema.
// Caller-supplied structs are stored as their JSON projections.
type JSONFields map[string]any

func (f JSONFields) clone() JSONFields { return snapshot(f) }

func (f JSONFields) record() map[string]any {
	if f == nil {
		return map[string]any{}
	}
	return f.clone()
}

func snapshot[T any](value T) T {
	return reportclone.Clone(value, func(v any) (any, bool) {
		if structExtension(reflect.TypeOf(v)) {
			return extensionJSON(v), true
		}
		return nil, false
	})
}

// Struct fields promoted from private embeddings and custom marshalers are visible to
// encoding/json even when reflection cannot copy the state behind them.
func extensionJSON(value any) any {
	data, err := json.Marshal(value)
	if err != nil {
		stagefail.Fail("encode accessibility extension: %v", err)
	}
	owned, err := canonjson.Decode(bytes.NewReader(data))
	if err != nil {
		stagefail.Fail("decode accessibility extension: %v", err)
	}
	return owned
}

// A typed container of structs must be normalized as a whole so its elements can
// become JSON objects. Named container types can be recursive.
func structExtension(t reflect.Type) bool {
	if t == nil {
		return false
	}
	seen := map[reflect.Type]bool{}
	for !seen[t] {
		switch t.Kind() {
		case reflect.Struct:
			return true
		case reflect.Interface:
			return t.NumMethod() != 0
		case reflect.Map, reflect.Slice, reflect.Array, reflect.Pointer:
			seen[t] = true
			t = t.Elem()
		default:
			return false
		}
	}
	return false
}

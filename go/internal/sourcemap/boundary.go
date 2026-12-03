package sourcemap

import (
	"fmt"
	"reflect"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/stagefail"
)

func refusal(format string, args ...any) error {
	return stagefail.Failure{Message: fmt.Sprintf(format, args...)}
}

func missing(key string) error {
	return stagefail.Failure{Message: fmt.Sprintf("key not found: %q", key), Lookup: true}
}

func outside(index, length int) error {
	return stagefail.Failure{Message: fmt.Sprintf("index %d outside of array bounds: %d...%d", index, -length, length), Lookup: true}
}

// jsonReader retains the first shape error while reading one schema record in
// the order prescribed by its reader or validator.
type jsonReader struct{ err error }

func (r *jsonReader) field(object map[string]any, key string) any {
	value, ok := object[key]
	if !ok && r.err == nil {
		r.err = missing(key)
	}
	return value
}

func readValue[T any](r *jsonReader, value any, want string) T {
	typed, ok := value.(T)
	if !ok && r.err == nil {
		r.err = refusal("expected %s, got %T", want, value)
	}
	return typed
}

func (r *jsonReader) object(value any) map[string]any {
	return readValue[map[string]any](r, value, "an object")
}

func (r *jsonReader) array(value any) []any {
	return readValue[[]any](r, value, "an array")
}

func (r *jsonReader) string(value any) string {
	return readValue[string](r, value, "a string")
}

func (r *jsonReader) integer(value any) int64 {
	return readValue[int64](r, value, "an integer")
}

func (r *jsonReader) at(list []any, index int) any {
	if index < 0 || index >= len(list) {
		if r.err == nil {
			r.err = outside(index, len(list))
		}
		return nil
	}
	return list[index]
}

// key guards the scalar identity comparisons used by the older wire formats.
// Keep the wire type as part of identity, including the integer/float distinction.
// An empty lookup historically reported the key error before hashing.
func (r *jsonReader) key(value any, emptyLookup bool) any {
	if value != nil && !reflect.ValueOf(value).Comparable() {
		if r.err == nil {
			if emptyLookup {
				r.err = fmt.Errorf("hash of unhashable type: %T", value)
			} else {
				r.err = fmt.Errorf("runtime error: hash of unhashable type %T", value)
			}
		}
		return nil
	}
	return value
}

func (r *jsonReader) equal(left, right any) bool {
	if reflect.TypeOf(left) == reflect.TypeOf(right) && left != nil && !reflect.ValueOf(left).Comparable() {
		if r.err == nil {
			r.err = fmt.Errorf("runtime error: comparing uncomparable type %T", left)
		}
		return false
	}
	return left == right
}

func (r *jsonReader) records(value any) []map[string]any {
	rows := r.array(value)
	result := make([]map[string]any, len(rows))
	for index, row := range rows {
		result[index] = r.object(row)
		if r.err != nil {
			return nil
		}
	}
	return result
}

// canonicalEqual uses the canonical comparison rules while handling malformed
// in-memory values that a JSON parser could never produce.
func (r *jsonReader) canonicalEqual(left, right any) bool {
	switch value := left.(type) {
	case map[string]any:
		other, ok := right.(map[string]any)
		return ok && r.equalObjects(value, other)
	case []any:
		other, ok := right.([]any)
		if !ok || len(value) != len(other) {
			return false
		}
		for index, item := range value {
			if !r.canonicalEqual(item, other[index]) {
				return false
			}
		}
		return true
	}
	if _, numeric := canonjson.AsNumber(left); numeric {
		return canonjson.Equal(left, right)
	}
	return r.equal(left, right)
}

func (r *jsonReader) equalObjects(left, right map[string]any) bool {
	if len(left) != len(right) {
		return false
	}
	for key, value := range left {
		other, ok := right[key]
		if !ok || !r.canonicalEqual(value, other) {
			return false
		}
	}
	return true
}

// Map encodes the legacy span at the JSON boundary.
func (s LiteralSpan) Map() map[string]any {
	return map[string]any{"line": s.Line, "characters": jsonArray(s.Characters[:]), "byte_offsets": jsonArray(s.ByteOffsets[:])}
}

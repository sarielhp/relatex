package bundle

import (
	"maps"
	"slices"

	"github.com/sarielhp/relatex/internal/fontmodel"
	"github.com/sarielhp/relatex/internal/stagefail"
)

// object is the canonical JSON wire type, also used for open extension records
// owned by another schema. Bundle records only change it through their adapters.
type object = map[string]any

// field preserves the original wire value, including absent, null and zero.
// Readers check the type when they consume a field. A codec that only needs SVG
// and glyphs need not validate the rest of the page, or normalize its numbers.
type field[T any] struct {
	raw     any
	key     string
	present bool
}

func readField[T any](record object, key string) field[T] {
	value, present := record[key]
	return field[T]{raw: value, key: key, present: present}
}

func (f field[T]) typed() (T, bool) {
	value, ok := f.raw.(T)
	return value, ok
}

func (f field[T]) required() T {
	if !f.present {
		stagefail.LookupFail(f.key)
	}
	switch any(*new(T)).(type) {
	case string:
		return requireTyped[T](f.raw, "a string")
	case int64:
		return requireTyped[T](f.raw, "an integer")
	case object:
		return requireTyped[T](f.raw, "an object")
	case []any:
		return requireTyped[T](f.raw, "an array")
	default:
		panic("unsupported bundle field type")
	}
}

func (f field[T]) requireValue() any {
	if !f.present {
		stagefail.LookupFail(f.key)
	}
	return f.raw
}

func (f *field[T]) set(value T) { f.raw, f.present = value, true }
func (f *field[T]) clear()      { f.raw, f.present = nil, false }

func (f field[T]) write(record object) {
	if f.present {
		record[f.key] = f.raw
		return
	}
	delete(record, f.key)
}

func sameKeys(m object, names []string) bool {
	if len(m) != len(names) {
		return false
	}
	for _, name := range names {
		if _, ok := m[name]; !ok {
			return false
		}
	}
	return true
}

func fetch(m object, key string) any { return readField[any](m, key).requireValue() }

func requireTyped[T any](v any, label string) T {
	typed, ok := v.(T)
	if !ok {
		fail("expected %s, got %T", label, v)
	}
	return typed
}

func fetchMap(m object, key string) object    { return readField[object](m, key).required() }
func fetchList(m object, key string) []any    { return readField[[]any](m, key).required() }
func fetchString(m object, key string) string { return readField[string](m, key).required() }
func asMap(v any) object                      { return requireTyped[object](v, "an object") }
func asList(v any) []any                      { return requireTyped[[]any](v, "an array") }

func sortedKeys[V any](m map[string]V) []string { return slices.Sorted(maps.Keys(m)) }

func without(m object, keys ...string) object {
	result := maps.Clone(m)
	for _, key := range keys {
		delete(result, key)
	}
	return result
}

// cloneJSON detaches an exported wire view, retaining the canonical encoder's
// scalar types and Go's distinction between nil and empty containers.
func cloneJSON(value any) any {
	switch value := value.(type) {
	case object:
		return cloneObject(value)
	case []any:
		return cloneArray(value)
	default:
		return fontmodel.CloneValue(value)
	}
}

func cloneArray(items []any) []any {
	result := slices.Clone(items)
	for i, item := range items {
		result[i] = cloneJSON(item)
	}
	return result
}

func cloneObject(record object) object {
	result := maps.Clone(record)
	for key, value := range record {
		result[key] = cloneJSON(value)
	}
	return result
}

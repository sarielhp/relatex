package html

import (
	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/stagefail"
)

func fail(format string, args ...any)    { stagefail.Fail(format, args...) }
func failLookup(key string)              { panic(stagefail.Failure{Message: "key not found: " + key, Lookup: true}) }
func failIndex()                         { panic(stagefail.Failure{Message: "index outside of array bounds", Lookup: true}) }
func toS(value any) string               { return ojson.ToS(value) }
func numberOf(value any) (float64, bool) { return canonjson.AsNumber(value) }
func equalValues(left, right any) bool   { return canonjson.Equal(left, right) }
func fetch(m map[string]any, key string) any {
	value, ok := m[key]
	if !ok {
		stagefail.LookupFail(key)
	}
	return value
}
func fetchOr(m map[string]any, key string, d any) any {
	if value, ok := m[key]; ok {
		return value
	}
	return d
}
func fetchString(m map[string]any, key string) string {
	value := fetch(m, key)
	text, ok := value.(string)
	if !ok {
		stagefail.Fail("expected a string, got %T", value)
	}
	return text
}
func fetchInt(m map[string]any, key string) int64 {
	value := fetch(m, key)
	number, ok := value.(int64)
	if !ok {
		stagefail.Fail("expected an integer, got %T", value)
	}
	return number
}
func fetchList(m map[string]any, key string) []any         { return asList(fetch(m, key)) }
func fetchMap(m map[string]any, key string) map[string]any { return asMap(fetch(m, key)) }
func asMap(value any) map[string]any {
	m, ok := value.(map[string]any)
	if !ok {
		stagefail.Fail("expected an object, got %T", value)
	}
	return m
}
func asList(value any) []any {
	list, ok := value.([]any)
	if !ok {
		stagefail.Fail("expected an array, got %T", value)
	}
	return list
}
func listOf(value any) []any {
	if value == nil {
		return []any{}
	}
	if list, ok := value.([]any); ok {
		return list
	}
	if m, ok := value.(map[string]any); ok && len(m) == 0 {
		return []any{}
	}
	return asList(value)
}

func mustString(value *string, key string) string {
	if value == nil {
		failLookup(rubyInspect(key))
	}
	return *value
}

func mustInt(value *int64, key string) int64 {
	if value == nil {
		failLookup(rubyInspect(key))
	}
	return *value
}

func dimValue(value *int64, extra map[string]any, key string) any {
	if value != nil {
		return *value
	}
	return fetch(extra, key)
}

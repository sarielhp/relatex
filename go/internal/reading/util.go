// Package reading is the Go port of Relatex::ReadingEvidence: one ordered view of the
// retained scalar slots of the record stream, as blocks of spans, with the targets labels
// name and the diagnostics of what the reading could not place.
package reading

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/stagefail"
)

func expectMap(v any) map[string]any {
	m, ok := v.(map[string]any)
	if !ok {
		fail("expected an object, got %T", v)
	}
	return m
}

func expectInt(v any) int64 {
	n, ok := v.(int64)
	if !ok {
		fail("expected an integer, got %T", v)
	}
	return n
}

func sameKeys(m map[string]any, names []string) bool {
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

func truthy(value any) bool { return value != nil && value != false }

func push(block *Block, span *Span) {
	block.Content = append(block.Content, span)
}

func positive(value any) bool {
	number, ok := numberOf(value)
	if !ok {
		fail("undefined method 'positive?' for %T", value)
	}
	return number > 0
}

func less(left, right any) bool {
	ordered, err := orderedNumbers(left, right)
	if err != nil {
		panic(err)
	}
	return ordered
}

func orderedNumbers(left, right any) (bool, error) {
	a, ok := numberOf(left)
	b, isNumber := numberOf(right)
	if !ok || !isNumber {
		return false, failure("comparison of %T with %T failed", left, right)
	}
	return a < b, nil
}

// union is Array#| for one value.
func union(list []any, value any) []any {
	for _, item := range list {
		if equalValues(item, value) {
			return list
		}
	}
	return append(list, value)
}

func includes(list []any, value any) bool {
	for _, item := range list {
		if equalValues(item, value) {
			return true
		}
	}
	return false
}

func failure(format string, args ...any) stagefail.Failure {
	return stagefail.Failure{Message: fmt.Sprintf(format, args...)}
}

func missingField(key string) stagefail.Failure {
	return stagefail.Failure{Message: fmt.Sprintf("key not found: %q", key), Lookup: true}
}

func missingIdentity(key any) stagefail.Failure {
	return stagefail.Failure{Message: "key not found: " + toS(key), Lookup: true}
}

func fail(format string, args ...any)    { stagefail.Fail(format, args...) }
func equalValues(left, right any) bool   { return canonjson.Equal(left, right) }
func numberOf(value any) (float64, bool) { return canonjson.AsNumber(value) }
func toS(value any) string               { return ojson.ToS(value) }
func stripSpace(text string) string      { return strings.Trim(text, " \t\n\v\f\r\x00") }
func asInt(value any) int64              { return expectInt(value) }

func sameLabelWithoutSeq(a, b *LabelRecord) bool {
	if a.Raw != nil && b.Raw != nil {
		return reflect.DeepEqual(withoutSeqMap(a.Raw), withoutSeqMap(b.Raw))
	}
	ac, bc := *a, *b
	ac.Seq, bc.Seq = nil, nil
	return reflect.DeepEqual(ac, bc)
}

func withoutSeqMap(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		if k != "seq" {
			out[k] = v
		}
	}
	return out
}

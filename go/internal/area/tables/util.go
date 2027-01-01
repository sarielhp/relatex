package tables

import (
	"fmt"
	"math"
	"slices"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

const rubySpace = " \t\n\v\f\r\x00"

func requireType[T any](value any, kind string) T {
	typed, ok := value.(T)
	if !ok {
		fail("expected %s, got %T", kind, value)
	}
	return typed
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

// indexError is Ruby's IndexError (Array#fetch outside the array): unlike KeyError, the
// table evidence does not rescue it, so it is not a stagefail.Failure.
type indexError struct{ message string }

func (e indexError) Error() string { return e.message }

// fetchIndex is Array#fetch(i), raising IndexError.
func fetchIndex[T any](list []T, index int64) T {
	if index < 0 {
		index += int64(len(list))
	}
	if index < 0 || index >= int64(len(list)) {
		panic(indexError{fmt.Sprintf("index %d outside of array bounds: %d...%d", index, -len(list), len(list))})
	}
	return list[index]
}

// key is a Ruby Hash key for JSON values: values that are eql? share it (1 and 1.0 do not).
func key(values ...any) string {
	bytes, err := canonjson.Marshal(values)
	if err != nil {
		fail("%v", err)
	}
	return string(bytes)
}

func truthy(value any) bool { return value != nil && value != false }

func isInt(value any) bool {
	_, ok := value.(int64)
	return ok
}

// number is a numeric value as a float64; anything else is Ruby's TypeError.
func number(value any) float64 {
	result, ok := numberOf(value)
	if !ok {
		fail("%s can't be coerced into Integer", tablemodel.Inspect(value))
	}
	return result
}

// add, sub and the comparisons are Ruby's numeric operators: Integer with Integer stays an
// Integer, anything with a Float is a Float.
func add(left, right any) any {
	a, aInt := left.(int64)
	b, bInt := right.(int64)
	if aInt && bInt {
		return a + b
	}
	return number(left) + number(right)
}

func sub(left, right any) any {
	a, aInt := left.(int64)
	b, bInt := right.(int64)
	if aInt && bInt {
		return a - b
	}
	return number(left) - number(right)
}

func less(left, right any) bool { return number(left) < number(right) }

func positive(value any) bool { return number(value) > 0 }

func isZero(value any) bool { return number(value) == 0 }

// half is value / 2: floor division for an Integer, as Ruby divides.
func half(value any) any {
	if integer, ok := value.(int64); ok {
		return floorDiv(integer, 2)
	}
	return number(value) / 2
}

func floorDiv(value, divisor int64) int64 {
	quotient := value / divisor
	if (value%divisor != 0) && ((value < 0) != (divisor < 0)) {
		quotient--
	}
	return quotient
}

// maximum and minimum are Array#max and #min: the first of equal extremes; nil when empty.
func maximum(values []any) any {
	var result any
	for _, value := range values {
		if result == nil || number(value) > number(result) {
			result = value
		}
	}
	return result
}

func minimum(values []any) any {
	var result any
	for _, value := range values {
		if result == nil || number(value) < number(result) {
			result = value
		}
	}
	return result
}

// fdivRound is Integer#fdiv then Float#round: the nearest Integer, halves away from zero.
func fdivRound(value any, divisor int) int64 {
	return int64(math.Round(number(value) / float64(divisor)))
}

func compareNumbers(a, b any) int {
	x, y := number(a), number(b)
	switch {
	case x < y:
		return -1
	case x > y:
		return 1
	}
	return 0
}

// compareLists is Array#<=> on lists of numbers.
func compareLists(a, b []any) int {
	for index := 0; index < len(a) && index < len(b); index++ {
		if order := compareNumbers(a[index], b[index]); order != 0 {
			return order
		}
	}
	return len(a) - len(b)
}

// contains is Array#include? (==).
func contains(list []any, value any) bool {
	return slices.ContainsFunc(list, func(item any) bool { return equalValues(item, value) })
}

// containsEql is include? with eql? (Array#uniq's equality): 1 and 1.0 differ.
func containsEql(list []any, value any) bool {
	target := key(value)
	for _, item := range list {
		if key(item) == target {
			return true
		}
	}
	return false
}

func abs(value float64) float64 {
	if value < 0 {
		return -value
	}
	return value
}

func number64(value any) int64 {
	integer, ok := value.(int64)
	if !ok {
		fail("no implicit conversion of %s into Integer", tablemodel.Inspect(value))
	}
	return integer
}

// toI is #to_i on a count that may be missing.
func toI(value any) int64 {
	switch typed := value.(type) {
	case nil:
		return 0
	case int64:
		return typed
	}
	return int64(number(value))
}

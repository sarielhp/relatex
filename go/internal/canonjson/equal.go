package canonjson

import "math"

// AsNumber returns a numeric value as a float64 and whether it is numeric.
func AsNumber(value any) (float64, bool) {
	switch typed := value.(type) {
	case int64:
		return float64(typed), true
	case Float:
		return float64(typed), true
	case float64:
		return typed, true
	case int:
		return float64(typed), true
	}
	return 0, false
}

// IsInt reports whether a value is a Ruby Integer (of any size).
func IsInt(value any) bool {
	switch value.(type) {
	case int64, Integer:
		return true
	}
	return false
}

// PositiveInt reports whether a value is an Integer above zero.
func PositiveInt(value any) bool {
	number, ok := value.(int64)
	if ok {
		return number > 0
	}
	big, ok := value.(Integer)
	return ok && big[0] != '-'
}

// Equal is Ruby's == on JSON values: numbers compare by value (1 == 1.0), objects and
// arrays element by element.
func Equal(left, right any) bool {
	if a, ok := AsNumber(left); ok {
		b, isNumber := AsNumber(right)
		return isNumber && a == b && !math.IsNaN(a)
	}
	switch typed := left.(type) {
	case map[string]any:
		other, ok := right.(map[string]any)
		return ok && equalMaps(typed, other)
	case []any:
		other, ok := right.([]any)
		return ok && equalLists(typed, other)
	}
	return left == right
}

func equalMaps(left, right map[string]any) bool {
	if len(left) != len(right) {
		return false
	}
	for key, value := range left {
		other, ok := right[key]
		if !ok || !Equal(value, other) {
			return false
		}
	}
	return true
}

func equalLists(left, right []any) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if !Equal(left[index], right[index]) {
			return false
		}
	}
	return true
}

package notes

import (
	"bytes"
	"reflect"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/printtree"
)

// StyleRef holds an owned JSON style. Its zero value represents a nil style.
type StyleRef struct {
	style *styleValue
}

type styleValue struct {
	raw any
}

func styleRef(value any) StyleRef {
	if value == nil {
		return StyleRef{}
	}
	return StyleRef{style: &styleValue{raw: value}}
}

func (s StyleRef) value() any {
	if s.style == nil {
		return nil
	}
	return s.style.raw
}

// MarshalJSON encodes the style value.
func (s StyleRef) MarshalJSON() ([]byte, error) {
	return canonjson.Marshal(styleJSONValue(s.value()))
}

func styleJSONValue(value any) any {
	switch v := value.(type) {
	case map[string]any:
		if v == nil {
			return nil
		}
		object := make(map[string]any, len(v))
		for key, item := range v {
			object[key] = styleJSONValue(item)
		}
		return object
	case []any:
		if v == nil {
			return nil
		}
		items := make([]any, len(v))
		for index, item := range v {
			items[index] = styleJSONValue(item)
		}
		return items
	default:
		return value
	}
}

// UnmarshalJSON replaces the style with the decoded value.
func (s *StyleRef) UnmarshalJSON(data []byte) error {
	value, err := canonjson.Decode(bytes.NewReader(data))
	if err != nil {
		return err
	}
	*s = styleRef(value)
	return nil
}

func (s StyleRef) equal(other StyleRef) bool {
	left, right := s.value(), other.value()
	a, aNumeric := styleNumber(left)
	b, bNumeric := styleNumber(right)
	if aNumeric && bNumeric {
		return a == b
	}
	return reflect.DeepEqual(left, right)
}

// StyleRecords translates opaque JSON style values at the reading boundary.
type StyleRecords struct{}

// Intern makes an independent copy of the style value.
func (s *StyleRecords) Intern(value any) StyleRef {
	return styleRef(copyJSON(value))
}

func (s *StyleRecords) record(style StyleRef) any {
	return copyJSON(style.value())
}

func copyJSON(value any) any {
	switch v := value.(type) {
	case map[string]any:
		return copyJSONObject(v)
	case []any:
		if v == nil {
			return v
		}
		result := make([]any, len(v))
		for index, item := range v {
			result[index] = copyJSON(item)
		}
		return result
	}
	return value
}

func copyJSONObject(value map[string]any) map[string]any {
	if value == nil {
		return nil
	}
	result := make(map[string]any, len(value))
	for key, item := range value {
		result[key] = copyJSON(item)
	}
	return result
}

func treeContext(entity printtree.Entity) (int64, bool) {
	switch value := entity.Info["context"].(type) {
	case int64:
		return value, true
	case float64:
		return int64(value), value == float64(int64(value))
	case int:
		return int64(value), true
	}
	return 0, false
}

func styleNumber(value any) (float64, bool) {
	switch typed := value.(type) {
	case int64:
		return float64(typed), true
	case canonjson.Float:
		return float64(typed), true
	case float64:
		return typed, true
	}
	return 0, false
}

// smaller: both sizes are recorded and this one is the smaller.
func (s StyleRef) smaller(than StyleRef) bool {
	own, known := s.size()
	other, compared := than.size()
	return known && compared && own < other
}

func (s StyleRef) size() (int64, bool) {
	if s.style == nil {
		return 0, false
	}
	record, _ := s.style.raw.(map[string]any)
	size, ok := record["size_sp"].(int64)
	return size, ok
}

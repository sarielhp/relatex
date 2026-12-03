package paperdoc

import (
	"fmt"
	"strconv"

	"github.com/sarielhp/relatex/internal/canonjson"
)

// PaperError is a paper document construction or validation failure.
type PaperError struct {
	Message string
	Lookup  bool
}

// Error returns the failure message.
func (e PaperError) Error() string { return e.Message }

func fail(format string, args ...any) {
	panic(PaperError{Message: fmt.Sprintf(format, args...)})
}

func lookupFail(message string) {
	panic(PaperError{Message: message, Lookup: true})
}

// incomplete wraps Lookup failures inside a construction or validation pass.
func incomplete(prefix string) {
	recovered := recover()
	if recovered == nil {
		return
	}
	if failure, ok := recovered.(PaperError); ok && failure.Lookup {
		panic(PaperError{Message: prefix + failure.Message})
	}
	panic(recovered)
}

func asMap(value any) map[string]any {
	m, ok := value.(map[string]any)
	if !ok {
		fail("expected an object, got %T", value)
	}
	return m
}

func asString(value any) string {
	text, ok := value.(string)
	if !ok {
		fail("expected a string, got %T", value)
	}
	return text
}

func asInt(value any) int64 {
	number, ok := value.(int64)
	if !ok {
		fail("expected an integer, got %T", value)
	}
	return number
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

func toS(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return typed
	case int64:
		return strconv.FormatInt(typed, 10)
	case int:
		return strconv.Itoa(typed)
	case bool:
		return strconv.FormatBool(typed)
	case canonjson.Integer:
		return string(typed)
	case canonjson.Float:
		return strconv.FormatFloat(float64(typed), 'g', -1, 64)
	case float64:
		return strconv.FormatFloat(typed, 'g', -1, 64)
	}
	return inspectKey(value)
}

// inspectKey formats a lookup key as JSON ("nil" when unencodable).
func inspectKey(value any) string {
	bytes, err := canonjson.Marshal(value)
	if err != nil {
		return "nil"
	}
	return string(bytes)
}

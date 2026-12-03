package pipeline

import (
	"errors"
	"fmt"
	"strings"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/stagefail"
)

func fail(format string, args ...any) { stagefail.Fail(format, args...) }
func lookupFail(message string)       { panic(stagefail.Failure{Message: message, Lookup: true}) }
func equalValues(a, b any) bool       { return canonjson.Equal(a, b) }

func asMap(v any) map[string]any {
	m, ok := v.(map[string]any)
	if !ok {
		stagefail.Fail("expected an object, got %T", v)
	}
	return m
}

func asList(v any) []any {
	list, ok := v.([]any)
	if !ok {
		stagefail.Fail("expected an array, got %T", v)
	}
	return list
}

func asString(v any) string {
	s, ok := v.(string)
	if !ok {
		stagefail.Fail("expected a string, got %T", v)
	}
	return s
}

func fetch(m map[string]any, key string) any {
	v, ok := m[key]
	if !ok {
		stagefail.LookupFail(key)
	}
	return v
}

func fetchMap(m map[string]any, key string) map[string]any { return asMap(fetch(m, key)) }
func fetchList(m map[string]any, key string) []any         { return asList(fetch(m, key)) }
func fetchString(m map[string]any, key string) string      { return asString(fetch(m, key)) }
func fetchInt(m map[string]any, key string) int64 {
	v := fetch(m, key)
	n, ok := v.(int64)
	if !ok {
		stagefail.Fail("expected an integer, got %T", v)
	}
	return n
}

func toS(v any) string              { return ojson.ToS(v) }
func stripText(s string) string     { return strings.Trim(s, " \t\n\v\f\r\x00") }
func inspectString(s string) string { return ojson.InspectString(s) }

// recovered turns a failure into the error Convert returns.
func recovered(err *error) {
	value := recover()
	if value == nil {
		return
	}
	if failure, ok := value.(stagefail.Failure); ok {
		*err = failure
		return
	}
	if failure, ok := value.(error); ok {
		*err = failure
		return
	}
	panic(value)
}

func isFailureOrError(value any) bool {
	if _, ok := value.(stagefail.Failure); ok {
		return true
	}
	_, ok := value.(error)
	return ok
}

// stageValue passes a typed result into the pipeline, retaining the error class used in stage receipts.
func stageValue[T any](value T, err error) T {
	if err != nil {
		raiseReconcileError(err)
	}
	return value
}

// raiseReconcileError restores the trace panic before the stage writes its receipt.
func raiseReconcileError(err error) {
	if argument, ok := errors.AsType[stagefail.ReturnedArgumentError](err); ok {
		panic(argument.ArgumentError)
	}
	panic(err)
}

// failureText reports whether a recovered value is a Relatex::Failure (Ruby's rescue Failure) and its message.
func failureText(value any) (string, bool) {
	if failure, ok := value.(stagefail.Failure); ok {
		return failure.Message, true
	}
	if err, isError := value.(error); isError {
		if wrapped, ok := errors.AsType[stagefail.Failure](err); ok {
			return wrapped.Message, true
		}
	}
	return "", false
}

// failureMessage is a failure's message as Ruby's e.message prints it.
func failureMessage(value any) string {
	if failure, ok := value.(stagefail.Failure); ok {
		return failure.Message
	}
	if err, ok := value.(error); ok {
		return err.Error()
	}
	return fmt.Sprint(value)
}

// failureClass is the class Ruby names for a failure in a receipt.
func failureClass(value any) string {
	if failure, ok := value.(stagefail.Failure); ok {
		if failure.Lookup {
			return "KeyError"
		}
		return "Relatex::Failure"
	}
	return fmt.Sprintf("%T", value)
}

// rejected is the reason an entry or a previous stage is not reused.
func rejected(prefix string, value any) string {
	if failure, ok := value.(stagefail.Failure); ok {
		return prefix + failure.Message
	}
	if err, ok := value.(error); ok {
		return prefix + err.Error()
	}
	panic(value)
}

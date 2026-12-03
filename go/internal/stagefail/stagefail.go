// Package stagefail holds the stage failure panic types (Failure and ArgumentError) and their
// boundary recovery, shared across the pipeline without pulling in dynamic rec map helpers.
package stagefail

import "fmt"

// Failure is a rejected input or stage invariant failure, with its message.
// Lookup marks failures raised for a missing key or out-of-bounds index; some callers wrap only those.
type Failure struct {
	Message string
	Lookup  bool
}

func (f Failure) Error() string { return f.Message }

// ArgumentError is an invalid-argument or missing-attribute failure raised while reading a trace or proof;
// unlike Failure, only callers that rescue it turn it into a Failure.
type ArgumentError struct{ Message string }

// ReturnedArgumentError carries the original panic across an error-returning boundary.
type ReturnedArgumentError struct{ ArgumentError }

func (a ReturnedArgumentError) Error() string { return a.Message }

// Fail stops the current stage with a Failure.
func Fail(format string, args ...any) {
	panic(Failure{Message: fmt.Sprintf(format, args...)})
}

// Recover turns a Failure panic into *err; any other panic continues.
func Recover(err *error) { Handle(recover(), err) }

// Handle turns a recovered Failure panic into *err; any other non-nil value is re-panicked.
// Deferred wrappers in other packages (such as rec.Recover) call recover() directly and pass it here.
func Handle(recovered any, err *error) {
	if recovered == nil {
		return
	}
	failure, ok := recovered.(Failure)
	if !ok {
		panic(recovered)
	}
	*err = failure
}

// RaiseArgument panics with an ArgumentError.
func RaiseArgument(format string, args ...any) {
	panic(ArgumentError{Message: fmt.Sprintf(format, args...)})
}

// LookupFail panics with a Lookup Failure for a missing key.
func LookupFail(key string) {
	panic(Failure{Message: fmt.Sprintf("key not found: %q", key), Lookup: true})
}

// IndexFail panics with a Lookup Failure for an out-of-bounds slice index.
func IndexFail(index, length int) {
	panic(Failure{Message: fmt.Sprintf("index %d outside of array bounds: %d...%d", index, -length, length), Lookup: true})
}

// RecoverError returns a stage's refusal or dependency error with its concrete type.
// Argument errors retain their distinct receipt classification across the boundary.
func RecoverError(err *error) {
	switch failure := recover().(type) {
	case nil:
	case error:
		*err = failure
	case ArgumentError:
		*err = ReturnedArgumentError{ArgumentError: failure}
	default:
		*err = fmt.Errorf("%v", failure)
	}
}

package texsandbox

import "github.com/sarielhp/relatex/internal/stagefail"

// Failure is a refusal from the TeX sandbox or toolchain.
type Failure struct{ error }

func (f Failure) Unwrap() error { return f.error }

// Recover returns a TeX or stage refusal to a caller that uses errors.
func Recover(err *error) {
	recovered := recover()
	if failure, ok := recovered.(Failure); ok {
		*err = failure
		return
	}
	stagefail.Handle(recovered, err)
}

package authormath

import (
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/texsandbox"
)

// ReadInspection decodes the observed source locations, macros and math occurrences.
func ReadInspection(data map[string]any) (_ Inspection, err error) {
	defer recoverMath(&err)
	return decodeInspection(data), nil
}

// VerifySource verifies the located TeX and returns a refused verification run as an error.
func VerifySource(nodes []*MathNode, macros map[string]Macro, packages []string, root, work, engine string) (err error) {
	defer recoverMath(&err)
	verify(nodes, macros, packages, root, work, engine)
	return nil
}

type referenceError string

func (e referenceError) Error() string { return string(e) }

func (e referenceError) RuntimeError() {}

func recoverMath(err *error) {
	recovered := recover()
	switch failure := recovered.(type) {
	case texsandbox.Failure:
		*err = failure
	case referenceError:
		*err = failure
	default:
		stagefail.Handle(recovered, err)
	}
}

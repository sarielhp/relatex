package stream

import (
	"strings"

	"github.com/sarielhp/relatex/internal/stagefail"
)

func validateMathProvenance(header, record map[string]any, kind string, retained bool) {
	if kind == "formula" && record["type"] == "choice_discard" && !retained {
		stagefail.Fail("Math-choice provenance without bridge adapter")
	}
	if record["kind"] != "math" {
		return
	}
	external := fetchField(header, "adapter") == "external"
	standalone := record["provenance"] == "luamml-mlist"
	if standalone && !retained {
		stagefail.Fail("External math without its retained-observer extension")
	}
	if standalone != external {
		stagefail.Fail("Math provenance disagrees with collector adapter")
	}
}

func validateMathBridge(record map[string]any, kind string, retained, reading bool) {
	if strings.HasPrefix(kind, "math_") && !retained {
		stagefail.Fail("Math bridge event without bridge adapter")
	}
	if reading && kind == "math_candidate" {
		requireReadingFields(record, "display")
	}
}

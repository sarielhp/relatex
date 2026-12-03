package stream

import "github.com/sarielhp/relatex/internal/stagefail"

func validateTextStyleAdapter(header, record map[string]any) {
	if flowHasField(record, "style") && !Enabled(header, "text-style-0.1") {
		stagefail.Fail("Text styles without declared extension")
	}
}

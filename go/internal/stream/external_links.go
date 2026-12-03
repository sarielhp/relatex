package stream

import "github.com/sarielhp/relatex/internal/stagefail"

func validateExternalLinkAdapter(header, record map[string]any) {
	linked := flowHasField(record, "external_link")
	definition := record["kind"] == "external_link" && record["type"] == "definition"
	if (linked || definition) && !Enabled(header, "external-links-0.1") {
		stagefail.Fail("External link evidence without declared extension")
	}
}

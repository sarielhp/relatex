package paperdoc

import (
	"strings"
	"testing"
)

// The PDF literals of a document are one warning that lists their pages; a picture refused for
// another reason keeps its own.
func TestUncheckedDrawingsAreOneWarningListingPages(t *testing.T) {
	b := degradeBuilder(t)
	literal := func(page int64) DegradationRow {
		return decodeDegradationRow(map[string]any{"code": "unsupported_graphic_source", "reason": uncheckedLiteralReason, "page": page})
	}
	other := decodeDegradationRow(map[string]any{"code": "unsupported_graphic_source", "reason": "unbound image placement"})
	rest := b.declareUncheckedDrawings([]DegradationRow{literal(2), literal(2), other, literal(5)})
	if len(rest) != 1 || rest[0].Reason != "unbound image placement" {
		t.Fatalf("other rows: %v", rest)
	}
	want := "paper: warning[figure.source_unsupported]: drawing commands on pages 2, 5 could not be checked: " +
		"a line, box or circle may be missing; text is kept"
	if lines := strings.Join(b.diagnostics.Lines("whatever"), "\n"); lines != want {
		t.Fatalf("diagnostics: %s", lines)
	}
}

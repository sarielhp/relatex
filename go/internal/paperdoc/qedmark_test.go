package paperdoc

import (
	"maps"
	"strings"
	"testing"
)

// Decision 176, amendment 1: an image QED mark is named "End of proof" (inferred), never decorative and
// never without a name.
func TestQEDMarkImageIsNamedEndOfProof(t *testing.T) {
	mark := func(fields map[string]any) (valid bool) {
		image := map[string]any{"type": "image", "id": "n-" + strings.Repeat("a", 64), "asset": strings.Repeat("b", 64),
			"width_sp": int64(10), "height_sp": int64(10)}
		maps.Copy(image, fields)
		defer func() {
			if recover() != nil {
				valid = false
			}
		}()
		(&validation{doc: &Document{SchemaVersion: "paper-0.2"}}).validateSymbolMark(SpanFromMap(map[string]any{"type": "symbol", "name": "qed", "image": image}))
		return true
	}
	if !mark(map[string]any{"alt": EndOfProof, "alt_provenance": Inferred}) {
		t.Errorf("a named image mark fails")
	}
	if !mark(map[string]any{"decorative": true, "alt_provenance": Inferred}) {
		t.Errorf("an export converted before amendment 1 (decorative mark) is no longer read")
	}
	for _, broken := range []map[string]any{{}, {"decorative": true, "alt": "", "alt_provenance": Inferred}, {"alt": "A duck.", "alt_provenance": Inferred},
		{"alt": EndOfProof, "alt_provenance": "author"}} {
		if mark(broken) {
			t.Errorf("accepted %v", broken)
		}
	}
}

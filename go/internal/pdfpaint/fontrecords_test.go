package pdfpaint

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paintmodel"
)

var _ json.Marshaler = FontEvidence{}

func TestFontEvidenceValueMarshalsSchemaVersionAndNullBindings(t *testing.T) {
	ev := FontEvidence{PDFSHA256: "abc123", bindingsNull: true}
	encoded, err := json.Marshal(ev)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err = json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded["schema_version"] != paintmodel.TableFontsVersion {
		t.Errorf("schema_version = %v, want %q", decoded["schema_version"], paintmodel.TableFontsVersion)
	}
	if _, hasBindings := decoded["bindings"]; !hasBindings || decoded["bindings"] != nil {
		t.Errorf("bindings = %v (present=%v), want explicit null in %s", decoded["bindings"], hasBindings, encoded)
	}
	if !strings.Contains(string(encoded), `"bindings":null`) {
		t.Errorf("encoded JSON missing bindings:null: %s", encoded)
	}

	var roundTrip FontEvidence
	if err = json.Unmarshal(encoded, &roundTrip); err != nil {
		t.Fatal(err)
	}
	reencoded, err := json.Marshal(roundTrip)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(reencoded), `"schema_version":"`+paintmodel.TableFontsVersion+`"`) || !strings.Contains(string(reencoded), `"bindings":null`) {
		t.Errorf("round-trip JSON = %s", reencoded)
	}
}

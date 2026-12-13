package evidence

import (
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
)

func TestDecodeCitationEventHandlesCanonJSONInteger(t *testing.T) {
	row := map[string]any{
		"kind":      "diagnostic",
		"code":      "citation_call",
		"seq":       canonjson.Integer("42"),
		"citation":  canonjson.Integer("7"),
		"requested": "smith2020",
		"source":    "tex",
	}
	ev := decodeCitationEvent(&recordReader{}, row)
	if ev.ValidationError != "" {
		t.Fatalf("unexpected validation error: %s", ev.ValidationError)
	}
	if ev.Seq != 42 || ev.Citation != 7 {
		t.Fatalf("got seq=%d citation=%d, want 42 and 7", ev.Seq, ev.Citation)
	}
}

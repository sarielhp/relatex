package browser

import (
	"errors"
	"testing"

	"github.com/sarielhp/relatex/internal/stagefail"
)

func TestPlatformFontChecksKeepRefusalOrder(t *testing.T) {
	style := map[string]any{"font_name": "face"}
	document := map[string]any{
		"fonts": map[string]any{"items": []any{map[string]any{
			"font_name": "face", "file": map[string]any{}, "postscript_name": "Face",
		}}},
		"block_order": []any{"b"},
		"nodes": map[string]any{"b": map[string]any{
			"content": []any{map[string]any{"style": style}},
		}},
	}
	check := func(faces []any) (err error) {
		defer stagefail.Recover(&err)
		verifyPlatformFonts(readDOM(map[string]any{"platform_fonts": faces}), readPaper("../../..", document))
		return nil
	}
	if err := check([]any{}); !errors.Is(err, (stagefail.Failure{Message: "Browser source-font coverage changed"})) {
		t.Fatalf("coverage refusal = %#v", err)
	}
	if err := check([]any{nil}); !errors.Is(err, (stagefail.Failure{Message: "expected an array, got <nil>"})) {
		t.Fatalf("face list refusal = %#v", err)
	}
	if err := check([]any{[]any{}}); !errors.Is(err, (stagefail.Failure{Message: `key not found: "text"`, Lookup: true})) {
		t.Fatalf("span text refusal = %#v", err)
	}
}

package paperdoc

import (
	"strings"
	"testing"
)

func TestSpanGlyphNameIsValidatedOnASingleReplacementCharacter(t *testing.T) {
	validateSpanGlyphName(SpanFromMap(map[string]any{"type": "text", "text": "\ufffd", "glyph_name": "WashCotton"}))
	validateSpanGlyphName(SpanFromMap(map[string]any{"type": "text", "text": "plain"}))
	for _, span := range []map[string]any{
		{"type": "text", "text": "a", "glyph_name": "WashCotton"},
		{"type": "text", "text": "\ufffd", "glyph_name": "Wash Cotton"},
		{"type": "reference", "text": "\ufffd", "glyph_name": "Tumbler"},
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("accepted %v", span)
				}
			}()
			validateSpanGlyphName(SpanFromMap(span))
		}()
	}
}

func TestUnmappedGlyphDiagnosticNamesTheGlyph(t *testing.T) {
	message, _ := degradation(decodeDegradationRow(map[string]any{"code": "unmapped_reading_glyph", "block": "b1", "name": "WashCotton"}))
	if !strings.Contains(message, "WashCotton") || !strings.Contains(message, `"Wash cotton"`) {
		t.Errorf("message = %q", message)
	}
	if message, _ := degradation(decodeDegradationRow(map[string]any{"code": "unmapped_reading_glyph", "block": "b1"})); message != placedMessages["unmapped_reading_glyph"] {
		t.Errorf("unnamed message = %q", message)
	}
}

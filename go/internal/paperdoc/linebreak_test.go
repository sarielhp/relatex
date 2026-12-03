package paperdoc

import (
	"testing"
)

func TestHeadingLineBreakIsOneSpaceOfText(t *testing.T) {
	validateLineBreak(SpanFromMap(map[string]any{"type": "text", "text": " ", "line_break": true}))
	validateLineBreak(SpanFromMap(map[string]any{"type": "text", "text": "plain"}))
	for _, span := range []map[string]any{
		{"type": "text", "text": "Proof", "line_break": true},
		{"type": "text", "text": " ", "line_break": "yes"},
		{"type": "reference", "text": " ", "line_break": true},
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("accepted %v", span)
				}
			}()
			validateLineBreak(SpanFromMap(span))
		}()
	}
}

func TestBuiltSpanKeepsTheHeadingLineBreak(t *testing.T) {
	b := &builder{}
	if got := b.buildSpan(decodeSpan(map[string]any{"type": "text", "text": " ", "line_break": true})).Map(); got["line_break"] != true {
		t.Errorf("the line break is lost: %v", got)
	}
	if got := b.buildSpan(decodeSpan(map[string]any{"type": "text", "text": "a"})).Map(); got["line_break"] != nil {
		t.Errorf("an ordinary span has no line break: %v", got)
	}
}

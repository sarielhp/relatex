package typstsource

import (
	"strings"
	"testing"
)

// The rules of a frame around a paragraph print as lines and not again in its text, nor does the end of the top
// rule's own line (papers/0015, papers6/0302).
func TestFrameRulesPrintOnce(t *testing.T) {
	const wide, thin = 20_000_000, 26_214
	framed := map[string]any{"id": "p", "type": "paragraph", "content": []any{ruleSpan(wide, thin, 0), breakSpan(),
		text("The manuscript number"), ruleSpan(thin, 1_700_000, 0), ruleSpan(wide, thin, 0)}}
	output, _ := renderTest(t, testDocument([]map[string]any{framed}, nil, nil))
	if strings.Count(output, "#line(length: 100%") != 2 || strings.Contains(output, "#box(width: ") || strings.Contains(output, `\ The`) {
		t.Errorf("want the text between two lines and no rule in it:\n%s", output)
	}
}

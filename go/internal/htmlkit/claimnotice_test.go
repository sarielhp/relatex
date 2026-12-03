package htmlkit

import (
	"strings"
	"testing"
)

// The status notice follows the claim (decision 196, item 12): a claiming page drops the diagnostic
// wording, any other keeps it and says no claim is made.
func TestClaimNoticeFollowsTheClaim(t *testing.T) {
	page := "<header>" + DiagnosticNotice + "</header>"
	if got := ApplyClaimNotice(page, false); got != page {
		t.Errorf("an unclaimed page changed: %s", got)
	}
	got := ApplyClaimNotice(page, true)
	if strings.Contains(got, "Diagnostic") || !strings.Contains(got, WCAGClaim) {
		t.Errorf("a claiming page: %s", got)
	}
	if !strings.Contains(DiagnosticNotice, "No WCAG conformance is claimed") {
		t.Errorf("the diagnostic notice does not say that no claim is made")
	}
}

// A caption with a formula names neither its table nor its figure: browsers flatten MathML in a name
// to raw glyphs (decision 196, item 14). The float is a plain group and the caption is read in place.
func TestCaptionWithMathNamesNothing(t *testing.T) {
	nodes := map[string]any{
		"tf": map[string]any{"type": "table_float", "children": []any{"cap", "tg"}},
		"cap": map[string]any{"type": "float_caption", "children": []any{},
			"content": []any{map[string]any{"type": "text", "text": "Table 2. The "}, map[string]any{"type": "math", "node": "m"}}},
		"tg": map[string]any{"type": "paragraph", "children": []any{}, "content": []any{map[string]any{"type": "table_grid", "id": "g", "grid": map[string]any{}}}},
	}
	float := nodes["tf"].(map[string]any)
	if !CaptionHasMath(float, nodes) || !FigureGrouped("../../..", float, nodes) {
		t.Errorf("a caption with math was not recognised")
	}
	if _, _, named := TableName("../../..", float, nodes); named {
		t.Errorf("a caption with math names its table")
	}
	nodes["cap"].(map[string]any)["content"] = []any{map[string]any{"type": "text", "text": "Table 2."}}
	if CaptionHasMath(float, nodes) {
		t.Errorf("a plain caption holds math")
	}
}

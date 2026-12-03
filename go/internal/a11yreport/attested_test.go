package a11yreport

import (
	"strings"
	"testing"
)

// A claim held with attested colour captions says so on the page: the captions are listed with their
// keys, as the author's word and not as relatex's finding (decision 188).
func TestPageListsAttestedColourCaptions(t *testing.T) {
	web := map[string]any{"status": "measured", "claim": "WCAG 2.2 AA", "open_items": []any{}, "structural": []any{
		map[string]any{"check": "use_of_color", "status": "attested", "count": int64(0), "items": []any{}, "attested": []any{
			map[string]any{"key": "fig:traces", "file": "main.tex", "line": int64(41), "text": "Figure 4: measured (solid blue) and reconstructed (dashed red)."}}}}}
	page := Page(Inputs{Document: reportDocument(), Web: web})
	for _, want := range []string{"Captions attested by the author", "<code>fig:traces</code>", "main.tex:41",
		"relatex did not verify it", "relatex/hints.json", "source comment"} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %q", want)
		}
	}
	if plain := Page(Inputs{Document: reportDocument(), Web: openWeb()}); strings.Contains(plain, "attested by the author") {
		t.Error("a page without attestations names none")
	}
}

// A caption closed by a clean AI-review sample is listed apart and never as the author's attestation
// (decision 202).
func TestPageListsSampledColourCaptionsApart(t *testing.T) {
	web := map[string]any{"status": "measured", "claim": "WCAG 2.2 AA", "open_items": []any{}, "structural": []any{
		map[string]any{"check": "use_of_color", "status": "attested", "count": int64(0), "items": []any{}, "attested": []any{
			map[string]any{"key": "fig:traces", "file": "main.tex", "line": int64(41), "kind": "sampled", "text": "Figure 4: solid blue and dashed red."}}}}}
	page := Page(Inputs{Document: reportDocument(), Web: web})
	if !strings.Contains(page, "Captions reviewed by AI, sampled by the author") || !strings.Contains(page, "<code>fig:traces</code>") {
		t.Errorf("sampled caption not listed: %s", page)
	}
	if strings.Contains(page, "Captions attested by the author") {
		t.Error("a sampled caption is listed as the author's attestation")
	}
}

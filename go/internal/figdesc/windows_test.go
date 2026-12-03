package figdesc

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/mediamodel"
)

// citationAsset is one PNG asset the figures of these tests share.
func citationAsset() (string, map[string]any) {
	original := mediamodel.Encoded([]byte("png bytes"), "image/png")
	sha := original["sha256"].(string)
	return sha, map[string]any{"schema_version": mediamodel.MediaVersion, "sha256": sha, "representations": map[string]any{"original": original}}
}

// citationDocument has one captioned figure cited in four blocks: the second reference opens
// its paragraph and a long formula follows it, and the fourth comes after a quiet block.
func citationDocument() map[string]any {
	sha, asset := citationAsset()
	text := func(value string) map[string]any { return map[string]any{"type": "text", "text": value} }
	reference := map[string]any{"type": "reference", "text": " Figure 1", "target": "cap"}
	paragraph := func(id string, content ...any) map[string]any {
		return map[string]any{"id": id, "type": "paragraph", "children": []any{}, "content": content}
	}
	formula := strings.Repeat("a", 600)
	return map[string]any{
		"assets":      map[string]any{"items": map[string]any{sha: asset}},
		"block_order": []any{"p1", "ifig", "cap", "c1", "c2", "c3", "quiet", "c4"},
		"nodes": map[string]any{
			"p1": paragraph("p1", text("Earlier context sentence.")),
			"f1": map[string]any{"id": "f1", "type": "figure_float", "children": []any{"ifig", "cap"}},
			"ifig": paragraph("ifig", map[string]any{"type": "image", "id": "i1", "asset": sha, "source": "figures/disk.png",
				"width_sp": int64(10), "height_sp": int64(10)}),
			"cap": paragraph("cap", text("Figure 1: A disk.")),
			"c1":  paragraph("c1", text("Earlier "+strings.Repeat("filler ", 60)), reference, text(". It is flat.")),
			"c2": paragraph("c2", reference, text(" shows the boundary. The radius is "),
				map[string]any{"type": "math", "node": "m1"}, text(" and it grows.")),
			"m1":    map[string]any{"id": "m1", "type": "math", "tex": map[string]any{"status": "verified", "text": formula}},
			"c3":    paragraph("c3", text("Third, "), reference, text(" again; the colour is blue.")),
			"quiet": paragraph("quiet", text(strings.Repeat("Nothing cites the figure here. ", 40))),
			"c4":    paragraph("c4", text("Fourth, "), reference, text(" and this one must not appear.")),
		},
	}
}

// TestCitationWindowsAreCentredOnEachReference: the first three citing blocks give one window
// each, crossing paragraph boundaries, with the reference marked, the formula whole and the
// fourth reference beyond the limit (decision 123).
func TestCitationWindowsAreCentredOnEachReference(t *testing.T) {
	figure := Figures("../../..", citationDocument())[0]
	if len(figure.Citations) != citingLimit {
		t.Fatalf("%d windows, want %d: %q", len(figure.Citations), citingLimit, figure.Citations)
	}
	formula := "$" + strings.Repeat("a", 600) + "$"
	for i, window := range figure.Citations {
		if !strings.Contains(window, "→Figure 1←") {
			t.Errorf("window %d does not mark its reference: %q", i, window)
		}
		if strings.Count(window, "$")%2 != 0 {
			t.Errorf("window %d cuts inside a formula: %q", i, window)
		}
		if strings.Contains(window, "Fourth") || strings.Contains(window, "must not appear") {
			t.Errorf("window %d reaches the fourth reference: %q", i, window)
		}
		if len([]rune(window)) > windowLimit {
			t.Errorf("window %d has %d runes: %q", i, len([]rune(window)), window)
		}
	}
	if !strings.Contains(figure.Citations[1], "Earlier") {
		t.Errorf("the window at a paragraph start does not cross the paragraph boundary: %q", figure.Citations[1])
	}
	if !strings.Contains(figure.Citations[1], formula) {
		t.Errorf("the window cuts the formula: %q", figure.Citations[1])
	}
	if !strings.Contains(figure.Context, figure.Citations[0]) || !strings.Contains(figure.Context, figure.Citations[2]) {
		t.Errorf("context is not the joined windows: %q", figure.Context)
	}
}

// TestCitationWindowWithoutAReferenceIsTheTextBefore: a figure nothing cites keeps the paragraph
// before it as its one window.
func TestCitationWindowWithoutAReferenceIsTheTextBefore(t *testing.T) {
	sha, asset := citationAsset()
	text := func(value string) map[string]any { return map[string]any{"type": "text", "text": value} }
	document := map[string]any{
		"assets":      map[string]any{"items": map[string]any{sha: asset}},
		"block_order": []any{"p1", "ifig", "cap"},
		"nodes": map[string]any{
			"p1":   map[string]any{"id": "p1", "type": "paragraph", "children": []any{}, "content": []any{text("Before the figure.")}},
			"f1":   map[string]any{"id": "f1", "type": "figure_float", "children": []any{"ifig", "cap"}},
			"ifig": map[string]any{"id": "ifig", "type": "paragraph", "children": []any{}, "content": []any{map[string]any{"type": "image", "id": "i1", "asset": sha, "source": "figures/disk.png", "width_sp": int64(10), "height_sp": int64(10)}}},
			"cap":  map[string]any{"id": "cap", "type": "paragraph", "children": []any{}, "content": []any{text("Figure 1: A disk.")}},
		},
	}
	figure := Figures("../../..", document)[0]
	if len(figure.Citations) != 1 || figure.Citations[0] != "Before the figure." || figure.Context != "Before the figure." {
		t.Errorf("fallback citations %q, context %q", figure.Citations, figure.Context)
	}
}

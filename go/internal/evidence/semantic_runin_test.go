package evidence

import "testing"

// An empty run-in title (\paragraph{} inside a \parbox, papers6/0793) prints nothing but
// its after-skip: its paragraph's candidate ships ordinary text with no runin_title item, so
// the heading carries no semantics and its paragraph stays ordinary text. A titled run-in
// heading (its own candidate sets runin_title items, or its stamped formula sits in a title
// under another context), a displayed heading, and a run-in heading with no candidate of its
// own keep theirs.
func TestSemanticReportDropsAnUntitledRuninHeading(t *testing.T) {
	heading := func(entity int64, runin bool) map[string]any {
		return map[string]any{"kind": "heading", "type": "context", "entity": entity,
			"counter": "paragraph", "level": int64(4), "runin": runin}
	}
	candidate := func(entity int64, items []any) map[string]any {
		return map[string]any{"kind": "flow_candidate", "entity": entity, "role": "paragraph", "items": items}
	}
	text := func(s string, titled bool) map[string]any {
		item := map[string]any{"type": "text", "text": s}
		if titled {
			item["runin_title"] = true
		}
		return item
	}
	records := []map[string]any{
		{"kind": "header", "extensions": []any{"printed-0.1"}},
		heading(1, false),
		heading(4, true),
		heading(6, true),
		heading(7, true),
		heading(9, true),
		candidate(1, []any{text("Experiments", false)}),
		candidate(4, []any{text("Original Hypothesis:", false), text(" body", false)}),
		candidate(6, []any{text("Nonempty Title", true), text(" body", false)}),
		candidate(7, []any{text(" body", false)}),
		candidate(20, []any{map[string]any{"type": "math", "formula": int64(44), "runin_title": true}}),
		{"kind": "math", "entity": int64(7), "formula": int64(44)},
	}
	report := semanticReportMap(t, records)
	if _, found := report["4"]; found {
		t.Errorf("empty run-in heading 4 keeps semantics: %v", report["4"])
	}
	for _, key := range []string{"1", "6", "7", "9"} {
		if _, found := report[key]; !found {
			t.Errorf("heading %s lost its semantics (report %v)", key, report)
		}
	}
}

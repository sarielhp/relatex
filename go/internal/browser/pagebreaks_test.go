package browser

import "testing"

// The page's print-page markers (plan accessibility A8) are checked on their own: empty spans in
// the main text, out of the flow, a pixel at most, named "Page " and a label, with ids of their own.
func TestPageBreakMarkersAreChecked(t *testing.T) {
	good := func() map[string]any {
		return map[string]any{"id": "page-7", "label": "Page 7", "empty": true, "main": true, "flow": true, "size": 1.0}
	}
	if failed := failsWith(func() { verifyPageBreaks(readDOM(map[string]any{"pageBreaks": []any{good()}}), []string{"main"}) }); failed {
		t.Fatalf("a good marker fails")
	}
	for name, change := range map[string]map[string]any{
		"text":      {"empty": false},
		"outside":   {"main": false},
		"in flow":   {"flow": false},
		"visible":   {"size": 12.0},
		"unnamed":   {"label": "Page "},
		"node id":   {"id": "main"},
		"other id":  {"id": "n-1"},
		"no prefix": {"label": "7"},
	} {
		if !failsWith(func() {
			verifyPageBreaks(readDOM(map[string]any{"pageBreaks": []any{mergeMaps(good(), change)}}), []string{"main"})
		}) {
			t.Errorf("%s: accepted", name)
		}
	}
	if !failsWith(func() { verifyPageBreaks(readDOM(map[string]any{"pageBreaks": []any{good(), good()}}), nil) }) {
		t.Errorf("a duplicated marker is accepted")
	}
}

func failsWith(run func()) (failed bool) {
	defer func() { failed = recover() != nil }()
	run()
	return false
}

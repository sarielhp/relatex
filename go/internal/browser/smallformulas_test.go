// suite: unit
package browser

import "testing"

func TestSmallFormulasAreRecordedInTheDocument(t *testing.T) {
	nodes := map[string]any{"small": map[string]any{"type": "math", "text_size_sp": int64(327680)}, "plain": map[string]any{"type": "math"},
		"words": map[string]any{"type": "paragraph", "text_size_sp": int64(327680)}}
	for marked, want := range map[string]string{`"small"`: "", ``: "", `"plain"`: "Invalid mark of a smaller formula", `"words"`: "Invalid mark of a smaller formula",
		`""`: "Invalid mark of a smaller formula", `"small","small"`: "Invalid mark of a smaller formula"} {
		inventory := readDOM(decoded(t, `{"smallFormulas":[`+marked+`],"betweenSizes":["plain"]}`).Plain())
		if got := failure(func() { verifySmallFormulas(inventory, nodes) }); got != want {
			t.Errorf("%s: %q, want %q", marked, got, want)
		}
	}
	inventory := readDOM(decoded(t, `{"smallFormulas":[],"betweenSizes":["small"]}`).Plain())
	if got := failure(func() { verifySmallFormulas(inventory, nodes) }); got != "A smaller formula without its mark" {
		t.Errorf("a lost mark: %q", got)
	}
}

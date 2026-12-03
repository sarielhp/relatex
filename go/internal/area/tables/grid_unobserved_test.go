package tables

import (
	"testing"
)

// A cell printed in a direct TeX font (\font\dos=cmti10, paper 139) carries that font's style.
func TestGridCellTextKeepsADirectTeXFontStyle(t *testing.T) {
	records := []map[string]any{
		{"kind": "context", "entity": int64(0), "role": "paragraph"},
		{"kind": "font", "type": "unobserved", "font": int64(20), "font_name": "cmti10", "size_sp": int64(786_432),
			"first_char": int64(16), "first_text": "ı"},
		{"kind": "flow_candidate", "owner": int64(17), "entity": int64(0), "role": "paragraph",
			"items": []any{map[string]any{"type": "text", "text": "Fısica", "space": ""}}},
	}
	owner := decodeFlowOwner(records[2])
	g := &tableGrid{styles: newClassicStylesAdapter(records), owners: map[string]FlowOwner{key(int64(17)): owner}, owner: int64(17)}
	runs := g.flatContent()
	if len(runs) != 1 || spanToMap(runs[0])["style"].(map[string]any)["shape"].(string) != "it" {
		t.Fatalf("cell runs = %v", runs)
	}
	if _, styled := records[2]["items"].([]any)[0].(map[string]any)["style"]; styled {
		t.Fatal("the flow record itself was changed")
	}
}

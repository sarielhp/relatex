package paperdoc

import "testing"

func TestDecodeFloatRecordsCaptionPanelSub(t *testing.T) {
	floatRow := map[string]any{
		"kind": "float", "type": "context", "entity": int64(1), "seq": int64(1),
		"parent": nil, "source": "",
	}
	caption3 := map[string]any{
		"kind": "caption", "type": "context", "entity": int64(3), "float": int64(1),
		"seq": int64(1), "parent": nil, "source": "", "numbered": false,
	}
	caption4 := map[string]any{
		"kind": "caption", "type": "context", "entity": int64(4), "float": int64(1),
		"seq": int64(1), "parent": nil, "source": "", "numbered": false,
	}
	panel := map[string]any{
		"kind": "caption", "type": "panel", "seq": int64(9), "entity": int64(3),
		"figure": int64(1), "sub": int64(2),
	}
	cases := []struct {
		name string
		rows []any
	}{
		{"panel after context", []any{floatRow, caption3, caption4, panel}},
		{"panel before context", []any{floatRow, panel, caption3, caption4}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, captions, _ := decodeFloatRecords(map[string]any{"typed_records": tc.rows})
			if len(captions) != 2 {
				t.Fatalf("len(captions) = %d, want 2", len(captions))
			}
			if captions[0].Sub != 2 {
				t.Fatalf("captions[0].Sub = %d, want 2", captions[0].Sub)
			}
			if captions[1].Sub != 0 {
				t.Fatalf("captions[1].Sub = %d, want 0", captions[1].Sub)
			}
		})
	}
}

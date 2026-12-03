package tables

import "testing"

func TestDecodeRichStreamFlowTextPresence(t *testing.T) {
	in, err := DecodeRichStream([]map[string]any{{
		"kind": "flow_candidate", "seq": int64(1), "owner": int64(1),
		"items": []any{
			map[string]any{"type": "text"},
			map[string]any{"type": "text", "text": nil, "space": nil},
			map[string]any{"type": "text", "text": "x", "space": "y"},
		},
	}})
	if err != nil {
		t.Fatalf("DecodeRichStream = %v", err)
	}
	if len(in.FlowOwners) != 1 || len(in.FlowOwners[0].Items) != 3 {
		t.Fatalf("flow owners = %#v", in.FlowOwners)
	}
	cases := []struct {
		name         string
		item         FlowItem
		textPresent  bool
		spacePresent bool
		text         string
		space        string
		hasText      bool
		hasSpace     bool
	}{
		{"missing", in.FlowOwners[0].Items[0], false, false, "", "", false, false},
		{"present null", in.FlowOwners[0].Items[1], true, true, "", "", false, false},
		{"present value", in.FlowOwners[0].Items[2], true, true, "x", "y", true, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.item.textInput.present != tc.textPresent || tc.item.spaceInput.present != tc.spacePresent {
				t.Fatalf("presence = text %v space %v, want text %v space %v",
					tc.item.textInput.present, tc.item.spaceInput.present, tc.textPresent, tc.spacePresent)
			}
			if tc.item.Text != tc.text || tc.item.HasText != tc.hasText {
				t.Fatalf("text = %q/%v, want %q/%v", tc.item.Text, tc.item.HasText, tc.text, tc.hasText)
			}
			if tc.item.Space != tc.space || tc.item.HasSpace != tc.hasSpace {
				t.Fatalf("space = %q/%v, want %q/%v", tc.item.Space, tc.item.HasSpace, tc.space, tc.hasSpace)
			}
		})
	}
}

package records

import (
	"reflect"
	"testing"
)

// The decoders keep only their kind's records, in stream order, and read every field of the struct.
func TestDecodersKeepTheirKind(t *testing.T) {
	stream := []map[string]any{
		{"kind": "diagnostic", "code": "frame_page", "entity": int64(3)},
		{"kind": "frame", "type": "page", "entity": int64(4), "frame": int64(2), "page": int64(1)},
		{"kind": "block_part", "type": "continued", "entity": int64(9), "of": int64(5), "role": "proof"},
		{"kind": "frame", "type": "page", "entity": int64(6), "frame": int64(2), "page": int64(2)},
	}
	frames := Frames(stream)
	want := []Frame{{Type: "page", Entity: 4, Frame: 2, Page: 1}, {Type: "page", Entity: 6, Frame: 2, Page: 2}}
	if !reflect.DeepEqual(frames, want) {
		t.Fatalf("frames %+v, want %+v", frames, want)
	}
	parts := BlockParts(stream)
	if !reflect.DeepEqual(parts, []BlockPart{{Type: "continued", Entity: 9, Of: 5, Role: "proof"}}) {
		t.Fatalf("parts %+v", parts)
	}
	if got := Frames(nil); got == nil || len(got) != 0 {
		t.Fatalf("no records decode to an empty list, got %#v", got)
	}
}

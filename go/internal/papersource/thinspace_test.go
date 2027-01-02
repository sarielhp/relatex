package papersource

import (
	"fmt"
	"testing"

	"github.com/sarielhp/relatex/internal/reading"
)

func thinPage(dx, flags int64) string {
	return fmt.Sprintf(`{"page":1,"metrics":{"16:53":[303170,392823,12976]},"glyphs":{"text":["5","K"],
		"dx":[10,%d],"dy":[0,0],"owner":[4,4],"slot":[1,2],"font":[16,16],"char":[53,75],"flags":[%d,0],"ex":[0,0]}}`, dx, flags)
}

func thinSpaceInput(t *testing.T, before string) *reading.StreamInput {
	t.Helper()
	records := []map[string]any{
		{"kind": "font", "type": "source", "font": int64(16), "parameters": map[string]any{"quad": int64(589824)}},
		{"kind": "slot_fact", "type": "kern", "width": int64(98307), "owner": int64(4), "slot": int64(1)},
		{"kind": "flow_candidate", "owner": int64(4), "items": []any{
			map[string]any{"type": before, "text": "5", "font": int64(16)}, map[string]any{"type": "text", "text": "K", "font": int64(16)}}},
	}
	input, err := reading.DecodeStream(records)
	if err != nil {
		t.Fatal(err)
	}
	return input
}

// After a formula the gap begins at its ink, which is somewhat before the end of its box, and the formula may end with an exponent.
func TestThinSpaceAfterAFormula(t *testing.T) {
	page := func(dx, dy int64) string {
		return fmt.Sprintf(`{"page":1,"metrics":{"16:53":[303170,392823,12976]},"glyphs":{"text":["5","3","K"],
			"dx":[10,303170,%d],"dy":[0,%d,%d],"owner":[4,4,4],"slot":[1,1,2],"font":[16,16,16],"char":[53,53,75],"flags":[0,0,0],"ex":[0,0,0]}}`, dx, dy, -dy)
	}
	for name, test := range map[string]struct{ glyphs, want string }{
		"at the end of the box": {page(303170+98307, 0), "\u2009"},
		"after an exponent":     {page(303170+98307+32768, -237825), "\u2009"},
		"a cancelled kern":      {page(303170, 0), ""},
		"on another line":       {page(303170+98307, 900000), ""},
	} {
		src, input := probeSource(t), thinSpaceInput(t, "math")
		src.streamPath = "pass.jsonl"
		putArtifact(t, src, src.streamPath+".glyphs.jsonl", test.glyphs)
		if err := src.bindThinSpaces(input.ThinSpaces); err != nil {
			t.Fatal(err)
		}
		if got := input.FlowCandidates[0].Items[1].Space; got != test.want {
			t.Errorf("%s: %q, want %q", name, got, test.want)
		}
	}
}

func TestThinSpaceRequiresTheShippedGap(t *testing.T) {
	const lineEndFlag = 4
	const unknownPositionFlag = 8
	cases := []struct {
		name, glyphs, want string
	}{
		{"papers0210", thinPage(401477, 0), "\u2009"},
		{"cancelled kern", thinPage(303170, 0), ""},
		{"a wider shipped gap", thinPage(401478, 0), ""},
		{"the glyph ends its line", thinPage(401477, lineEndFlag), ""},
		{"an unknown glyph position", thinPage(401477, unknownPositionFlag), ""},
		{"conflicting copies", thinPage(401477, 0) + "\n" + thinPage(303170, 0), ""},
		{"legacy stream without glyph map", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src := probeSource(t)
			src.streamPath = "pass.jsonl"
			if tc.glyphs != "" {
				putArtifact(t, src, src.streamPath+".glyphs.jsonl", tc.glyphs)
			}
			input := thinSpaceInput(t, "text")
			if err := src.bindThinSpaces(input.ThinSpaces); err != nil {
				t.Fatal(err)
			}
			if got := input.FlowCandidates[0].Items[1].Space; got != tc.want {
				t.Errorf("space before K = %q, want %q", got, tc.want)
			}
		})
	}
}

// A glyph drawn under a transform, on another baseline or without a shipped neighbour has no measured gap.
func TestThinSpaceNeedsAnUnwarpedShippedNeighbour(t *testing.T) {
	cases := map[string]string{
		"a transformed glyph": `{"page":1,"matrices":{"1":[2,0,0,2]},"metrics":{"16:53":[303170,392823,12976]},` +
			`"glyphs":{"text":["5","K"],"dx":[10,401477],"dy":[0,0],"owner":[4,4],"slot":[1,2],"font":[16,16],` +
			`"char":[53,75],"flags":[0,0],"ex":[0,0]}}`,
		"a baseline step": `{"page":1,"metrics":{"16:53":[303170,392823,12976]},"glyphs":{"text":["5","K"],` +
			`"dx":[10,401477],"dy":[0,3],"owner":[4,4],"slot":[1,2],"font":[16,16],"char":[53,75],"flags":[0,0],"ex":[0,0]}}`,
		"another owner": `{"page":1,"metrics":{"16:53":[303170,392823,12976]},"glyphs":{"text":["5","K"],` +
			`"dx":[10,401477],"dy":[0,0],"owner":[4,5],"slot":[1,2],"font":[16,16],"char":[53,75],"flags":[0,0],"ex":[0,0]}}`,
		"a skipped slot": `{"page":1,"metrics":{"16:53":[303170,392823,12976]},"glyphs":{"text":["5","K"],` +
			`"dx":[10,401477],"dy":[0,0],"owner":[4,4],"slot":[1,3],"font":[16,16],"char":[53,75],"flags":[0,0],"ex":[0,0]}}`,
		"a missing metric": `{"page":1,"glyphs":{"text":["5","K"],"dx":[10,401477],"dy":[0,0],"owner":[4,4],` +
			`"slot":[1,2],"font":[16,16],"char":[53,75],"flags":[0,0],"ex":[0,0]}}`,
	}
	for name, page := range cases {
		t.Run(name, func(t *testing.T) {
			src := probeSource(t)
			src.streamPath = "pass.jsonl"
			putArtifact(t, src, src.streamPath+".glyphs.jsonl", page)
			input := thinSpaceInput(t, "text")
			if err := src.bindThinSpaces(input.ThinSpaces); err != nil {
				t.Fatal(err)
			}
			if got := input.FlowCandidates[0].Items[1].Space; got != "" {
				t.Errorf("space before K = %q, want none", got)
			}
		})
	}
}

// A line broken at a thin space parts the two texts; a glyph inside a line, one whose neighbour stands on the same
// baseline or one followed by another slot does not.
func TestBrokenAfter(t *testing.T) {
	page := &glyphMapPage{}
	g := &page.Glyphs
	g.Owner, g.Slot = []int64{1, 1, 1, 1, 1}, []int64{1, 2, 3, 4, 6}
	g.Flags, g.DY = []int64{lineEnd, 0, lineEnd, lineEnd, 0}, []int64{0, 900000, 0, 0, 900000}
	for at, want := range []bool{true, false, false, false, false} {
		if got := page.brokenAfter(at); got != want {
			t.Errorf("brokenAfter(%d) = %v, want %v", at, got, want)
		}
	}
}

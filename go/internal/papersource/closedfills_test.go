package papersource

import (
	"testing"

	"github.com/sarielhp/relatex/internal/reading"
)

// "Output\hfill:" in the longest box of algorithm2e's names has no gap before its colon; a real word space stays.
func TestAFillWithoutRoomIsNoSpace(t *testing.T) {
	for name, test := range map[string]struct{ glyphs, want string }{
		"no room":           {thinPage(303170, 0), ""},
		"room":              {thinPage(401477, 0), " "},
		"at the line's end": {thinPage(303170, 4), " "},
		"one copy has room": {thinPage(303170, 0) + "\n" + thinPage(401477, 0), " "},
		"no glyph map":      {"", " "},
	} {
		src := probeSource(t)
		src.streamPath = "pass.jsonl"
		if test.glyphs != "" {
			putArtifact(t, src, src.streamPath+".glyphs.jsonl", test.glyphs)
		}
		items := []*reading.FlowItem{{Type: "text", Text: "5"}, {Type: "text", Text: ":", Space: " "}}
		if err := src.closeFills([]*reading.FlowCandidate{{Owner: int64(4), Items: items}}); err != nil {
			t.Fatal(err)
		}
		if items[1].Space != test.want {
			t.Errorf("%s: space %q, want %q", name, items[1].Space, test.want)
		}
	}
}

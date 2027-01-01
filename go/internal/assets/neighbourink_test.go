package assets

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/mediamodel"
)

// foot is a page as LuaTeX writes it: a picture's own "A", the text's "(b)", and the bar of the page's foot with "cd" on it.
const foot = `q
1 0 0 1 10 60 cm
0 0 m 20 0 l S
BT
/F1 10 Tf
1 0 0 1 2 5 Tm [(A)]TJ
ET
Q
BT
/F1 10 Tf
1 0 0 1 32 65 Tm [(\(b)-20(\051)]TJ
ET
0.6 g 0.6 G
q
1 0 0 1 0 40 cm
0 0 100 8 re f
Q
0 g 0 G
BT
/F2 6 Tf
1 0 0 1 12 42 Tm [<0063>-10<0064>]TJ
ET
`

// footGlyphs are its glyphs on a page 100 bp tall.
func footGlyphs() []PageGlyph {
	glyph := func(x, y float64, neighbour bool) PageGlyph {
		return PageGlyph{X: x, Y: y, Box: [4]float64{x, y - 7, x + 5, y + 2}, Neighbour: neighbour}
	}
	return []PageGlyph{glyph(12, 35, false), glyph(32, 35, true), glyph(36, 35, true), glyph(41, 35, true),
		glyph(12, 58, true), glyph(16, 58, true)}
}

// dropped is foot after dropNeighbours, its lines trimmed and the empty ones left out.
func dropped(t *testing.T, content string, glyphs []PageGlyph, cuts [][4]int64) (string, bool) {
	t.Helper()
	data := []byte(content)
	changed := dropNeighbours(data, glyphs, cuts, 100)
	if len(data) != len(content) {
		t.Fatalf("the content changed its length from %d to %d", len(content), len(data))
	}
	var lines []string
	for line := range strings.Lines(string(data)) {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n"), changed
}

func TestNeighboursLeaveThePage(t *testing.T) {
	got, changed := dropped(t, foot, footGlyphs(), [][4]int64{{10, 30, 25, 40}})
	if !changed || !strings.Contains(got, "[(A)]TJ") || !strings.Contains(got, "l S") {
		t.Errorf("the picture's own paint is gone, or nothing was dropped:\n%s", got)
	}
	for _, other := range []string{"(b)", "<0063>", "re f"} {
		if strings.Contains(got, other) {
			t.Errorf("%s stayed:\n%s", other, got)
		}
	}
}

// A bar inside a picture's cut goes too when the picture has letters and another text was painted between them.
func TestTheBarBesideAnotherTextLeavesThePicture(t *testing.T) {
	got, _ := dropped(t, foot, footGlyphs(), [][4]int64{{0, 30, 100, 40}})
	if strings.Contains(got, "re f") {
		t.Errorf("the bar of the foot stayed:\n%s", got)
	}
}

// A text that holds one glyph of a picture, or one the glyph map has elsewhere, stays; so does a bar with no such text on
// it, one inside a picture, and one painted before a picture, which may be the picture's ground.
func TestWhatIsNoNeighbourStays(t *testing.T) {
	cut := [][4]int64{{10, 30, 25, 40}}
	mixed, moved, unknown := footGlyphs(), footGlyphs(), footGlyphs()
	mixed[2].Neighbour, moved[1].X, unknown[4].Neighbour = false, 33, false
	late := append(footGlyphs(), PageGlyph{X: 90, Y: 90})
	for name, test := range map[string]struct {
		glyphs []PageGlyph
		cuts   [][4]int64
		stays  string
	}{
		"a picture's glyph in the text":   {mixed, cut, "(b)"},
		"a glyph at another place":        {moved, cut, "(b)"},
		"a bar under unknown text":        {unknown, cut, "re f"},
		"a bar in a picture without text": {footGlyphs(), [][4]int64{{0, 50, 100, 20}}, "re f"},
		"a bar painted before":            {late, cut, "re f"},
	} {
		if got, _ := dropped(t, foot, test.glyphs, test.cuts); !strings.Contains(got, test.stays) {
			t.Errorf("%s: %q is gone:\n%s", name, test.stays, got)
		}
	}
	if got, changed := dropped(t, foot+"BI /W 1 ID x EI\n", footGlyphs(), cut); changed || !strings.Contains(got, "(b)") {
		t.Errorf("a page with an inline image was changed:\n%s", got)
	}
}

func TestShownGlyphsCountsLuaTeXStrings(t *testing.T) {
	for operand, want := range map[string]int{`[(ab)-333(c)]`: 3, `[<00630064>-28<0065>]`: 3, `[(\(\051\\x)]`: 4, `[<63>]`: 0, `[(\0011)]`: 2} {
		if got := shownGlyphs([]byte(operand)); got != want {
			t.Errorf("%s: %d glyphs, want %d", operand, got, want)
		}
	}
}

// A picture cut without its neighbours names the cut of the page as printed, by which its stored description knows it;
// one cut from the page as it is, or whose cut came out the same, names none.
func TestAPictureNamesItsPrintedCut(t *testing.T) {
	crops := map[string][]byte{"rendered/a.pdf": []byte("a"), "rendered/b.pdf": []byte("b"), "rendered/c.pdf": []byte("c")}
	items := map[string]any{}
	for _, data := range crops {
		items[hexDigest(data)] = map[string]any{"sha256": hexDigest(data), "metadata": map[string]any{}}
	}
	recordPrintedCuts(map[string]any{"assets": map[string]any{"items": items}}, crops, map[string][]DrawnPicture{
		"rendered/a.pdf": {{Page: 1}, {Page: 2, Printed: "as-printed"}}, "rendered/b.pdf": {{Page: 1}},
		"rendered/c.pdf": {{Page: 1, Printed: hexDigest([]byte("c"))}},
	})
	for name, want := range map[string]any{"a": "as-printed", "b": nil, "c": nil} {
		metadata := items[hexDigest([]byte(name))].(map[string]any)["metadata"].(map[string]any)
		if metadata[mediamodel.PrintedCut] != want {
			t.Errorf("%s: %v, want the printed cut %v", name, metadata, want)
		}
	}
}

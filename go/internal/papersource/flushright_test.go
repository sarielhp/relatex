package papersource

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

func testFlushGlyph(text string, left, right float64, formula int64) flushGlyph {
	return flushGlyph{left: left, right: right, top: 100, bottom: 110, em: 10, formula: formula, text: text}
}

func TestDetectFlushSplit(t *testing.T) {
	col := []reading.Extent{{Left: 100, Right: 450}}
	okLine := flushLine{
		skip: reading.SkipPlain, left: 100, right: 450, top: 100, bottom: 110,
		glyphs: []flushGlyph{
			testFlushGlyph("A", 100, 108, 0),
			testFlushGlyph("line", 111.5, 130, 0),
			testFlushGlyph("of", 133.5, 143, 0),
			testFlushGlyph("text", 146.5, 165, 0),
			testFlushGlyph("with", 350, 370, 0),
			testFlushGlyph("words", 373.5, 405, 0),
			testFlushGlyph("right.", 408.5, 450, 0),
		},
	}
	split, ok := detectFlushSplit(okLine, []flushLine{okLine}, true, col)
	if !ok || len(split) != 3 || split[0].text != "with" {
		t.Fatalf("expected split before \"with\", got ok=%v right=%+v", ok, split)
	}

	// Stretched justified line must be rejected.
	stretched := okLine
	stretched.glyphs = []flushGlyph{
		testFlushGlyph("A", 100, 110, 0),
		testFlushGlyph("wide", 135, 160, 0),
		testFlushGlyph("gap", 185, 205, 0),
		testFlushGlyph("here", 240, 270, 0),
		testFlushGlyph("too", 310, 335, 0),
		testFlushGlyph("end.", 410, 450, 0),
	}
	if _, ok := detectFlushSplit(stretched, []flushLine{stretched}, true, col); ok {
		t.Error("expected stretched line to be rejected")
	}

	// Non-plain skips (centred, flush-right, table cell) must be rejected.
	for _, skip := range []int{reading.SkipUnknown, reading.SkipCentre, reading.SkipRight} {
		other := okLine
		other.skip = skip
		if _, ok := detectFlushSplit(other, []flushLine{other}, true, col); ok {
			t.Errorf("expected skip=%d line to be rejected", skip)
		}
	}

	// A line with dot leaders inside the gap (contents entry) must be rejected.
	withLeader := okLine
	withLeader.obstacles = [][4]float64{{200, 106, 205, 109}}
	if _, ok := detectFlushSplit(withLeader, []flushLine{withLeader}, true, col); ok {
		t.Error("expected line with leader obstacle in gap to be rejected")
	}

	// A short line not reaching the column right edge must be rejected.
	shortLine := okLine
	shortLine.right = 400
	if _, ok := detectFlushSplit(shortLine, []flushLine{shortLine}, true, col); ok {
		t.Error("expected line not reaching right edge to be rejected")
	}
}

func TestApplyNodeFlushRightTextAndMath(t *testing.T) {
	col := []reading.Extent{{Left: 100, Right: 450}}
	style := &paperdoc.Style{FontName: new("LMRoman10-Regular")}
	doc := &paperdoc.Document{Nodes: map[string]*paperdoc.Node{
		"m1": {ID: "m1", Type: "math", Extra: map[string]any{"provenance": map[string]any{"formula": int64(1)}}},
		"p1": {ID: "p1", Type: "paragraph", Content: []*paperdoc.Span{
			{Type: "text", Text: new("End of proof."), Style: style},
			{Type: "math", Node: new("m1")},
		}},
		"p2": {ID: "p2", Type: "paragraph", Content: []*paperdoc.Span{
			{Type: "text", Text: new("A line of text with words at the right."), Style: style},
		}},
	}}
	// Case 1: \hfill$\blacksquare$ with no space span between text and math.
	proofLine := flushLine{
		node: "p1", skip: reading.SkipPlain, left: 100, right: 450, top: 100, bottom: 110,
		glyphs: []flushGlyph{
			testFlushGlyph("End", 100, 120, 0),
			testFlushGlyph("of", 123.5, 132, 0),
			testFlushGlyph("proof.", 135.5, 165, 0),
			testFlushGlyph("■", 441, 450, 1),
		},
	}
	applyNodeFlushRight(doc, doc.Nodes["p1"], []flushLine{proofLine}, col)
	if got := doc.Nodes["p1"].Content; len(got) != 3 || got[1].Type != "text" || *got[1].Text != flushGapText || got[1].Style != nil {
		t.Fatalf("p1 content after flush-right = %+v", got)
	}

	// Case 2: single text span split into left, fill gap, right.
	textLine := flushLine{
		node: "p2", skip: reading.SkipPlain, left: 100, right: 450, top: 100, bottom: 110,
		glyphs: []flushGlyph{
			testFlushGlyph("A", 100, 108, 0),
			testFlushGlyph("line", 111.5, 130, 0),
			testFlushGlyph("of", 133.5, 143, 0),
			testFlushGlyph("text", 146.5, 165, 0),
			testFlushGlyph("with", 320, 340, 0),
			testFlushGlyph("words", 343.5, 375, 0),
			testFlushGlyph("at", 378.5, 390, 0),
			testFlushGlyph("the", 393.5, 410, 0),
			testFlushGlyph("right.", 413.5, 450, 0),
		},
	}
	applyNodeFlushRight(doc, doc.Nodes["p2"], []flushLine{textLine}, col)
	got := doc.Nodes["p2"].Content
	if len(got) != 3 || *got[0].Text != "A line of text" || *got[1].Text != flushGapText || got[1].Style != nil || *got[2].Text != "with words at the right." || got[2].Style == nil {
		t.Fatalf("p2 content after flush-right = %+v", got)
	}

	// Case 3: justified non-last line of a multi-line paragraph must NOT be split.
	doc.Nodes["p3"] = &paperdoc.Node{ID: "p3", Type: "paragraph", Content: []*paperdoc.Span{
		{Type: "text", Text: new("A line of text with words at the right. Next line."), Style: style},
	}}
	lastShort := flushLine{node: "p3", skip: reading.SkipPlain, left: 100, right: 160, top: 112, bottom: 122,
		glyphs: []flushGlyph{testFlushGlyph("Next", 100, 125, 0), testFlushGlyph("line.", 128.5, 160, 0)}}
	applyNodeFlushRight(doc, doc.Nodes["p3"], []flushLine{textLine, lastShort}, col)
	if len(doc.Nodes["p3"].Content) != 1 {
		t.Fatalf("expected non-last line to remain untouched, got %d spans", len(doc.Nodes["p3"].Content))
	}
}

// The mark \hfill pushes to the right edge behind a display is a line of its own there; one behind words is their tail, also in the
// paragraphs behind a heading in its line.
func TestAMarkAloneOnItsLineStandsAtTheRight(t *testing.T) {
	col := []reading.Extent{{Left: 100, Right: 450}}
	line := func(left, right float64, skip int, obstacles ...[4]float64) flushLine {
		return flushLine{skip: skip, left: left, right: right, top: 100, bottom: 110, glyphs: []flushGlyph{testFlushGlyph("□", left, right, 1)}, obstacles: obstacles}
	}
	for name, test := range map[string]struct {
		lines []flushLine
		want  bool
	}{
		"at the right edge":    {[]flushLine{line(440, 450, reading.SkipPlain)}, true},
		"at the left":          {[]flushLine{line(110, 120, reading.SkipPlain)}, false},
		"the end of a line":    {[]flushLine{line(100, 450, reading.SkipPlain), line(440, 450, reading.SkipPlain)}, false},
		"a line across":        {[]flushLine{line(100, 450, reading.SkipPlain)}, false},
		"behind a drawn line":  {[]flushLine{line(440, 450, reading.SkipPlain, [4]float64{100, 104, 430, 105})}, false},
		"centred by the class": {[]flushLine{line(440, 450, reading.SkipCentre)}, false},
	} {
		if got := aloneAtRight(test.lines, col); got != test.want {
			t.Errorf("%s: %v", name, got)
		}
	}
	both := []reading.Extent{{Left: 100, Right: 450}, {Left: 100, Right: 265}, {Left: 285, Right: 450}}
	if aloneAtRight([]flushLine{line(285, 450, reading.SkipPlain)}, both) {
		t.Error("a line that fills the second column (papers/0069)")
	}
	if !aloneAtRight([]flushLine{line(440, 450, reading.SkipPlain)}, both) {
		t.Error("a mark at the right edge of the second column")
	}
	heading := "heading"
	behind := &paperdoc.Node{ID: "p", Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: &heading}}, Semantics: &paperdoc.Semantics{Kind: &heading}}
	if !flushEligible(behind, nil) {
		t.Error("a paragraph behind a heading in its line is left out")
	}
	if behind.Semantics.TitleSpans = new(int64(1)); flushEligible(behind, nil) {
		t.Error("the heading itself is taken")
	}
}

// The link of \eqref in books/0006 has invisible blanks, and its glyphs no known place: the hole before the period is no \hfill.
func TestTheRoomOfUnplacedGlyphsIsNoGap(t *testing.T) {
	line := flushLine{skip: reading.SkipPlain, left: 100, right: 450, top: 100, bottom: 110}
	line.glyphs = []flushGlyph{testFlushGlyph("in", 100, 108, 0), testFlushGlyph("formula", 111.5, 420, 0), testFlushGlyph(".", 447, 450, 0)}
	column := []reading.Extent{{Left: 100, Right: 450}}
	if _, ok := detectFlushSplit(line, []flushLine{line}, true, column); !ok {
		t.Error("a hole with nothing in it is a gap")
	}
	line.glyphs[2].beside = true
	if _, ok := detectFlushSplit(line, []flushLine{line}, true, column); ok {
		t.Error("a hole with glyphs of unknown place is no gap")
	}
}

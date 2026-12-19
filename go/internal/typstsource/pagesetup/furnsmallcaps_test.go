package pagesetup

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/frontpage"
	"github.com/sarielhp/relatex/internal/stylemodel"
)

// glyphSpec is one recorded glyph of a test word: its size and baseline y (0: none recorded).
type glyphSpec struct {
	size, baseline float64
}

// glyphWord is a test word: its text (one glyph per character), x, and per-glyph specs; one
// spec stands for every character.
type glyphWord struct {
	text  string
	x     float64
	specs []glyphSpec
}

// glyphLines lays the words out as one page (the words of a line at the line's y, from the
// first glyph's baseline) and reads its lines as furniture does.
func glyphLines(t *testing.T, lines ...[]glyphWord) [][]furnWord {
	t.Helper()
	wire := LayoutPageWire{Width: 612, Height: 792}
	for number, line := range lines {
		for _, word := range line {
			links := []layoutGlyphLink{}
			for index, char := range []rune(word.text) {
				spec := word.specs[min(index, len(word.specs)-1)]
				id := fmt.Sprintf("g%d", len(wire.Glyphs))
				glyph := layoutGlyph{ID: id, Size: spec.size, Text: string(char)}
				if spec.baseline != 0 {
					glyph.Baseline = []float64{word.x + float64(index)*5, spec.baseline}
				}
				wire.Glyphs = append(wire.Glyphs, glyph)
				links = append(links, layoutGlyphLink{Glyph: id})
			}
			y := line[0].specs[0].baseline
			box := []float64{word.x, y - 7, word.x + float64(len(word.text))*5, y}
			wire.Words = append(wire.Words, LayoutWord{Boxes: [][]float64{box}, Text: word.text, Line: number + 1, Glyphs: links})
		}
	}
	sorted, _ := furnSortedLines(layoutLines(WirePage(wire)))
	return sorted
}

// caseHead is the running head of test/cases/20261216-head-small-caps (page 2 of its layout
// record): the short title at 9.96264pt and "A PREPRINT" in \scshape\footnotesize, an
// 8.97pt capital and 7.17pt small capitals, every glyph on baseline 43.50702. capitals
// replaces PREPRINT's small capitals' sizes and baselines.
func caseHead(capitals glyphSpec) []glyphWord {
	const base = 43.50702
	full := []glyphSpec{{9.96264, base}}
	return []glyphWord{
		{"Phase-Aberration", 173.6, full}, {"Correction", 246.1, full}, {"in", 291.0, full},
		{"Shear-wave", 301.5, full}, {"Elastography", 350.3, full}, {"Imaging", 405.4, full},
		{"A", 492.8, []glyphSpec{{8.96638, base}}},
		{"PREPRINT", 502.0, []glyphSpec{{8.96638, base}, capitals}},
	}
}

// Small capitals on the line's baseline are text; real scripts, read off the stores' running
// heads, stay scripts: SO_{2n+1} (papers3/0765: 5.98pt glyphs 0.996pt under 8.97pt letters),
// H^2 (papers6/0499: a 4.98pt glyph 3.007pt over 6.97pt letters) and a script word of its
// own on its own baseline (papers6/0499's "b", 2.047pt under the line). A small glyph without
// a recorded baseline is no text.
func TestFurnScriptedReadsBaselines(t *testing.T) {
	cases := []struct {
		name string
		line []glyphWord
		want bool
	}{
		{"small caps", caseHead(glyphSpec{7.1731, 43.50702}), false},
		{"small caps one step off", caseHead(glyphSpec{7.1731, 43.50702 + furnCoordinateStep}), false},
		{"small caps two steps off", caseHead(glyphSpec{7.1731, 43.50702 + 2*furnCoordinateStep}), true},
		// A \big delimiter, larger than the line's letters and shifted to the axis, does not move
		// the line's baseline: the most glyphs share it.
		{"big delimiter", append(caseHead(glyphSpec{7.1731, 43.50702}), glyphWord{"(", 545, []glyphSpec{{11.95517, 43.50702 + 2.49}}}), false},
		{"small caps without baseline", caseHead(glyphSpec{7.1731, 0}), true},
		{"small glyphs raised", caseHead(glyphSpec{7.1731, 43.50702 - 1.494}), true},
		{"SO_{2n+1}", []glyphWord{
			{"LOCAL", 100, []glyphSpec{{8.97, 51.171}}}, {"NEWFORMS", 140, []glyphSpec{{8.97, 51.171}}},
			{"SO2n+1:", 200, []glyphSpec{{8.97, 51.171}, {8.97, 51.171}, {5.98, 52.167}, {5.98, 52.167}, {5.98, 52.167}, {5.98, 52.167}, {8.97, 51.171}}},
		}, true},
		{"H^2_b", []glyphWord{
			{"ACTION", 100, []glyphSpec{{6.97, 103.137}}}, {"ON", 140, []glyphSpec{{6.97, 103.137}}},
			{"H2", 160, []glyphSpec{{6.97, 103.137}, {4.98, 100.13}}},
		}, true},
		{"script word", []glyphWord{
			{"ACTION", 100, []glyphSpec{{6.97, 103.137}}}, {"ON", 140, []glyphSpec{{6.97, 103.137}}},
			{"b", 170, []glyphSpec{{4.98, 105.184}}},
		}, true},
	}
	for _, test := range cases {
		lines := glyphLines(t, test.line)
		if len(lines) != 1 {
			t.Fatalf("%s: %d lines", test.name, len(lines))
		}
		if got := furnScripted(lines[0]); got != test.want {
			t.Errorf("%s: scripted %v, want %v", test.name, got, test.want)
		}
	}
}

// The case's head matches its rows only through its small capitals: a full-size line of the
// same text does not (a body line differing in case only), nor does a row whose word differs
// in a full-size letter, splits the printed word, or a small-capitals word off the baseline.
// shape names the right row's recorded run ("" for a row stored without runs, which reads the
// capitals' size from the word's largest glyph); sizeSP is the run's recorded size.
func TestRecordedSmallCapsHead(t *testing.T) {
	const ninePt, tenPt = 589824, 655360
	title := "Phase-Aberration Correction in Shear-wave Elastography Imaging"
	body := []glyphWord{{"body", 100, []glyphSpec{{9.96264, 90}}}, {"text", 140, []glyphSpec{{9.96264, 90}}}}
	// papers/0060: "A preprint" in \scshape at 10pt, its A a 9.96pt capital and PREPRINT all
	// 7.97pt small capitals.
	allSmall := func(right float64) []glyphWord {
		words := caseHead(glyphSpec{7.97, 43.50702})
		words[len(words)-2].specs = []glyphSpec{{9.96264, 43.50702}}
		words[len(words)-1].specs = []glyphSpec{{right, 43.50702}}
		return words
	}
	cases := []struct {
		name   string
		head   []glyphWord
		right  string
		shape  string
		sizeSP int64
		want   int
	}{
		{"small caps", caseHead(glyphSpec{7.1731, 43.50702}), "A Preprint", "", 0, 1},
		{"small caps, sc run", caseHead(glyphSpec{7.1731, 43.50702}), "A Preprint", "sc", ninePt, 1},
		{"small caps, upright run", caseHead(glyphSpec{7.1731, 43.50702}), "A Preprint", "n", ninePt, 0},
		{"full size", caseHead(glyphSpec{8.96638, 43.50702}), "A Preprint", "", 0, 0},
		{"full size, sc run", caseHead(glyphSpec{8.96638, 43.50702}), "A Preprint", "sc", ninePt, 0},
		{"full-size letter differs", caseHead(glyphSpec{7.1731, 43.50702}), "A preprint", "sc", ninePt, 0},
		{"split word", caseHead(glyphSpec{7.1731, 43.50702}), "A Pre print", "sc", ninePt, 0},
		{"off baseline", caseHead(glyphSpec{7.1731, 42}), "A Preprint", "sc", ninePt, 0},
		{"exact", caseHead(glyphSpec{7.1731, 43.50702}), "A PREPRINT", "", 0, 1},
		{"all small capitals, sc run", allSmall(7.97), "A preprint", "sc", tenPt, 1},
		{"all small capitals, upright run", allSmall(7.97), "A preprint", "n", tenPt, 0},
		{"all small capitals, no runs", allSmall(7.97), "A preprint", "", 0, 0},
		{"glyphs over the run size", allSmall(9.96264), "A preprint", "sc", ninePt, 0},
	}
	for _, test := range cases {
		lines := glyphLines(t, test.head, body)
		page := LayoutPage{Width: 612, Height: 792}
		for _, line := range lines {
			for _, word := range line {
				page.Words = append(page.Words, LayoutWord{Boxes: [][]float64{{word.x0, word.y0, word.x1, word.y1}}, Text: word.text, Glyphs: word.glyphs})
			}
		}
		right := frontpage.Decoration{Page: 2, Source: furnOutputPageSource, Text: test.right}
		if test.shape != "" {
			style := &stylemodel.Style{Shape: test.shape, SizeSP: test.sizeSP}
			right.HasRuns, right.Runs = true, []frontpage.DecorationRun{{Text: test.right, Style: style, HasStyle: true}}
		}
		rows := []frontpage.Decoration{{Page: 2, Source: furnOutputPageSource, Text: title}, right}
		if got := furnStyledEdges(page, furnRecordOf(rows)[2], furnStylesOf(rows)[2]).head; got != test.want {
			t.Errorf("%s: %d head lines, want %d", test.name, got, test.want)
		}
	}
}

// A row's words keep their bounds through compaction.
func TestFurnRowBounds(t *testing.T) {
	row := furnRowOf("A Pre print", furnRowRuns{})
	if row.text != "APreprint" {
		t.Fatalf("text %q", row.text)
	}
	var got strings.Builder
	for _, bound := range row.bounds {
		got.WriteString(map[bool]string{true: "|", false: "."}[bound])
	}
	if got.String() != "||..|....|" {
		t.Errorf("bounds %s", got.String())
	}
}

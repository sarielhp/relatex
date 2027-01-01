package papersource

import (
	"testing"

	"github.com/sarielhp/relatex/internal/assets"
	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

func TestCentredRunRejectsFullWidthPair(t *testing.T) {
	const pt = 65536
	col := []reading.Extent{{Left: 100, Right: 400}}
	makeRun := func(raw ...[4]int64) printedRun {
		boxes, left, top := shiftToCorner(raw)
		return printedRun{left: left, top: top, boxes: boxes}
	}
	// Two pictures touching the left and right edges (A \hfill B): not centred.
	edgeToEdge := makeRun([4]int64{100 * pt, 200 * pt, 160 * pt, 240 * pt}, [4]int64{340 * pt, 200 * pt, 400 * pt, 240 * pt})
	if centredRun(edgeToEdge, col) {
		t.Fatalf("full-width pair A\\hfill B was treated as centred")
	}
	// Two pictures genuinely centred with room on both sides: centred.
	centred := makeRun([4]int64{180 * pt, 200 * pt, 240 * pt, 240 * pt}, [4]int64{260 * pt, 200 * pt, 320 * pt, 240 * pt})
	if !centredRun(centred, col) {
		t.Fatalf("centred pair was not treated as centred")
	}
	// A single picture spanning the column still counts as centred.
	single := makeRun([4]int64{100 * pt, 200 * pt, 400 * pt, 240 * pt})
	if !centredRun(single, col) {
		t.Fatalf("single full-width picture was not treated as centred")
	}
}

func TestAlignPicturesRecordsParagraphPlacesFromDrawnAndIncluded(t *testing.T) {
	const pt = 65536
	srcA, srcB, srcC, srcD := "rendered/a.pdf", "rendered/b.pdf", "rendered/c.pdf", "rendered/d.pdf"
	img := func(id, src string, w, h int64) *paperdoc.Span {
		s := sizedImage(id, w, h)
		if src != "" {
			s.Source = &src
		}
		return s
	}
	space := " "
	words := "Words before"
	parFill := &paperdoc.Node{ID: "p-fill", Type: "paragraph", Content: []*paperdoc.Span{
		img("a", srcA, 60*pt, 30*pt), img("b", srcB, 40*pt, 36*pt),
	}}
	parCentred := &paperdoc.Node{ID: "p-center", Type: "paragraph", Content: []*paperdoc.Span{
		img("c", srcC, 60*pt, 30*pt), {Type: "text", Text: &space}, img("d", srcD, 40*pt, 36*pt),
	}}
	parWords := &paperdoc.Node{ID: "p-words", Type: "paragraph", Content: []*paperdoc.Span{
		{Type: "text", Text: &words}, img("w1", "", 60*pt, 30*pt), img("w2", "", 40*pt, 36*pt),
	}}
	odd, textW := int64(4063232), int64(22609920)
	doc := &paperdoc.Document{
		Root:       "doc",
		BlockOrder: []string{"p-fill", "p-center", "p-words"},
		PageGeometry: &paperdoc.PageGeometry{
			OddSideMarginSP: &odd,
			TextWidthSP:     &textW,
			ColumnWidthSP:   &textW,
		},
		Nodes: map[string]*paperdoc.Node{
			"doc":      {ID: "doc", Type: "document", Children: []string{"p-fill", "p-center", "p-words"}},
			"p-fill":   parFill,
			"p-center": parCentred,
			"p-words":  parWords,
		},
	}
	// Drawn pictures on page 1: column left = 133.77 bp, right = 477.48 bp (width = 343.71 bp).
	cropped := map[string][]assets.DrawnPicture{
		srcA: {{Page: 1, Box: [4]float64{133.77, 170, 190.86, 200}}},
		srcB: {{Page: 1, Box: [4]float64{443.06, 164, 477.48, 200}}},
		srcC: {{Page: 1, Box: [4]float64{249.91, 240, 307.00, 270}}},
		srcD: {{Page: 1, Box: [4]float64{326.92, 234, 361.34, 270}}},
	}
	src := &Source{pictures: cropped}
	src.alignPictures(doc, nil, nil, nil)
	if parFill.Align != nil {
		t.Errorf("full-width pair got align = %q, want nil", *parFill.Align)
	}
	if parFill.Semantics == nil || parFill.Semantics.WidthSP == nil || len(parFill.Semantics.Extra[paperdoc.PlacesKey].([]any)) != 2 {
		t.Fatalf("full-width pair missing places: %+v", parFill.Semantics)
	}
	if parCentred.Align == nil || *parCentred.Align != reading.Centred {
		t.Errorf("centred pair got align = %v, want center", parCentred.Align)
	}
	if parCentred.Semantics == nil || len(parCentred.Semantics.Extra[paperdoc.PlacesKey].([]any)) != 2 {
		t.Fatalf("centred pair missing places: %+v", parCentred.Semantics)
	}
	if parWords.Semantics != nil {
		t.Errorf("paragraph with words should not get picture places: %+v", parWords.Semantics)
	}
}

// A table or a row of pictures that fills a narrow column stands in the middle of the wider page.
func TestWhatFillsItsColumnIsCentred(t *testing.T) {
	columns := []reading.Extent{{Left: 61, Right: 373}, {Left: 387, Right: 699}}
	for _, test := range []struct {
		left, right float64
		want        bool
	}{{61, 379, true}, {61, 373, true}, {63, 350, true}, {61, 300, false}, {61, 404.2, true}, {61, 420, false}, {390, 690, true}} {
		if got := fillsColumn(reading.Extent{Left: test.left, Right: test.right}, columns); got != test.want {
			t.Errorf("table from %g to %g: %v", test.left, test.right, got)
		}
	}
	for gap, want := range map[float64]bool{4: true, 60: false} {
		if got := (pictureRow{extent: reading.Extent{Left: 61, Right: 370}, gap: gap}).fills(columns); got != want {
			t.Errorf("pictures %g apart: %v", gap, got)
		}
	}
}

// The lines of a drawing may reach out of its box at one side: it still stands in the middle of its float.
func TestADrawingAboutTheMiddle(t *testing.T) {
	columns := []reading.Extent{{Left: 100, Right: 500}}
	for _, test := range []struct {
		left, right float64
		want        bool
	}{{210, 390, true}, {230, 420, true}, {260, 440, false}, {100, 280, false}, {120, 480, false}} {
		run := printedRun{boxes: [][4]int64{{geometry.BPToSP(test.left), 0, geometry.BPToSP(test.right), 100}}}
		if got := aboutTheMiddle(run, columns); got != test.want {
			t.Errorf("drawing from %g to %g: %v", test.left, test.right, got)
		}
	}
}

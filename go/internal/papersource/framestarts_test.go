package papersource

import (
	"slices"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

// framePage is a page on which the paragraphs a, b and c stand 20 bp apart from 100 on, and the rules of a frame 90 bp wide and h high whose upper
// one is at top.
func framePage(top, h float64) (*lineReader, []pdfHorizRule, []pdfHorizRule) {
	reader := &lineReader{places: map[string][]linePlace{}, lines: map[string][]reading.Extent{}}
	for at, id := range []string{"a", "b", "c"} {
		reader.places[id] = []linePlace{{1, 100 + 20*float64(at)}}
		reader.lines[id] = []reading.Extent{{Left: 60, Right: 120}}
	}
	across := func(y float64) pdfHorizRule { return pdfHorizRule{left: 50, right: 140, top: y, bottom: y + 0.4} }
	side := func(x float64) pdfHorizRule {
		return pdfHorizRule{left: x, right: x + 0.4, top: top + 0.4, bottom: top + 0.4 + h}
	}
	return reader, []pdfHorizRule{across(top), across(top + 0.4 + h)}, []pdfHorizRule{side(50), side(139.6)}
}

func frameRules(widthBP, heightBP float64) (across, upright *paperdoc.Span) {
	const bp = 65781.76
	width, height, thin, none := int64(widthBP*bp), int64(heightBP*bp), int64(26214), int64(0)
	return &paperdoc.Span{Type: "rule", WidthSP: &width, HeightSP: &thin, DepthSP: &none}, &paperdoc.Span{Type: "rule", WidthSP: &thin, HeightSP: &height, DepthSP: &none}
}

func startsOn(document *paperdoc.Document, reader *lineReader, printed, upright []pdfHorizRule) map[string]frameStart {
	s := &Source{}
	s.keepFrameStarts(document, reader, frameTails(document, reader.places), map[int][]pdfHorizRule{1: printed}, map[int][]pdfHorizRule{1: upright})
	return s.frameStarts
}

// The four rules behind the last paragraph are printed around it and the one before it, and not around the first.
func TestAFrameBeginsWhereItIsPrinted(t *testing.T) {
	across, upright := frameRules(90, 45)
	document := frameTestDocument(frameParagraph("a", ownFlow(1), "a"), frameParagraph("b", ownFlow(2), "b"), frameParagraph("c", ownFlow(3), "c"))
	document.Nodes["c"].Content = append(document.Nodes["c"].Content, across, upright, upright, across)
	reader, printed, sides := framePage(105, 45)
	if got := startsOn(document, reader, printed, sides)["c"]; got != (frameStart{"b", false}) {
		t.Fatalf("start %+v", got)
	}
	if got := startsOn(document, reader, nil, nil); len(got) != 0 {
		t.Fatalf("without a printed frame: %+v", got)
	}
}

// The rules of a frame around one paragraph go around its text, and a title it opens with stays its title.
func TestTheRulesOfAFrameGoAroundItsParagraph(t *testing.T) {
	across, upright := frameRules(90, 18)
	document := frameTestDocument(frameParagraph("a", ownFlow(1), "a"), frameParagraph("b", ownFlow(2), "b"), frameParagraph("c", ownFlow(3), "Title", "text"))
	node, title := document.Nodes["c"], int64(1)
	node.Content = append(node.Content, across, upright, upright, across)
	node.Semantics = &paperdoc.Semantics{TitleSpans: &title}
	reader, printed, sides := framePage(125, 18)
	startsOn(document, reader, printed, sides)
	if !slices.Equal(node.Content[:2], []*paperdoc.Span{across, upright}) || *node.Content[2].Text != "Title" || len(node.Content) != 6 || *node.Semantics.TitleSpans != 3 {
		t.Fatalf("content %+v, title %d", node.Content, *node.Semantics.TitleSpans)
	}
}

// Rules above and below alone are a frame where the print has the upright ones at their ends, and two lines elsewhere.
func TestAFrameWhoseSidesOnlyThePrintHas(t *testing.T) {
	across, _ := frameRules(90, 45)
	build := func() *paperdoc.Document {
		document := frameTestDocument(frameParagraph("a", ownFlow(1), "a"), frameParagraph("b", ownFlow(2)), frameParagraph("c", ownFlow(3), "c"))
		document.Nodes["b"].Content = append([]*paperdoc.Span{across}, frameParagraph("x", ownFlow(2), "b").Content...)
		document.Nodes["c"].Content = append(document.Nodes["c"].Content, across)
		return document
	}
	reader, printed, sides := framePage(105, 45)
	document := build()
	starts := startsOn(document, reader, printed, sides)
	if starts["c"] != (frameStart{"b", true}) {
		t.Fatalf("starts %+v", starts)
	}
	(&Source{frameStarts: starts}).frameLists(document)
	if got := framedChildren(t, document, "root"); !slices.Equal(got, []string{"b", "c"}) {
		t.Fatalf("framed %v", got)
	}
	if got := startsOn(build(), reader, printed, nil); len(got) != 0 {
		t.Fatalf("two lines are a frame: %+v", got)
	}
}

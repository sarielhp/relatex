package typstsource

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

const (
	slideBodySP  = int64(655360)  // 10 TeX pt
	slideTitleSP = int64(1132462) // 17.28 TeX pt (slides/0019's frametitle and section pages)
	slideSmallSP = int64(524288)  // 8 TeX pt
)

func slideSpan(text string, sizeSP int64) *paperdoc.Span {
	return &paperdoc.Span{Type: "text", Text: &text, Style: &paperdoc.Style{SizeSP: &sizeSP}}
}

func slidePara(id, text string, sizeSP int64) *paperdoc.Node {
	return &paperdoc.Node{ID: id, Type: "paragraph", Content: []*paperdoc.Span{slideSpan(text, sizeSP)}}
}

func slideHeading(id, text string) *paperdoc.Node {
	kind := "heading"
	level := int64(1)
	printed := ""
	return &paperdoc.Node{ID: id, Type: "heading",
		Content:   []*paperdoc.Span{slideSpan(text, slideTitleSP)},
		Semantics: &paperdoc.Semantics{Kind: &kind, Level: &level, PrintedNumber: &printed}}
}

// slideDocument is a minimal deck as the collector records one (slides/0019, slides/0005):
// a title-page paragraph, then frame sections (a level-1 heading opening each), the first
// frame closing with a section page's title paragraph.
func slideDocument() *paperdoc.Document {
	section := func(id string, children ...string) *paperdoc.Node {
		kind := "heading"
		level := int64(1)
		printed := ""
		return &paperdoc.Node{ID: id, Type: "section", Children: children,
			Semantics: &paperdoc.Semantics{Kind: &kind, Level: &level, PrintedNumber: &printed}}
	}
	nodes := map[string]*paperdoc.Node{}
	add := func(node *paperdoc.Node) string { nodes[node.ID] = node; return node.ID }
	root := &paperdoc.Node{ID: "root", Type: "document", Children: []string{
		add(slidePara("t", "Deck Title", slideTitleSP)),
		add(section("s1", add(slideHeading("h1", "First Frame")), add(slidePara("b1", "Body one.", slideBodySP)), add(slidePara("sp", "Next Section", slideTitleSP)))),
		add(section("s2", add(slideHeading("h2", "Second Frame")), add(slidePara("b2", "Body two.", slideBodySP)))),
	}}
	nodes["root"] = root
	return &paperdoc.Document{Root: "root", Nodes: nodes, Labels: map[string]*paperdoc.Label{}}
}

func slideExporter(document *paperdoc.Document, page pageSetup) *exporter {
	parents := map[string]string{}
	for id, node := range document.Nodes {
		for _, child := range node.Children {
			parents[child] = id
		}
	}
	return &exporter{
		document: document, nodes: document.Nodes, parents: parents,
		page: page, math: &mathWriter{},
		labels: map[string]string{}, labelsByTarget: map[string][]string{},
		placed: map[string]string{}, consumed: map[string]bool{},
		bibliography: map[string][]citationEntry{}, tags: map[string][]string{},
		series: map[string]*series{},
	}
}

// The deck test is the recorded geometry alone (slides.go): derived, slide-sized, one column.
func TestSlideDeckDetectedByGeometryAlone(t *testing.T) {
	slide := pageSetup{width: 362.83, height: 272.13, columns: 1, derived: true, textSize: 10}
	cases := []struct {
		name string
		page pageSetup
		want bool
	}{
		{"derived slide page", slide, true},
		{"letter page", pageSetup{width: 612, height: 792, columns: 1, derived: true}, false},
		{"landscape A4 is over 500pt wide", pageSetup{width: 595.28, height: 420.94, columns: 1, derived: true}, false},
		{"small portrait page", pageSetup{width: 362.83, height: 500, columns: 1, derived: true}, false},
		{"square page", pageSetup{width: 400, height: 400, columns: 1, derived: true}, false},
		{"slide size without a layout", pageSetup{width: 362.83, height: 272.13, columns: 1, derived: false}, false},
		{"slide size in two columns", pageSetup{width: 362.83, height: 272.13, columns: 2, derived: true}, false},
	}
	for _, test := range cases {
		e := &exporter{page: test.page}
		if got := e.slideDeck(); got != test.want {
			t.Errorf("%s: slideDeck = %v, want %v", test.name, got, test.want)
		}
	}
}

// A frame title's recorded size: the modal size over its characters (a footnote mark at
// another size does not move it), in bp.
func TestHeadingSizePt(t *testing.T) {
	node := &paperdoc.Node{Content: []*paperdoc.Span{
		slideSpan("Monte Carlo method", slideTitleSP), slideSpan("1", slideSmallSP)}}
	want := rubyRound(geometry.SPToBP(float64(slideTitleSP)))
	if got := headingSizePt(node); got != want {
		t.Errorf("heading size = %v, want %v", got, want)
	}
	if got := headingSizePt(&paperdoc.Node{Content: []*paperdoc.Span{{Type: "text", Text: strPtr("plain")}}}); got != 0 {
		t.Errorf("sizeless heading size = %v, want 0", got)
	}
}

func strPtr(text string) *string { return &text }

// A section page's paragraph: one short line at one size well above normalsize.
func TestSectionPagePara(t *testing.T) {
	e := &exporter{page: pageSetup{width: 362.83, height: 272.13, columns: 1, derived: true, textSize: 9.96}}
	title := slidePara("x", "Next Section", slideTitleSP)
	if !e.sectionPagePara(title) {
		t.Errorf("large uniform short paragraph not a section page")
	}
	body := slidePara("x", "Body text at normalsize.", slideBodySP)
	if e.sectionPagePara(body) {
		t.Errorf("normalsize paragraph taken for a section page")
	}
	mixed := &paperdoc.Node{ID: "x", Type: "paragraph", Content: []*paperdoc.Span{
		slideSpan("Mixed ", slideTitleSP), slideSpan("sizes", slideSmallSP)}}
	if e.sectionPagePara(mixed) {
		t.Errorf("mixed-size paragraph taken for a section page")
	}
	long := slidePara("x", strings.Repeat("word ", 30), slideTitleSP)
	if e.sectionPagePara(long) {
		t.Errorf("long paragraph taken for a section page")
	}
	plain := &exporter{page: pageSetup{width: 612, height: 792, columns: 1, derived: true, textSize: 9.96}}
	if plain.sectionPagePara(title) {
		t.Errorf("section page recognised on a non-slide page")
	}
}

// Each frame on its own page, its title at the recorded size; the closing section page on
// its own page too; nothing paginated differently on a non-slide page.
func TestSlideFramesOnOwnPages(t *testing.T) {
	slidePage := pageSetup{width: 362.83, height: 272.13, left: 10, right: 10, top: 12, bottom: 20,
		columns: 1, derived: true, textSize: 9.96}
	size := formatPoints(rubyRound(geometry.SPToBP(float64(slideTitleSP))))

	e := slideExporter(slideDocument(), slidePage)
	out := e.renderDocument()
	title := "#block[#set text(size: " + size + "); First Frame]"
	second := "#block[#set text(size: " + size + "); Second Frame]"
	sectionPage := "#block(width: 100%)[#set text(size: " + size + "); Next Section]"
	for _, want := range []string{title, second, sectionPage} {
		if !strings.Contains(out, want) {
			t.Errorf("slide output lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "#text(size:") {
		t.Errorf("slide output carries a #text(size:) run (the source lint refuses them):\n%s", out)
	}
	if breaks := strings.Count(out, "#pagebreak()"); breaks != 3 {
		t.Errorf("slide output has %d pagebreaks, want 3 (before each frame and the section page):\n%s", breaks, out)
	}
	// Each break stands directly before its title line.
	for _, frame := range []string{title, second} {
		if !strings.Contains(out, "#pagebreak()\n= "+frame) {
			t.Errorf("pagebreak not before frame title %q:\n%s", frame, out)
		}
	}
	if !strings.Contains(out, "#pagebreak()\n\n#v(1fr)\n"+sectionPage) {
		t.Errorf("pagebreak not before the section page %q:\n%s", sectionPage, out)
	}

	letter := slidePage
	letter.width, letter.height = 612, 792
	out = slideExporter(slideDocument(), letter).renderDocument()
	if strings.Contains(out, "#pagebreak()") || strings.Contains(out, "#set text(size: "+size+")") {
		t.Errorf("non-slide document paginated or sized as a deck:\n%s", out)
	}
}

// A frame body is wrapped in the fit call under its unscaled title (the heading line is
// passed only to be measured), the section page closing the frame stays outside the wrap,
// and a non-slide page carries neither the wrap nor the helper.
func TestSlideFrameFitWrapsBody(t *testing.T) {
	slidePage := pageSetup{width: 362.83, height: 272.13, left: 10, right: 10, top: 12, bottom: 20,
		columns: 1, derived: true, textSize: 9.96}
	size := formatPoints(rubyRound(geometry.SPToBP(float64(slideTitleSP))))
	e := slideExporter(slideDocument(), slidePage)
	out := e.renderDocument()
	first := "#ltd-slide-fit([= #block[#set text(size: " + size + "); First Frame]], [\nBody one.\n])"
	if !strings.Contains(out, first) {
		t.Errorf("first frame body not wrapped to fit:\n%s", out)
	}
	second := "#ltd-slide-fit([= #block[#set text(size: " + size + "); Second Frame]], [\nBody two.\n])"
	if !strings.Contains(out, second) {
		t.Errorf("second frame body not wrapped to fit:\n%s", out)
	}
	// The section page closing the first frame is outside its wrap, on its own page.
	if strings.Contains(first, "Next Section") {
		t.Errorf("section page inside the frame wrap: %q", first)
	}
	if fit := strings.Index(out, first); fit < 0 || !strings.Contains(out[fit:], "#pagebreak()\n\n#v(1fr)") {
		t.Errorf("section page does not follow the first frame's wrap on its own page:\n%s", out)
	}
	// The helper is defined for a deck (measuring and scaling, never cutting), and only there.
	if setup := e.slideFitSetup(); !strings.Contains(setup, "measure([#body") ||
		!strings.Contains(setup, "if f < 0.4 or (tabbed and f < 0.85) { body }") ||
		!strings.Contains(setup, "scale(x: f * 100%, y: f * 100%, reflow: true, box(width: size.width, body))") {
		t.Errorf("deck fit setup does not measure and scale:\n%s", setup)
	}
	if !strings.Contains(out, "#let ltd-slide-fit(title, body, boxed: false, tabbed: false) = layout(size => {") {
		t.Errorf("deck output lacks the fit helper:\n%s", out)
	}
	letter := slidePage
	letter.width, letter.height = 612, 792
	plain := slideExporter(slideDocument(), letter)
	if setup := plain.slideFitSetup(); setup != "" {
		t.Errorf("non-slide fit setup = %q, want empty", setup)
	}
	if out := plain.renderDocument(); strings.Contains(out, "ltd-slide-fit") {
		t.Errorf("non-slide document fitted as a deck:\n%s", out)
	}
}

// A frame body measure cannot take is left unwrapped: a footnote (measure would register
// its entry for the next page), a pagebreak (the frame is already split), and abstract
// blocks (their bracket opens in one output and closes in another).
func TestSlideFrameFitSkipsUnmeasurable(t *testing.T) {
	slidePage := pageSetup{width: 362.83, height: 272.13, left: 10, right: 10, top: 12, bottom: 20,
		columns: 1, derived: true, textSize: 9.96}
	e := slideExporter(slideDocument(), slidePage)
	e.headingInfo = map[string]*headingInfo{
		"h1": {level: 1}, "h2": {level: 1}, "t": {level: 1},
	}
	ids := []string{"h1", "b1", "h2", "b2", "t", "b1"}
	outputs := []string{
		"#pagebreak()\n= First", "Body#footnote[note] one.",
		"#pagebreak()\n= Second", "Body\n#pagebreak()\ntwo.",
		"= NoBreak", "Body three.", // a heading opening no page is not at a page top
	}
	got := e.slideFrameFit(ids, outputs)
	if strings.Join(got, "\n") != strings.Join(outputs, "\n") {
		t.Errorf("unmeasurable frames wrapped:\n%s", strings.Join(got, "\n"))
	}
	e.abstractBlocks = []string{"b1"}
	got = e.slideFrameFit(ids[:2], []string{outputs[0], "Plain body."})
	if strings.Contains(got[1], "ltd-slide-fit") {
		t.Errorf("abstract frame body wrapped:\n%s", got[1])
	}
	// The same plain body wraps once the guards lift.
	e.abstractBlocks = nil
	got = e.slideFrameFit(ids[:2], []string{outputs[0], "Plain body."})
	if want := "#ltd-slide-fit([= First], [\nPlain body.\n])"; got[1] != want {
		t.Errorf("plain frame body = %q, want %q", got[1], want)
	}
	// A body holding percentage-width content takes the boxed branch of the fit.
	got = e.slideFrameFit(ids[:2], []string{outputs[0], `#image("f.svg", width: 100%)`})
	if want := "#ltd-slide-fit([= First], [\n#image(\"f.svg\", width: 100%)\n], boxed: true)"; got[1] != want {
		t.Errorf("percentage-width frame body = %q, want %q", got[1], want)
	}
	// A footnote in the title leaves the frame unwrapped: measuring the title would
	// register its entry for a following page, and a body scaled to fill the page leaves
	// the heading footnote's entry no room at its foot.
	got = e.slideFrameFit(ids[:2], []string{"#pagebreak()\n= First#footnote[note]", "Plain body."})
	if got[1] != "Plain body." {
		t.Errorf("footnoted title frame body wrapped: %q", got[1])
	}
	// A body defining a theorem kind is left alone (see slideUnfit); a body holding a
	// table is wrapped tabbed, so it scales only within the tables check's tolerance.
	got = e.slideFrameFit(ids[:2], []string{outputs[0], "#let theorem = ltd-theorem(\"x\", [Theorem])\nText."})
	if got[1] != "#let theorem = ltd-theorem(\"x\", [Theorem])\nText." {
		t.Errorf("defining body wrapped:\n%s", got[1])
	}
	// A body setting a rule at its line start (an equation numbering set before the first
	// numbered display) is left alone: inside the call the set would end with the frame.
	for _, rule := range []string{"#set math.equation(numbering: \"(1)\")", "#show heading: it => it"} {
		got = e.slideFrameFit(ids[:2], []string{outputs[0], rule + "\n$ x $"})
		if got[1] != rule+"\n$ x $" {
			t.Errorf("rule-setting body wrapped:\n%s", got[1])
		}
	}
	got = e.slideFrameFit(ids[:2], []string{outputs[0], "#table(columns: 2)[a][b]"})
	if want := "#ltd-slide-fit([= First], [\n#table(columns: 2)[a][b]\n], tabbed: true)"; got[1] != want {
		t.Errorf("table frame body = %q, want %q", got[1], want)
	}
}

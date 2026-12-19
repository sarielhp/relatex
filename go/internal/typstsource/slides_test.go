package typstsource

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
	"github.com/sarielhp/relatex/internal/typstsource/slides"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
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

func slideExporter(document *paperdoc.Document, page pagesetup.PageSetup) *testWriter {
	parents := map[string]string{}
	for id, node := range document.Nodes {
		for _, child := range node.Children {
			parents[child] = id
		}
	}
	e := seeded(&testWriter{}, core.LabelState{Names: map[string]string{}, ByTarget: map[string][]string{}, Placed: map[string]string{}})
	e.ctx = core.New(core.DocFacts{Document: document, Nodes: document.Nodes}, driver{})
	installUnits(e.ctx)
	e.ctx.Page = page
	e.ctx.Parents = core.NewParents(parents)
	return e
}

// Each frame on its own page, its title at the recorded size; the closing section page on
// its own page too; nothing paginated differently on a non-slide page.
func TestSlideFramesOnOwnPages(t *testing.T) {
	slidePage := pagesetup.PageSetup{Width: 362.83, Height: 272.13, Left: 10, Right: 10, Top: 12, Bottom: 20,
		Columns: 1, Derived: true, TextSize: 9.96}
	size := strtext.FormatPoints(strtext.RubyRound(geometry.SPToBP(float64(slideTitleSP))))

	e := slideExporter(slideDocument(), slidePage)
	out := renderDocument(e.ctx)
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
	letter.Width, letter.Height = 612, 792
	out = renderDocument(slideExporter(slideDocument(), letter).ctx)
	if strings.Contains(out, "#pagebreak()") || strings.Contains(out, "#set text(size: "+size+")") {
		t.Errorf("non-slide document paginated or sized as a deck:\n%s", out)
	}
}

// A frame body is wrapped in the fit call under its unscaled title (the heading line is
// passed only to be measured), the section page closing the frame stays outside the wrap,
// and a non-slide page carries neither the wrap nor the helper.
func TestSlideFrameFitWrapsBody(t *testing.T) {
	slidePage := pagesetup.PageSetup{Width: 362.83, Height: 272.13, Left: 10, Right: 10, Top: 12, Bottom: 20,
		Columns: 1, Derived: true, TextSize: 9.96}
	size := strtext.FormatPoints(strtext.RubyRound(geometry.SPToBP(float64(slideTitleSP))))
	e := slideExporter(slideDocument(), slidePage)
	out := renderDocument(e.ctx)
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
	if setup := slides.SlideFitSetup(e.ctx); !strings.Contains(setup, "measure([#body") ||
		!strings.Contains(setup, "if f < 0.4 or (tabbed and f < 0.85) { body }") ||
		!strings.Contains(setup, "scale(x: f * 100%, y: f * 100%, reflow: true, box(width: size.width, body))") {
		t.Errorf("deck fit setup does not measure and scale:\n%s", setup)
	}
	if !strings.Contains(out, "#let ltd-slide-fit(title, body, boxed: false, tabbed: false) = layout(size => {") {
		t.Errorf("deck output lacks the fit helper:\n%s", out)
	}
	letter := slidePage
	letter.Width, letter.Height = 612, 792
	plain := slideExporter(slideDocument(), letter)
	if setup := slides.SlideFitSetup(plain.ctx); setup != "" {
		t.Errorf("non-slide fit setup = %q, want empty", setup)
	}
	if out := renderDocument(plain.ctx); strings.Contains(out, "ltd-slide-fit") {
		t.Errorf("non-slide document fitted as a deck:\n%s", out)
	}
}

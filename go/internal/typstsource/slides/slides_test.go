package slides

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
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

func slideSpanNoSize(text string) *paperdoc.Span {
	span := slideSpan(text, 0)
	span.Style = nil
	return span
}

func slidePara(id, text string, sizeSP int64) *paperdoc.Node {
	return &paperdoc.Node{ID: id, Type: "paragraph", Content: []*paperdoc.Span{slideSpan(text, sizeSP)}}
}

type headingInfo struct {
	level int
	runin bool
}

type slideTestHost struct {
	core.Renderer
	page        pagesetup.PageSetup
	headingInfo map[string]*headingInfo
}

// slideTestFront is the front matter the deck reads: its abstract blocks.
type slideTestFront struct {
	core.FrontMatter
	abstractBlocks []string
}

func (f *slideTestFront) AbstractBlocks() []string   { return f.abstractBlocks }
func (f *slideTestFront) PrintsTitleOrAuthors() bool { return false }

// slideTestHeadings is the heading facts a deck test gives.
type slideTestHeadings map[string]*headingInfo

func (h slideTestHeadings) Level(id string) (int, bool) {
	heading, ok := h[id]
	if ok {
		return heading.level, true
	}
	return 0, false
}

func (h slideTestHeadings) RunIn(id string) bool {
	heading, ok := h[id]
	return ok && heading.runin
}

func (slideTestHeadings) Numbered(string) bool { return false }

func (slideTestHeadings) BeginPass(*core.Ctx) {}

// The deck test is the recorded geometry alone (slides.go): derived, slide-sized, one column.
func TestSlideDeckDetectedByGeometryAlone(t *testing.T) {
	slide := pagesetup.PageSetup{Width: 362.83, Height: 272.13, Columns: 1, Derived: true, TextSize: 10}
	cases := []struct {
		name string
		page pagesetup.PageSetup
		want bool
	}{
		{"derived slide page", slide, true},
		{"letter page", pagesetup.PageSetup{Width: 612, Height: 792, Columns: 1, Derived: true}, false},
		{"landscape A4 is over 500pt wide", pagesetup.PageSetup{Width: 595.28, Height: 420.94, Columns: 1, Derived: true}, false},
		{"small portrait page", pagesetup.PageSetup{Width: 362.83, Height: 500, Columns: 1, Derived: true}, false},
		{"square page", pagesetup.PageSetup{Width: 400, Height: 400, Columns: 1, Derived: true}, false},
		{"slide size without a layout", pagesetup.PageSetup{Width: 362.83, Height: 272.13, Columns: 1, Derived: false}, false},
		{"slide size in two columns", pagesetup.PageSetup{Width: 362.83, Height: 272.13, Columns: 2, Derived: true}, false},
	}
	for _, test := range cases {
		ctx := slideTestCtx(core.DocFacts{}, &slideTestHost{page: test.page})
		if got := slideDeck(ctx); got != test.want {
			t.Errorf("%s: slideDeck = %v, want %v", test.name, got, test.want)
		}
	}
}

// A frame title's recorded size: the modal size over its characters (a footnote mark at
// another size does not move it), in bp.
func TestHeadingSizePt(t *testing.T) {
	node := &paperdoc.Node{Content: []*paperdoc.Span{
		slideSpan("Monte Carlo method", slideTitleSP), slideSpan("1", slideSmallSP)}}
	want := strtext.RubyRound(geometry.SPToBP(float64(slideTitleSP)))
	if got := headingSizePt(node); got != want {
		t.Errorf("heading size = %v, want %v", got, want)
	}
	if got := headingSizePt(&paperdoc.Node{Content: []*paperdoc.Span{slideSpanNoSize("plain")}}); got != 0 {
		t.Errorf("sizeless heading size = %v, want 0", got)
	}
}

// A section page's paragraph: one short line at one size well above normalsize.
func TestSectionPagePara(t *testing.T) {
	ctx := slideTestCtx(core.DocFacts{}, &slideTestHost{page: pagesetup.PageSetup{Width: 362.83, Height: 272.13, Columns: 1, Derived: true, TextSize: 9.96}})
	title := slidePara("x", "Next Section", slideTitleSP)
	if !SectionPagePara(ctx, title) {
		t.Errorf("large uniform short paragraph not a section page")
	}
	body := slidePara("x", "Body text at normalsize.", slideBodySP)
	if SectionPagePara(ctx, body) {
		t.Errorf("normalsize paragraph taken for a section page")
	}
	mixed := slidePara("x", "Mixed ", slideTitleSP)
	mixed.Content = append(mixed.Content, slideSpan("sizes", slideSmallSP))
	if SectionPagePara(ctx, mixed) {
		t.Errorf("mixed-size paragraph taken for a section page")
	}
	long := slidePara("x", strings.Repeat("word ", 30), slideTitleSP)
	if SectionPagePara(ctx, long) {
		t.Errorf("long paragraph taken for a section page")
	}
	plain := slideTestCtx(core.DocFacts{}, &slideTestHost{page: pagesetup.PageSetup{Width: 612, Height: 792, Columns: 1, Derived: true, TextSize: 9.96}})
	if SectionPagePara(plain, title) {
		t.Errorf("section page recognised on a non-slide page")
	}
}

// A frame body measure cannot take is left unwrapped: a footnote (measure would register
// its entry for the next page), a pagebreak (the frame is already split), and abstract
// blocks (their bracket opens in one output and closes in another).
func TestSlideFrameFitSkipsUnmeasurable(t *testing.T) {
	slidePage := pagesetup.PageSetup{Width: 362.83, Height: 272.13, Left: 10, Right: 10, Top: 12, Bottom: 20,
		Columns: 1, Derived: true, TextSize: 9.96}
	h := &slideTestHost{page: slidePage}
	h.headingInfo = map[string]*headingInfo{
		"h1": {level: 1}, "h2": {level: 1}, "t": {level: 1},
	}
	ctx := slideTestCtx(core.DocFacts{}, h)
	front := &slideTestFront{}
	ctx.Front = front
	ids := []string{"h1", "b1", "h2", "b2", "t", "b1"}
	outputs := []string{
		"#pagebreak()\n= First", "Body#footnote[note] one.",
		"#pagebreak()\n= Second", "Body\n#pagebreak()\ntwo.",
		"= NoBreak", "Body three.", // a heading opening no page is not at a page top
	}
	got := SlideFrameFit(ctx, ids, outputs)
	if strings.Join(got, "\n") != strings.Join(outputs, "\n") {
		t.Errorf("unmeasurable frames wrapped:\n%s", strings.Join(got, "\n"))
	}
	front.abstractBlocks = []string{"b1"}
	got = SlideFrameFit(ctx, ids[:2], []string{outputs[0], "Plain body."})
	if strings.Contains(got[1], "ltd-slide-fit") {
		t.Errorf("abstract frame body wrapped:\n%s", got[1])
	}
	// The same plain body wraps once the guards lift.
	front.abstractBlocks = nil
	got = SlideFrameFit(ctx, ids[:2], []string{outputs[0], "Plain body."})
	if want := "#ltd-slide-fit([= First], [\nPlain body.\n])"; got[1] != want {
		t.Errorf("plain frame body = %q, want %q", got[1], want)
	}
	// A body holding percentage-width content takes the boxed branch of the fit.
	got = SlideFrameFit(ctx, ids[:2], []string{outputs[0], `#image("f.svg", width: 100%)`})
	if want := "#ltd-slide-fit([= First], [\n#image(\"f.svg\", width: 100%)\n], boxed: true)"; got[1] != want {
		t.Errorf("percentage-width frame body = %q, want %q", got[1], want)
	}
	// A footnote in the title leaves the frame unwrapped: measuring the title would
	// register its entry for a following page, and a body scaled to fill the page leaves
	// the heading footnote's entry no room at its foot.
	got = SlideFrameFit(ctx, ids[:2], []string{"#pagebreak()\n= First#footnote[note]", "Plain body."})
	if got[1] != "Plain body." {
		t.Errorf("footnoted title frame body wrapped: %q", got[1])
	}
	// A body defining a theorem kind is left alone (see slideUnfit); a body holding a
	// table is wrapped tabbed, so it scales only within the tables check's tolerance.
	got = SlideFrameFit(ctx, ids[:2], []string{outputs[0], "#let theorem = ltd-theorem(\"x\", [Theorem])\nText."})
	if got[1] != "#let theorem = ltd-theorem(\"x\", [Theorem])\nText." {
		t.Errorf("defining body wrapped:\n%s", got[1])
	}
	// A body setting a rule at its line start (an equation numbering set before the first
	// numbered display) is left alone: inside the call the set would end with the frame.
	for _, rule := range []string{"#set math.equation(numbering: \"(1)\")", "#show heading: it => it"} {
		got = SlideFrameFit(ctx, ids[:2], []string{outputs[0], rule + "\n$ x $"})
		if got[1] != rule+"\n$ x $" {
			t.Errorf("rule-setting body wrapped:\n%s", got[1])
		}
	}
	got = SlideFrameFit(ctx, ids[:2], []string{outputs[0], "#table(columns: 2)[a][b]"})
	if want := "#ltd-slide-fit([= First], [\n#table(columns: 2)[a][b]\n], tabbed: true)"; got[1] != want {
		t.Errorf("table frame body = %q, want %q", got[1], want)
	}
}

// The first frame opens page one without a #pagebreak() and is still wrapped.
func TestSlideFrameFitWrapsFirstFrameWithoutPageBreak(t *testing.T) {
	slidePage := pagesetup.PageSetup{Width: 362.83, Height: 272.13, Left: 10, Right: 10, Top: 12, Bottom: 20,
		Columns: 1, Derived: true, TextSize: 9.96}
	h := &slideTestHost{page: slidePage}
	h.headingInfo = map[string]*headingInfo{"h1": {level: 1}, "h2": {level: 1}}
	ctx := slideTestCtx(core.DocFacts{}, h)
	ctx.Front = &slideTestFront{}
	ids := []string{"h1", "b1", "h2", "b2"}
	outputs := []string{"= First", "Body one.", "#pagebreak()\n= Second", "Body two."}
	got := SlideFrameFit(ctx, ids, outputs)
	if len(got) != 4 || got[1] != "#ltd-slide-fit([= First], [\nBody one.\n])" {
		t.Fatalf("first frame without pagebreak not wrapped: %q", got)
	}
	if got[3] != "#ltd-slide-fit([= Second], [\nBody two.\n])" {
		t.Errorf("second frame wrapped = %q", got[3])
	}
}

// A deck whose root prints only decorative navigation before its first frame
// has not begun: the first frame title opens page one, no blank page first.
func TestSlideFrameTitleSkipsBlankPageBeforeFirstFrame(t *testing.T) {
	decorative := true
	img := &paperdoc.Span{Type: "image", Decorative: &decorative}
	newCtx := func(nav []*paperdoc.Span) (*core.Ctx, *paperdoc.Node) {
		head := &paperdoc.Node{ID: "head", Type: "heading", Content: []*paperdoc.Span{slideSpan("Frame title", slideTitleSP)}}
		doc := &paperdoc.Document{Root: "root", Nodes: map[string]*paperdoc.Node{
			"root": {ID: "root", Type: "document", Children: []string{"nav", "sec"}},
			"nav":  {ID: "nav", Type: "paragraph", Content: nav},
			"sec":  {ID: "sec", Type: "section", Children: []string{"head"}},
			"head": head,
		}}
		host := &slideTestHost{page: pagesetup.PageSetup{Width: 362.83, Height: 272.13, Columns: 1, Derived: true, TextSize: 10}}
		ctx := slideTestCtx(core.DocFacts{Document: doc}, host)
		ctx.Front = &slideTestFront{}
		ctx.Deck.SetBegun(true)
		return ctx, head
	}
	ctx, head := newCtx([]*paperdoc.Span{slideSpanNoSize("  "), img, img, slideSpanNoSize(" ")})
	if SlideFrameTitle(ctx, head, 1, "Frame title") == "" || !ctx.Deck.Begun() || SlideFrameBreak(ctx, head, 1) {
		t.Error("first frame after decorative navigation did not open page one")
	}
	ctx, head = newCtx([]*paperdoc.Span{slideSpanNoSize("preface")})
	SlideFrameTitle(ctx, head, 1, "Frame title")
	if !ctx.Deck.Begun() || !SlideFrameBreak(ctx, head, 1) {
		t.Error("deck reset despite printable text before the frame")
	}
}

// slideTestCtx is a Ctx over the test host, with the host's page as the export's.
func slideTestCtx(facts core.DocFacts, host *slideTestHost) *core.Ctx {
	ctx := core.New(facts, host)
	ctx.Page = host.page
	if host.headingInfo != nil {
		ctx.Headings = slideTestHeadings(host.headingInfo)
	}
	return ctx
}

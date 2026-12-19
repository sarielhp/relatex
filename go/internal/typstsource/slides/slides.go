// Package slides writes slide decks' frames and section pages from the recorded page geometry (decision 204).
package slides

import (
	"regexp"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

// Slide decks (audit 3, defect 8): a Beamer deck's frames ran together as flowing text --
// slides/0019's 32 LaTeX pages became a handful of Typst pages, frame titles small run-in
// headings. The earlier attempt recognised a deck from the document's shape and was rejected
// for false positives in ordinary papers. This file recognises a deck ONLY from the recorded
// page geometry (pagesetup.go): a derived page setup whose page is slide-sized (landscape,
// under 500pt wide) and one column. No document-shape test is consulted, and a document whose
// layout was not read (derived is false) is never a deck, so no non-slide document is ever
// paginated differently.
//
// The frame boundary is what the model records for a frame: the collector reads a
// \begin{frame}{Title}'s frametitle as a level-1 heading opening a section node (slides/0019:
// "Lecture 1", "Monte Carlo method", ...; slides/0005: "Parity for stocks", ...), and in a
// slide deck every level-1 heading is such a frame title (surveyed over the slides store:
// headings are level 1 only). Each frame therefore starts a new Typst page, and its title is
// the slide's title line: the heading element (the structure check reads headings as heading
// elements) set at the title spans' recorded size, at the top of its page, body below.
//
// A beamer \section also prints a page of its own (a plain frame with the section title
// centred), which the collector records as a paragraph: the last root child before the first
// frame, or the last child of a frame's section node (slides/0019: the large centred
// "Reminder" / "Monte Carlo methods" lines). Those get a page of their own too, at their
// recorded size. Untitled frames before the first titled frame (a title page and an outline
// frame recorded as plain paragraphs) stay together on the first page: the model records no
// boundary between them.

// slideDeck reports whether this document is a slide deck, preferring TeX's beamer flag when recorded.
func slideDeck(ctx *core.Ctx) bool {
	if ctx.Doc.Document != nil && ctx.Doc.Document.PageGeometry != nil && ctx.Doc.Document.PageGeometry.Beamer != nil {
		return *ctx.Doc.Document.PageGeometry.Beamer
	}
	page := ctx.Page
	return page.Derived && page.Columns == 1 && pagesetup.SlideSized(page.Width, page.Height)
}

// headingSizePt is a heading's recorded title size in points: the size_sp the most of its
// text characters carry (a footnote mark may be one at another size), in bp and rounded as
// the document text size is. 0 when no span records a size.
func headingSizePt(node *paperdoc.Node) float64 {
	if size := modalSpanSizeSP(node.Content); size > 0 {
		return strtext.RubyRound(geometry.SPToBP(float64(size)))
	}
	return 0
}

// modalSpanSizeSP is the size_sp the most text-span characters carry, 0 for none.
func modalSpanSizeSP(spans []*paperdoc.Span) int64 {
	counts := map[int64]int64{}
	pagesetup.AddSpanSizes(counts, spans)
	return pagesetup.ModalSizeSP(counts)
}

// uniformSpanSizeSP is the one size_sp every sized text span carries, and whether there is
// one and they all agree.
func uniformSpanSizeSP(spans []*paperdoc.Span) (int64, bool) {
	var size int64
	for _, span := range spans {
		if span == nil || span.Type != "text" || span.Style == nil || span.Style.SizeSP == nil {
			continue
		}
		if size == 0 {
			size = *span.Style.SizeSP
		} else if *span.Style.SizeSP != size {
			return 0, false
		}
	}
	return size, size > 0
}

// SectionPagePara reports whether a paragraph is a beamer section page's title line.
// When the collector emitted Wave 1 Beamer frame boundaries (PageGeometry.BeamerFrames),
// the exact section_page flag is used whenever the paragraph's frame can be mapped;
// older probes without BeamerFrames fall back to the size/length heuristic.
func SectionPagePara(ctx *core.Ctx, node *paperdoc.Node) bool {
	if !slideDeck(ctx) || node == nil || node.Type != "paragraph" {
		return false
	}
	if hasBeamerFrames(ctx) && ctx.Page.Printed != nil {
		if pages := ctx.Page.Printed.Of(node.ID); len(pages) > 0 {
			if frame, ok := frameForPage(ctx, pages[0]); ok {
				return frame.SectionPage
			}
		}
	}
	return sectionPageHeuristic(ctx, node)
}

func sectionPageHeuristic(ctx *core.Ctx, node *paperdoc.Node) bool {
	if ctx.Page.TextSize <= 0 {
		return false
	}
	text := strtext.Strip(markup.Plain(node))
	if text == "" || len([]rune(text)) > 90 {
		return false
	}
	for _, span := range node.Content {
		if span != nil && span.Type == "image" {
			return false
		}
	}
	size, uniform := uniformSpanSizeSP(node.Content)
	if !uniform {
		return false
	}
	return strtext.RubyRound(geometry.SPToBP(float64(size))) > ctx.Page.TextSize*1.25
}

func hasBeamerFrames(ctx *core.Ctx) bool {
	return ctx != nil && ctx.Doc.Document != nil &&
		ctx.Doc.Document.PageGeometry != nil &&
		len(ctx.Doc.Document.PageGeometry.BeamerFrames) > 0
}

// frameForPage maps a 1-based printed PDF page to its BeamerFrame when the
// mapping is unambiguous (either total pages equal len(BeamerFrames), or the
// page sits inside an anchor span whose frame-index gap equals its page gap).
func frameForPage(ctx *core.Ctx, page int) (paperdoc.BeamerFrame, bool) {
	if page <= 0 || !hasBeamerFrames(ctx) {
		return paperdoc.BeamerFrame{}, false
	}
	frames := ctx.Doc.Document.PageGeometry.BeamerFrames
	if total := len(ctx.Doc.Document.PageNumbers); total == len(frames) && page <= total {
		return frames[page-1], true
	}
	return frameFromAnchors(ctx, frames, page)
}

type frameAnchor struct{ idx, pdfPage int }

func frameAnchors(ctx *core.Ctx, frames []paperdoc.BeamerFrame) []frameAnchor {
	byEntity := map[int64]int{}
	for idx, f := range frames {
		if f.Entity != nil {
			byEntity[*f.Entity] = idx
		}
	}
	var anchors []frameAnchor
	for _, node := range ctx.Doc.Document.Nodes {
		if node == nil || node.Semantics == nil || node.Semantics.Entity == nil {
			continue
		}
		idx, ok := byEntity[*node.Semantics.Entity]
		if !ok {
			continue
		}
		if pages := ctx.Page.Printed.Of(node.ID); len(pages) > 0 {
			anchors = append(anchors, frameAnchor{idx: idx, pdfPage: pages[0]})
		}
	}
	slices.SortFunc(anchors, func(a, b frameAnchor) int { return a.pdfPage - b.pdfPage })
	return anchors
}

func frameFromAnchors(ctx *core.Ctx, frames []paperdoc.BeamerFrame, page int) (paperdoc.BeamerFrame, bool) {
	anchors := frameAnchors(ctx, frames)
	for i, a := range anchors {
		if a.pdfPage == page {
			return frames[a.idx], true
		}
		if i == 0 && page < a.pdfPage && a.idx == a.pdfPage-1 {
			return frames[page-1], true
		}
		if i > 0 {
			prev := anchors[i-1]
			if prev.pdfPage < page && page < a.pdfPage && a.idx-prev.idx == a.pdfPage-prev.pdfPage {
				return frames[prev.idx+(page-prev.pdfPage)], true
			}
		}
	}
	return paperdoc.BeamerFrame{}, false
}

func printedPageSpan(ctx *core.Ctx, id string) (first, last int, ok bool) {
	if ctx == nil || ctx.Page.Printed == nil {
		return 0, 0, false
	}
	pages := ctx.Page.Printed.Of(id)
	if len(pages) == 0 || pages[0] <= 0 {
		return 0, 0, false
	}
	return pages[0], pages[len(pages)-1], true
}

func prevPrintedLastPage(ctx *core.Ctx, target string) int {
	doc := ctx.Doc.Document
	if doc == nil || doc.Nodes[doc.Root] == nil {
		return 0
	}
	last := 0
	var walk func(id string) bool
	walk = func(id string) bool {
		if id == target {
			return true
		}
		node := doc.Nodes[id]
		if node == nil {
			return false
		}
		if _, pLast, ok := printedPageSpan(ctx, id); ok {
			last = pLast
		}
		return slices.ContainsFunc(node.Children, walk)
	}
	for _, child := range doc.Nodes[doc.Root].Children {
		if walk(child) {
			break
		}
	}
	return last
}

// SlideFrameBreakBefore reports whether a non-heading block starts on a new
// Beamer frame/page after previously printed content, when Wave 1 BeamerFrames
// metadata is present. Older probes return false so existing behavior holds.
func SlideFrameBreakBefore(ctx *core.Ctx, id string) bool {
	if !slideDeck(ctx) || !ctx.Deck.Begun() || !hasBeamerFrames(ctx) {
		return false
	}
	node := ctx.Node(id)
	if node == nil || node.Type == "heading" {
		return false
	}
	cur, _, ok := printedPageSpan(ctx, id)
	if !ok {
		return false
	}
	prev := prevPrintedLastPage(ctx, id)
	return prev > 0 && cur > prev
}

func samePrintedPageAsPrev(ctx *core.Ctx, id string) bool {
	cur, _, ok := printedPageSpan(ctx, id)
	if !ok {
		return false
	}
	prev := prevPrintedLastPage(ctx, id)
	return prev > 0 && cur == prev
}

func nextPrintedFirstPage(ctx *core.Ctx, target string) int {
	doc := ctx.Doc.Document
	if doc == nil || doc.Nodes[doc.Root] == nil {
		return 0
	}
	seen := false
	next := 0
	var walk func(id string) bool
	walk = func(id string) bool {
		if id == target {
			seen = true
			return false
		}
		node := doc.Nodes[id]
		if node == nil {
			return false
		}
		if seen {
			if pFirst, _, ok := printedPageSpan(ctx, id); ok {
				next = pFirst
				return true
			}
		}
		return slices.ContainsFunc(node.Children, walk)
	}
	for _, child := range doc.Nodes[doc.Root].Children {
		if walk(child) {
			break
		}
	}
	return next
}

func samePrintedPageAsNext(ctx *core.Ctx, id string) bool {
	_, curLast, ok := printedPageSpan(ctx, id)
	if !ok {
		return false
	}
	next := nextPrintedFirstPage(ctx, id)
	return next > 0 && curLast == next
}

func sectionPageSized(output string, node *paperdoc.Node) string {
	if size := headingSizePt(node); size > 0 {
		return "#block(width: 100%)[#set text(size: " + strtext.FormatPoints(size) + "); " + output + "]"
	}
	return output
}

func formatSectionPageBlock(ctx *core.Ctx, id, output string, node *paperdoc.Node, breakBefore bool) string {
	samePrev := !breakBefore && samePrintedPageAsPrev(ctx, id)
	sameNext := samePrintedPageAsNext(ctx, id)
	sized := sectionPageSized(output, node)
	switch {
	case !samePrev && !sameNext:
		return "#pagebreak()\n\n#v(1fr)\n" + sized + "\n#v(1fr)"
	case !samePrev:
		return "#pagebreak()\n\n#v(1fr)\n" + sized
	case !sameNext:
		return sized + "\n#v(1fr)"
	default:
		return sized
	}
}

// SlideRootBlock formats a root-level child in a slide deck, breaking onto a
// new page for untitled frames and section pages when Wave 1 BeamerFrames is
// present while keeping the existing SectionPagePara behavior for older probes.
func SlideRootBlock(ctx *core.Ctx, id, output string) string {
	if output == "" || !ctx.Deck.Begun() {
		return output
	}
	node := ctx.Node(id)
	if hasBeamerFrames(ctx) && node != nil && node.Type != "heading" {
		breakBefore := SlideFrameBreakBefore(ctx, id)
		if SectionPagePara(ctx, node) {
			return formatSectionPageBlock(ctx, id, output, node, breakBefore)
		}
		if breakBefore {
			return "#pagebreak()\n\n" + output
		}
		return output
	}
	if SectionPagePara(ctx, node) {
		return "#pagebreak()\n\n" + SectionPageLine(output, node)
	}
	return output
}

// SlideFrameTitle is a frame title at its recorded size in a slide deck, the title as
// printed anywhere else.
func SlideFrameTitle(ctx *core.Ctx, node *paperdoc.Node, level int, title string) string {
	if slideDeck(ctx) && level == 1 {
		return sizedText(title, headingSizePt(node))
	}
	return title
}

func hasPrintableBefore(ctx *core.Ctx, target string) bool {
	doc := ctx.Doc.Document
	if doc == nil || doc.Nodes[doc.Root] == nil {
		return false
	}
	for _, child := range doc.Nodes[doc.Root].Children {
		if printable, done := printableUntil(doc, child, target); done {
			return printable
		}
	}
	return false
}

// printableUntil walks a subtree in document order up to target: done once target or
// printable content is reached, printable telling which.
func printableUntil(doc *paperdoc.Document, id, target string) (printable, done bool) {
	if id == target {
		return false, true
	}
	node := doc.Nodes[id]
	if node == nil {
		return false, false
	}
	if slices.ContainsFunc(node.Content, printableSpan) {
		return true, true
	}
	for _, child := range node.Children {
		if printable, done = printableUntil(doc, child, target); done {
			return printable, true
		}
	}
	return false, false
}

// printableSpan reports whether a span prints more than whitespace or decoration.
func printableSpan(span *paperdoc.Span) bool {
	if span == nil {
		return false
	}
	switch span.Type {
	case "text":
		return span.LineBreak || strtext.Strip(strtext.PtrText(span.Text)) != ""
	case "image":
		return span.Decorative == nil || !*span.Decorative
	}
	return true
}

// SlideFrameBreak reports whether this heading opens a frame on a new page: a slide deck's
// level-1 heading after content has begun (its first frame follows the title page, which
// has begun). A deck whose front prints no title or authors and whose first frame follows
// only decoration (decorative navigation images and whitespace) opens that frame on page one.
func SlideFrameBreak(ctx *core.Ctx, node *paperdoc.Node, level int) bool {
	if !slideDeck(ctx) || level != 1 || !ctx.Deck.Begun() {
		return false
	}
	return ctx.Front.PrintsTitleOrAuthors() || node == nil || hasPrintableBefore(ctx, node.ID)
}

// SlideSectionPage puts a section page's title paragraph closing a frame on its own page
// (slides.go above), and breaks before untitled frames when Wave 1 BeamerFrames is present.
func SlideSectionPage(ctx *core.Ctx, id string, last bool, output string) string {
	if hasBeamerFrames(ctx) && ctx.Node(id) != nil && ctx.Node(id).Type != "heading" {
		breakBefore := SlideFrameBreakBefore(ctx, id)
		if last && sectionPageChild(ctx, id) {
			output = SectionPageLine(output, ctx.Node(id))
			if ctx.Deck.Begun() && (breakBefore || !samePrintedPageAsPrev(ctx, id)) {
				return "#pagebreak()\n\n" + output
			}
			return output
		}
		if breakBefore {
			return "#pagebreak()\n\n" + output
		}
		return output
	}
	if !last || !sectionPageChild(ctx, id) {
		return output
	}
	output = SectionPageLine(output, ctx.Node(id))
	if ctx.Deck.Begun() {
		return "#pagebreak()\n\n" + output
	}
	return output
}

// sectionPageChild reports whether the node is a section page's title paragraph closing
// its frame's section node (its parent's last child is checked by the caller).
func sectionPageChild(ctx *core.Ctx, id string) bool {
	parent, ok := ctx.Parents.ID(id)
	if !ok || ctx.Doc.Nodes[parent] == nil || ctx.Doc.Nodes[parent].Type != "section" {
		return false
	}
	return SectionPagePara(ctx, ctx.Node(id))
}

// SectionPageLine is a section page's title line on its own page: sizedText between two
// flexible spacers, which share the page's free height and centre the line as beamer's
// section page does.
func SectionPageLine(output string, node *paperdoc.Node) string {
	if size := headingSizePt(node); size > 0 {
		// Full width, or the line's own centring has no width to centre in.
		output = "#block(width: 100%)[#set text(size: " + strtext.FormatPoints(size) + "); " + output + "]"
	}
	return "#v(1fr)\n" + output + "\n#v(1fr)"
}

// A frame is one slide, but Typst's fonts and spacing differ from LaTeX's, so a frame LaTeX
// set on one slide can run off the bottom of its Typst page, or spill onto a second. The
// frame body is therefore wrapped in ltd-slide-fit (below): it measures the body at the text
// width and, when the body is taller than the height the unscaled title leaves, scales it to
// that height -- never cutting content, and leaving the height a fitting frame needs
// untouched, so a short frame prints exactly as before. The title is passed only to be
// measured (its allowance is its height in the stack title+body less the body's own, so the
// heading's spacing counts); the printed heading stays the plain heading above the call.

// SlideFrameFit wraps the body outputs following each frame heading in a sibling slice: a
// level-1 heading whose output opens a page (#pagebreak()), up to the next frame heading or
// the slice's end. The first frame opens page one without a #pagebreak() and is still a
// frame body. A section page closing the frame (its own page, #v(1fr) spacers) stays
// outside the wrap. Frames measure cannot take are left as they were: a body holding a
// footnote (measure registers footnote entries that then print on the next page) or a
// pagebreak, or abstract blocks (their #block bracket opens in one output and closes in
// another, so no output is a balanced content block on its own).
func SlideFrameFit(ctx *core.Ctx, ids, outputs []string) []string {
	if !slideDeck(ctx) || len(ids) != len(outputs) {
		return outputs
	}
	seenFrame := false
	frameStart := func(index int) bool {
		level, heading := ctx.Headings.Level(ids[index])
		return heading && level == 1 && !ctx.Headings.RunIn(ids[index]) &&
			(!seenFrame || strings.Contains(outputs[index], "#pagebreak()"))
	}
	wrapped := make([]string, 0, len(outputs))
	for index := 0; index < len(outputs); {
		if !frameStart(index) {
			wrapped = append(wrapped, outputs[index])
			index++
			continue
		}
		seenFrame = true
		end := index + 1
		for end < len(outputs) && !frameStart(end) {
			end++
		}
		wrapped = append(wrapped, fitFrame(ctx, ids[index:end], outputs[index:end])...)
		index = end
	}
	return wrapped
}

// fitFrame wraps one frame (its heading output first) in the fit call, or returns it as it
// was when it cannot be measured: see SlideFrameFit.
func fitFrame(ctx *core.Ctx, ids, outputs []string) []string {
	bodyEnd := len(outputs)
	if bodyEnd > 1 && sectionPageChild(ctx, ids[bodyEnd-1]) {
		bodyEnd--
	}
	body := strings.Join(outputs[1:bodyEnd], "\n\n")
	title := slideHeadingLine(outputs[0])
	// A footnote in the printed title also leaves the frame unwrapped: measuring the
	// title would register its entry for a following page, and a body scaled to fill
	// the page leaves the heading footnote's entry no room at its foot, so Typst
	// strands it alone on the page before.
	if title == "" || strings.Contains(title, "#footnote") || body == "" ||
		slideUnfit(ctx, ids[1:bodyEnd], body) {
		return outputs
	}
	// A body holding percentage-width content (a full-width image) takes the
	// boxed branch of the fit (SlideFitHelper), the rest the plain reflow scale;
	// a body holding a table scales only while its rules stay within the tables
	// check's tolerance (tabbed, SlideFitHelper).
	call := "#ltd-slide-fit([" + title + "], [\n" + body + "\n]"
	if slidePercentWidth.MatchString(body) {
		call += ", boxed: true"
	}
	if strings.Contains(body, "#table(") {
		call += ", tabbed: true"
	}
	return append([]string{outputs[0], call + ")"}, outputs[bodyEnd:]...)
}

// slideUnfit reports whether a frame body cannot be measured: see SlideFrameFit. A body
// defining a theorem kind (#let ...) is also left alone: the definition must stand at the
// top level for the frames after this one.
func slideUnfit(ctx *core.Ctx, ids []string, body string) bool {
	if strings.Contains(body, "#footnote") || strings.Contains(body, "#pagebreak(") ||
		slideDefines(body) {
		return true
	}
	abstract := ctx.Front.AbstractBlocks()
	return slices.ContainsFunc(ids, func(id string) bool { return slices.Contains(abstract, id) })
}

// slideDefines reports whether a body output defines a name or sets a rule at its line's start
// (#let ..., #set ..., #show ...): inside the fit call's content block the definition or rule
// would scope to this frame alone (an equation numbering set before the first numbered display
// would stop applying to the frames after it).
func slideDefines(body string) bool {
	for line := range strings.SplitSeq(body, "\n") {
		if strings.HasPrefix(line, "#let ") || strings.HasPrefix(line, "#set ") ||
			strings.HasPrefix(line, "#show ") {
			return true
		}
	}
	return false
}

// slidePercentWidth matches a percentage-width image in a body (#image(..., width: 100%)):
// such content takes the boxed branch of the fit. A #block(width: 100%) does not match --
// a block reflowing to the inflated container and scaling back lands at the full width
// again, which is where it belongs.
var slidePercentWidth = regexp.MustCompile(`#image\([^)]*width:\s*[0-9.]+%`)

// slideHeadingLine is a frame heading output's heading line (the line the title stands on),
// for measuring, or "" when the output carries none. The printed heading above the fit call
// is this same line, unmeasured and unscaled.
func slideHeadingLine(output string) string {
	for line := range strings.SplitSeq(output, "\n") {
		if strings.HasPrefix(line, "= ") || strings.HasPrefix(line, "#heading(level: 1,") ||
			strings.HasPrefix(line, "#heading(level: 1)") {
			return line
		}
	}
	return ""
}

// SlideFitSetup is the ltd-slide-fit definition in a slide deck's settings, "" otherwise:
// only a deck's frames are wrapped, so no other document carries it.
func SlideFitSetup(ctx *core.Ctx) string {
	if !slideDeck(ctx) {
		return ""
	}
	return SlideFitHelper
}

// SlideFitHelper measures a frame body (see SlideFrameFit). Its boxed branch puts the body
// in a box as wide as the measured width (the tagClearance idiom in exportrender.go), for
// bodies holding percentage-width content: a plain reflow scale lays such content out at
// the container width divided by the scale, so a full-width image reflowing back to full
// width never shrinks (and its contents can stand past the margin), where the box fixes
// its laid-out width and it shrinks with the scale. Below a 40% scale the body is left
// unscaled, as before: a frame that needs less is one LaTeX printed as several slides (an
// overlay sequence: slides/0007 pp. 15-19 are five slides of one frame, which on one page
// would be a 30% scale of unreadable text), so scaling it to one page is no faithful print.
// A table body (tabbed) scales only at 85% and above: a scaled table's rules thin with the
// scale, which the tables check reads against the printed weights (15% tolerance,
// lib/relatex/typst_tables.rb); below that it prints as before, rules at full weight.
// measure alone trims the last
// block's below-spacing (a list's, a paragraph's), so the body is measured with a sentinel
// line after a blank line -- the spacing then stands inside the measure -- and the line's
// own height subtracted. The title's allowance is its height in the stack title+body less
// the body's own measured height, so the heading's spacing counts. The 2% of the size left
// over is the spacing measure still trims at the stack's edges but the flow does not, which
// otherwise leaves a scaled frame's last line a hair below the bottom margin. A book's
// chapter files import only the preamble, so chapterImports repeats this definition where
// a chapter uses it.
const SlideFitHelper = `#let ltd-slide-fit(title, body, boxed: false, tabbed: false) = layout(size => {
  let tail = measure([x], width: size.width).height
  let bh = measure([#body

x], width: size.width).height - tail
  let th = measure([#title #body

x], width: size.width).height - tail - bh
  let avail = size.height - th - 2% * size.height
  if bh <= avail or avail <= 0pt { body } else {
    let f = avail / bh
    if f < 0.4 or (tabbed and f < 0.85) { body } else if boxed {
      scale(x: f * 100%, y: f * 100%, reflow: true, box(width: size.width, body))
    } else {
      scale(x: f * 100%, y: f * 100%, reflow: true, body)
    }
  }
})`

// sizedText wraps a line of recorded size in a scoped #set text: the slide title lines
// (a frame title's heading body, a section page's line) carry their size_sp, which inline
// rendering otherwise drops. The scoped block is the writer's usual sizing idiom
// (tablefit.go, tables.go); a run of #text(size:...) is what the source lint refuses.
func sizedText(output string, sizePt float64) string {
	if output == "" || sizePt <= 0 {
		return output
	}
	return "#block[#set text(size: " + strtext.FormatPoints(sizePt) + "); " + output + "]"
}

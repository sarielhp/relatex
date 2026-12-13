package typstsource

import (
	"regexp"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/paperdoc"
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

// slideDeck reports whether this document is a slide deck, by its recorded page geometry only.
func (e *exporter) slideDeck() bool {
	page := e.page
	return page.derived && page.columns == 1 && slideSized(page.width, page.height)
}

// headingSizePt is a heading's recorded title size in points: the size_sp the most of its
// text characters carry (a footnote mark may be one at another size), in bp and rounded as
// the document text size is. 0 when no span records a size.
func headingSizePt(node *paperdoc.Node) float64 {
	if size := modalSpanSizeSP(node.Content); size > 0 {
		return rubyRound(geometry.SPToBP(float64(size)))
	}
	return 0
}

// modalSpanSizeSP is the size_sp the most text-span characters carry, 0 for none.
func modalSpanSizeSP(spans []*paperdoc.Span) int64 {
	counts := map[int64]int64{}
	addSpanSizes(counts, spans)
	return modalSizeSP(counts)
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

// sectionPagePara reports whether a paragraph is a beamer section page's title line: one
// short line, every span at one recorded size well above the document's normalsize (frame
// titles and section pages are the only lines a deck sets that large; ordinary body and block
// titles sit at normalsize). The caller checks the placement (last child of a frame's section
// node, or a root paragraph after the first page has begun).
func (e *exporter) sectionPagePara(node *paperdoc.Node) bool {
	if !e.slideDeck() || node.Type != "paragraph" || e.page.textSize <= 0 {
		return false
	}
	text := strip(plain(node))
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
	return rubyRound(geometry.SPToBP(float64(size))) > e.page.textSize*1.25
}

// slideFrameTitle is a frame title at its recorded size in a slide deck, the title as
// printed anywhere else.
func (e *exporter) slideFrameTitle(node *paperdoc.Node, info *headingInfo, title string) string {
	if e.slideDeck() && info.level == 1 {
		return sizedText(title, headingSizePt(node))
	}
	return title
}

// slideFrameBreak reports whether this heading opens a frame on a new page: a slide deck's
// level-1 heading after content has begun (its first frame follows the title page, which
// has begun).
func (e *exporter) slideFrameBreak(info *headingInfo) bool {
	return e.slideDeck() && info.level == 1 && e.slideBegun
}

// slideSectionPage puts a section page's title paragraph closing a frame on its own page
// (slides.go above), the paragraph as printed when it is not one or the last child.
func (e *exporter) slideSectionPage(id string, last bool, output string) string {
	if !last || !e.sectionPageChild(id) {
		return output
	}
	output = sectionPageLine(output, e.node(id))
	if e.slideBegun {
		return "#pagebreak()\n\n" + output
	}
	return output
}

// sectionPageChild reports whether the node is a section page's title paragraph closing
// its frame's section node (its parent's last child is checked by the caller).
func (e *exporter) sectionPageChild(id string) bool {
	parent, ok := e.parents[id]
	if !ok || e.nodes[parent] == nil || e.nodes[parent].Type != "section" {
		return false
	}
	return e.sectionPagePara(e.node(id))
}

// sectionPageLine is a section page's title line on its own page: sizedText between two
// flexible spacers, which share the page's free height and centre the line as beamer's
// section page does.
func sectionPageLine(output string, node *paperdoc.Node) string {
	if size := headingSizePt(node); size > 0 {
		// Full width, or the line's own centring has no width to centre in.
		output = "#block(width: 100%)[#set text(size: " + formatPoints(size) + "); " + output + "]"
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
//
// slideFrameFit wraps the body outputs following each frame heading in a sibling slice: a
// level-1 heading whose output opens a page (#pagebreak()), up to the next frame heading or
// the slice's end. A section page closing the frame (its own page, #v(1fr) spacers) stays
// outside the wrap. Frames measure cannot take are left as they were: a body holding a
// footnote (measure registers footnote entries that then print on the next page) or a
// pagebreak, or abstract blocks (their #block bracket opens in one output and closes in
// another, so no output is a balanced content block on its own).
func (e *exporter) slideFrameFit(ids, outputs []string) []string {
	if !e.slideDeck() || len(ids) != len(outputs) {
		return outputs
	}
	frameStart := func(index int) bool {
		info := e.headingInfo[ids[index]]
		return info != nil && info.level == 1 && !info.runin &&
			strings.Contains(outputs[index], "#pagebreak()")
	}
	wrapped := make([]string, 0, len(outputs))
	for index := 0; index < len(outputs); {
		if !frameStart(index) {
			wrapped = append(wrapped, outputs[index])
			index++
			continue
		}
		end := index + 1
		for end < len(outputs) && !frameStart(end) {
			end++
		}
		bodyEnd := end
		if bodyEnd > index+1 && e.sectionPageChild(ids[bodyEnd-1]) {
			bodyEnd--
		}
		body := strings.Join(outputs[index+1:bodyEnd], "\n\n")
		title := slideHeadingLine(outputs[index])
		// A footnote in the printed title also leaves the frame unwrapped: measuring the
		// title would register its entry for a following page, and a body scaled to fill
		// the page leaves the heading footnote's entry no room at its foot, so Typst
		// strands it alone on the page before.
		if title == "" || strings.Contains(title, "#footnote") || body == "" ||
			e.slideUnfit(ids[index+1:bodyEnd], body) {
			wrapped = append(wrapped, outputs[index:end]...)
		} else {
			// A body holding percentage-width content (a full-width image) takes the
			// boxed branch of the fit (slideFitHelper), the rest the plain reflow scale;
			// a body holding a table scales only while its rules stay within the tables
			// check's tolerance (tabbed, slideFitHelper).
			call := "#ltd-slide-fit([" + title + "], [\n" + body + "\n]"
			if slidePercentWidth.MatchString(body) {
				call += ", boxed: true"
			}
			if strings.Contains(body, "#table(") {
				call += ", tabbed: true"
			}
			wrapped = append(wrapped, outputs[index], call+")")
			wrapped = append(wrapped, outputs[bodyEnd:end]...)
		}
		index = end
	}
	return wrapped
}

// slideUnfit reports whether a frame body cannot be measured: see slideFrameFit. A body
// defining a theorem kind (#let ...) is also left alone: the definition must stand at the
// top level for the frames after this one.
func (e *exporter) slideUnfit(ids []string, body string) bool {
	if strings.Contains(body, "#footnote") || strings.Contains(body, "#pagebreak(") ||
		slideDefines(body) {
		return true
	}
	for _, id := range ids {
		if slices.Contains(e.abstractBlocks, id) {
			return true
		}
	}
	return false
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

// slideFitSetup is the ltd-slide-fit definition in a slide deck's settings, "" otherwise:
// only a deck's frames are wrapped, so no other document carries it.
func (e *exporter) slideFitSetup() string {
	if !e.slideDeck() {
		return ""
	}
	return slideFitHelper
}

// slideFitHelper measures a frame body (see slideFrameFit). Its boxed branch puts the body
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
const slideFitHelper = `#let ltd-slide-fit(title, body, boxed: false, tabbed: false) = layout(size => {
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
	return "#block[#set text(size: " + formatPoints(sizePt) + "); " + output + "]"
}

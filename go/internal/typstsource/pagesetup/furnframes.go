package pagesetup

import (
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/typstsource/text"
)

// Frame numbers (T3): a recorded slide deck's footline prints beamer's frame number, often
// with the deck's frame total ("3/16", "3 / 16": \insertframenumber/\inserttotalframenumber).
// The frame number follows the pages only while every page is one numbered frame: an overlay
// repeats its frame's number on each of its pages, and a plain title or section frame
// (noframenumbering) prints no footline at all, so the number falls behind the page index and
// no folio offset reads (slides/0017, 0018, 0026), and nothing printed.
//
// A deck's frame-number sequence is read from the record: on each page carrying it, the last
// foot (else head) segment shaped as a frame number (a bare number, "N/M" or "N / M"; beamer
// ends its footline with it, after a date that may be a bare year). The sequence counts only
// when a strict majority of the sampled pages (and two) carry it, it starts at 1 or later,
// every step to the next page carrying it rises by no more than the pages it steps over (0 on
// an overlay, 1 to the next frame, more past a page whose footline did not record), one step
// rises at least (a year is the same on every page), and it is no page sequence (some step
// rises by less; a deck numbered page by page keeps its page folio, furniture.go). Its total,
// when it has one, is the same number on every such page. The frame number then prints as
// Typst's own: the frames, its level-1 headings (a deck's frame titles, slides.go), up to the
// page; nothing prints before the first; the total as the deck's frame count. The count is
// tied to the record: it prints only when the deck's frame-title headings are as many as the
// recorded frames (the recorded total, else the largest recorded frame number), or fewer by the
// frames numbered before the first recorded one: a title frame has a number and no title
// (slides/0026: LaTeX prints 2/29 to 29/29 over 28 frame titles), and is counted in. Any other
// number of headings would shift the numbers, so such a deck prints no frame number.
//
// Deck totals: a deck numbered page by page whose total is not its last page (a lecture's
// frames 55 to 120 of 607, slides/0013) prints that total as recorded, the same number on
// every page that carries a frame-number segment: the deck's own frame count, which the
// document cannot recount.

// furnFrameCount is the Typst frame count up to the current page (in a context).
const furnFrameCount = "query(heading.where(level: 1)).filter(h => h.location().page() <= here().page()).len()"

// furnFrameAll is the Typst deck's frame count (an expression).
const furnFrameAll = "query(heading.where(level: 1)).len()"

// furnFrameTotal is the Typst deck's frame count as markup.
const furnFrameTotal = "#{str(" + furnFrameAll + ")}"

// furnFrameRef is one page's frame-number segment.
type furnFrameRef struct {
	page    int
	segment *furnSegment
	number  int
	total   int // 0 when the segment holds no total
	at      int // the total's word index, -1 when none
}

// furnFrameShape reads a segment as a frame number: [N], ["N/M"] or [N, "/", M].
func furnFrameShape(segment *furnSegment) (furnFrameRef, bool) {
	words := segment.words
	switch len(words) {
	case 1:
		if value, ok := folioToken(words[0]); ok {
			return furnFrameRef{segment: segment, number: value, at: -1}, true
		}
		if prefix, _, suffix, value, total, ok := furnCompoundParts(words[0]); ok && prefix == "" && suffix == "" {
			return furnFrameRef{segment: segment, number: value, total: total, at: 0}, true
		}
	case 3:
		value, first := folioToken(words[0])
		total, last := folioToken(words[2])
		if first && last && words[1] == "/" {
			return furnFrameRef{segment: segment, number: value, total: total, at: 2}, true
		}
	}
	return furnFrameRef{}, false
}

// furnFrameRefs is each page's frame-number segment (furnPageFrameRef), in page order.
func furnFrameRefs(perPage []map[string][]furnLine) []furnFrameRef {
	refs := []furnFrameRef{}
	for index, bands := range perPage {
		if ref, ok := furnPageFrameRef(bands); ok {
			ref.page = index
			refs = append(refs, ref)
		}
	}
	return refs
}

// furnPageFrameRef is the page's last frame-number segment of the foot, else of the head:
// beamer ends its footline with the frame number, after a date that may be a bare year.
func furnPageFrameRef(bands map[string][]furnLine) (furnFrameRef, bool) {
	for _, band := range []string{"foot", "head"} {
		for li := range slices.Backward(bands[band]) {
			segments := bands[band][li].segments
			for si := range slices.Backward(segments) {
				if ref, ok := furnFrameShape(&segments[si]); ok {
					return ref, true
				}
			}
		}
	}
	return furnFrameRef{}, false
}

// furnDeckRefs is the deck's frame-number segments when a strict majority of the sampled
// pages, and two, carry one with the same total (or none); nil otherwise.
func furnDeckRefs(perPage []map[string][]furnLine) []furnFrameRef {
	refs := furnFrameRefs(perPage)
	if len(refs) < 2 || len(refs)*2 <= len(perPage) {
		return nil
	}
	for _, ref := range refs {
		if ref.total != refs[0].total {
			return nil
		}
	}
	return refs
}

// furnFrameSequence reports a frame-number sequence that is no page sequence: it starts at 1
// or later, never falls and never rises by more than the pages it steps over (a frame takes
// one page or more), rises at least once (a number the same on every page, a year, is no
// frame number), and some step rises by less than its pages.
func furnFrameSequence(refs []furnFrameRef) bool {
	if refs[0].number < 1 {
		return false
	}
	paged, rises := true, false
	for index := 1; index < len(refs); index++ {
		step, pages := refs[index].number-refs[index-1].number, refs[index].page-refs[index-1].page
		if step < 0 || step > pages {
			return false
		}
		paged = paged && step == pages
		rises = rises || step > 0
	}
	return rises && !paged
}

// furnMarkFrames marks a recorded deck's frame-number segments (see above) and reports
// whether the deck reads one; nothing is marked otherwise.
func furnMarkFrames(perPage []map[string][]furnLine) bool {
	refs := furnDeckRefs(perPage)
	if refs == nil || !furnFrameSequence(refs) {
		return false
	}
	expected := refs[0].total
	if expected == 0 {
		for _, ref := range refs {
			expected = max(expected, ref.number)
		}
	}
	for _, ref := range refs {
		ref.segment.folio = 0
		ref.segment.frames = expected
		ref.segment.untitled = refs[0].number - 1
		if ref.at >= 0 {
			ref.segment.total = ref.at + 1
		}
	}
	return true
}

// furnDeckTotal is a recorded deck's frame total: the total its frame-number segments all
// carry, 0 when they carry none or the deck reads none.
func furnDeckTotal(perPage []map[string][]furnLine) int {
	refs := furnDeckRefs(perPage)
	if refs == nil {
		return 0
	}
	return refs[0].total
}

// furnFrameText is a frame-number segment's markup: the frame count in place of its number,
// the deck's frame count in place of its total, printed only from the first frame on. With
// frames before the first recorded number the headings short of the recorded frames are
// counted in, when they are none or just those frames.
func furnFrameText(segment furnSegment) string {
	frames := strconv.Itoa(segment.frames)
	open, total := "#context { let n = "+furnFrameCount+"; if n > 0 and "+furnFrameAll+" == "+frames, furnFrameTotal
	if segment.untitled > 0 {
		open = "#context { let untitled = " + frames + " - " + furnFrameAll + "; let n = untitled + " + furnFrameCount +
			"; if n > untitled and untitled in (0, " + strconv.Itoa(segment.untitled) + ")"
		total = frames
	}
	parts := make([]string, len(segment.words))
	for index, word := range segment.words {
		switch {
		case index == segment.folio && index == segment.furnTotalIndex():
			parts[index] = "#{str(n)}/" + total
		case index == segment.folio:
			parts[index] = "#{str(n)}"
		case index == segment.furnTotalIndex():
			parts[index] = total
		default:
			parts[index] = text.Escape(word)
		}
	}
	return open + " [" + segment.join(parts) + "] }"
}

// furnFixedTotalText is a compound "N/M" word whose total prints as recorded (a deck total),
// its folio as the page's.
func furnFixedTotalText(word string, offset int) string {
	prefix, sep, suffix, _, total, ok := furnCompoundParts(word)
	if !ok {
		return text.Escape(word)
	}
	folio := "#context counter(page).display()"
	if offset != 0 {
		folio = "#{str(n)}"
	}
	return text.Escape(prefix) + folio + text.Escape(sep) + strconv.Itoa(total) + text.Escape(suffix)
}

// furnMarkNumbers marks the sampled pages' folios and totals and returns the folio offset: a
// recorded deck's frame numbers when it reads a frame-number sequence (offset 0), else the
// page folios with the deck's total (none outside a deck).
func furnMarkNumbers(perPage []map[string][]furnLine, lastPage int, deck bool, pageNumbers map[int64]string) int {
	if !deck {
		furnMarkCounted(perPage)
		return markFoliosWithNumbers(perPage, lastPage, 0, pageNumbers)
	}
	if furnMarkFrames(perPage) {
		return 0
	}
	return markFoliosWithNumbers(perPage, lastPage, furnDeckTotal(perPage), pageNumbers)
}

// furnFramesSig marks a frame number's position class among a class's folio signatures
// (countFolios), followed by its recorded frame count and its untitled frames, so a
// folio-alone pattern keeps printing frames.
const furnFramesSig = " frames "

// furnFolioSig is a folio segment's signature: its position class, and its frames if it has any.
func furnFolioSig(segment furnSegment) string {
	if segment.frames == 0 {
		return segment.class
	}
	return segment.class + furnFramesSig + strconv.Itoa(segment.frames) + " " + strconv.Itoa(segment.untitled)
}

// furnSegmentOfSig is the folio alone of a signature.
func furnSegmentOfSig(sig string) furnSegment {
	class, counts, _ := strings.Cut(sig, furnFramesSig)
	frames, untitled, _ := strings.Cut(counts, " ")
	segment := furnSegment{words: []string{furnFolioPlaceholder}, folio: 0, class: class}
	segment.frames, _ = strconv.Atoi(frames)
	segment.untitled, _ = strconv.Atoi(untitled)
	return segment
}

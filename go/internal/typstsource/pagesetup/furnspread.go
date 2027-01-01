package pagesetup

import (
	"strings"
)

// Spread lines: a head's parts do not all stand at the block's edges or its centre. LNCS sets the
// folio in a box of fixed width and the text beside it (papers2/0417: "2", then the authors 28pt
// further on), Springer's sn-jnl puts a quad between the two (papers3/0837), MNRAS sets its title a
// little left of the folio (papers6/0470). The position class (furnLineExpr) can print none of these.
// A line whose recorded parts stand elsewhere than their classes would put them is therefore printed
// at its recorded places (furnPlace.lineExpr); a text whose distance from the folio stays the same
// while the folio grows from one digit to two is one part with it.

// furnGapSlack is how far, in points, two pages' distances between folio and text may differ and be the same:
// a digit's side bearings.
const furnGapSlack = 1.5

// furnEdgeSlack is the distance in points under which a part stands at the edge or centre itself: the first
// letter's side bearing, and the rounding of the block's sides.
const furnEdgeSlack = 1.0

// furnFolioGrowth is the least difference, in points, of two pages' folio widths that counts as another
// number of digits (a digit is at least 3pt wide at 6pt).
const furnFolioGrowth = 2.5

// furnJoinFolios marks on the class's common lines (pages[0], one entry per page that carries them) each
// segment that keeps its distance from the folio beside it while the folio's width changes, and gives the
// text the folio's position class.
func furnJoinFolios(pages [][]furnLine) {
	for li := range pages[0] {
		for si := range pages[0][li].segments[1:] {
			if gap, ok := furnFixedGap(pages, li, si); ok {
				pair := pages[0][li].segments[si : si+2]
				pair[0].joined = gap
				if pair[0].folioOnly() {
					pair[1].class = pair[0].class
				} else {
					pair[0].class = pair[1].class
				}
			}
		}
	}
}

// furnFixedGap is the distance between segments si and si+1 of line li, one of them the folio, when two pages
// whose folios differ in width set them equally far apart. A text at the left that stays where it is and a folio at the
// right that grows away from it keep their distance too, but are two parts: the folio hangs in the margin.
func furnFixedGap(pages [][]furnLine, li, si int) (float64, bool) {
	first := pages[0][li].segments[si : si+2]
	folio := 0
	if first[1].folioOnly() {
		folio = 1
	}
	if !first[folio].folioOnly() || !first[0].placed() || !first[1].placed() {
		return 0, false
	}
	gap, width := first[1].x0-first[0].x1, first[folio].x1-first[folio].x0
	for _, lines := range pages[1:] {
		pair := lines[li].segments[si : si+2]
		if absFloat(pair[folio].x1-pair[folio].x0-width) > furnFolioGrowth {
			hung := pair[0].class == "left" && pair[1].class == "right" && absFloat(pair[0].x0-first[0].x0) <= furnGapSlack
			return gap, !hung && absFloat(pair[1].x0-pair[0].x1-gap) <= furnGapSlack
		}
	}
	return 0, false
}

// folioOnly reports a segment that is its folio and nothing else.
func (s furnSegment) folioOnly() bool {
	return s.folio == 0 && len(s.words) == 1
}

// placed reports a segment with a recorded extent.
func (s furnSegment) placed() bool {
	return s.x1 > s.x0
}

// furnGap is the space printed between two segments of one class: their recorded distance when they are
// one part of the line, else two ems, wider than the gap the reading splits at.
func furnGap(joined float64) string {
	if joined > 0 {
		return "#h(" + furnSignedPoints(joined) + ");"
	}
	return " #h(2em) "
}

// furnPart is a run of joined segments of one line: what is printed in one place.
type furnPart struct {
	markup string
	class  string
	x0, x1 float64
}

// furnParts is the line's parts, nil when a segment has no recorded extent.
func furnParts(line furnLine, offset int) []furnPart {
	parts := []furnPart{}
	joined := 0.0
	for _, segment := range line.segments {
		if !segment.placed() {
			return nil
		}
		markup := furnSegmentText(segment, offset)
		if joined > 0 {
			last := &parts[len(parts)-1]
			last.markup += furnGap(joined) + markup
			last.x1 = segment.x1
		} else {
			parts = append(parts, furnPart{markup: markup, class: segment.class, x0: segment.x0, x1: segment.x1})
		}
		joined = segment.joined
	}
	return parts
}

// furnSpreadExpr is the line printed at its recorded places in the block [left, right]; false when its
// position classes put its parts there already, or when its parts, kept inside the block, would meet
// (LaTeX set the folio in the margin, papers4/1021).
func furnSpreadExpr(line furnLine, block furnPlace, offset int) (string, bool) {
	parts := furnParts(line, offset)
	if len(parts) == 0 || !block.spread(parts) {
		return "", false
	}
	var builder strings.Builder
	builder.WriteString("block(width: 100%)[")
	end := block.left - furnFolioGrowth
	for _, part := range parts {
		align, dx, x0, x1 := block.put(part)
		if absFloat(dx) < furnEdgeSlack {
			dx = 0
		}
		if x0 < end+furnFolioGrowth {
			return "", false
		}
		end = x1
		builder.WriteString("#place(" + align + ", dx: " + furnSignedPoints(dx) + ")[" + part.markup + "]")
	}
	builder.WriteString(furnStrut + "]")
	return builder.String(), true
}

// spread reports parts that the position classes (furnLineExpr) would print elsewhere: two of one class,
// one off its class's place by more than furnCentreShare of the block's width, or a centred text that
// leaves no room beside it for a folio of three digits.
func (f furnPlace) spread(parts []furnPart) bool {
	width := f.right - f.left
	seen := map[string]bool{}
	for _, part := range parts {
		_, _, x0, x1 := f.put(part)
		if seen[part.class] || absFloat(f.offset(part.class, x0, x1)) > furnCentreShare*width {
			return true
		}
		seen[part.class] = true
		if part.class == "centre" && len(parts) > 1 && width-(x1-x0) < 2*furnFolioRoom {
			return true
		}
	}
	return false
}

// furnFolioRoom is the width in points of a folio of three digits at 10pt with a space beside it.
const furnFolioRoom = 18.0

// offset is how far the extent [x0, x1] stands from a position class's place.
func (f furnPlace) offset(class string, x0, x1 float64) float64 {
	switch class {
	case "left":
		return x0 - f.left
	case "right":
		return x1 - f.right
	}
	return float64((x0+x1)/2) - float64((f.left+f.right)/2)
}

// put is the part's alignment, its offset from that edge or centre, and its extent, kept inside the block:
// a text centred on the block from its centre, any other from the nearest of the two edges and the centre.
func (f furnPlace) put(part furnPart) (align string, dx, x0, x1 float64) {
	width := min(part.x1-part.x0, f.right-f.left)
	x0 = furnClamp(part.x0, f.left, f.right-width)
	x1 = x0 + width
	align, dx = "center", f.offset("centre", x0, x1)
	if absFloat(dx) <= furnCentreShare*(f.right-f.left) {
		return align, dx, x0, x1
	}
	for _, edge := range []string{"left", "right"} {
		if at := f.offset(edge, x0, x1); absFloat(at) < absFloat(dx) {
			align, dx = edge, at
		}
	}
	return align, dx, x0, x1
}

// furnBlock is the text block's sides on a page and how far they stand from an odd page's: a two-sided
// layout's even pages have the margins changed over.
func (s PageSetup) furnBlock(page int) (left, right, shift float64) {
	left, right = s.Left, s.Width-s.Right
	if s.TwoSided && page%2 == 0 {
		left, right = s.Right, s.Width-s.Left
	}
	return left, right, left - s.Left
}

// furnShift moves a page's segments by -shift, to where they would stand on an odd page.
func furnShift(bands map[string][]furnLine, shift float64) {
	for _, lines := range bands {
		for _, line := range lines {
			for index := range line.segments {
				line.segments[index].x0 -= shift
				line.segments[index].x1 -= shift
			}
		}
	}
}

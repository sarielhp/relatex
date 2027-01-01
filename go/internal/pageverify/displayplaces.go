package pageverify

import "math"

// Where the displayed formulas stand across the page. A class sets them all in the middle of the column, or all at the left (fleqn), and so does
// the page. One formula says little, for its column, its list and its margin differ; but of formulas of different widths either the left ends
// agree or the middles. In a released version 82 formulas of papers2/0438 stood in the middle that are printed at the left, and nothing told.

const (
	// Fewer displays than leastDisplays say nothing.
	leastDisplays = 6
	// Displays as wide as each other, by sameWidth of their width, count once: both their ends and their middles agree.
	sameWidth = 0.05
	// Two left ends or two middles are one place when they differ by onePlace at the most, in bp of print or px of the page: letters begin a
	// little beside their boxes. It is a place of a column when leastThere formulas have it.
	onePlace   = 3.0
	leastThere = 3
	// The displays surely stand at the places that mostThere of them have, when no more than fewThere have a place of the other sort.
	mostThere = 0.6
	fewThere  = 0.35
)

// extent is the left and the right end of a displayed formula, in bp or px.
type extent struct{ left, right float64 }

func (e extent) width() float64  { return e.right - e.left }
func (e extent) middle() float64 { return (e.left + e.right) / 2 }

// displayed is a displayed formula with its ends on both sides.
type displayed struct {
	shown          DrawnFormula
	own            *PrintedFormula
	inPrint, drawn extent
}

// displayFindings tells once when the displays of the document stand in the middle on one side only.
func displayFindings(inPrint formulaParts, drawn []DrawnFormula, numbers map[string]int) []Finding {
	var all []displayed
	for _, shown := range drawn {
		own := inPrint.printed[numbers[shown.ID]]
		if !shown.Display || own == nil || len(own.Glyphs) == 0 || shown.View != nil && shown.View.Scrolls {
			continue
		}
		one := displayed{shown: shown, own: own}
		var printed, onPage bool
		parts := partsOfPage(shown)
		one.inPrint, printed = printedExtent(own.Glyphs, parts.labels)
		one.drawn, onPage = drawnExtent(parts.signs)
		if printed && onPage {
			all = append(all, one)
		}
	}
	atLeft, inMiddle := standsAt(all, func(one displayed) extent { return one.inPrint })
	left, middle := standsAt(all, func(one displayed) extent { return one.drawn })
	var text string
	switch {
	case atLeft && middle:
		text = "displayed formulas are printed at the left, on the page in the middle"
	case inMiddle && left:
		text = "displayed formulas are printed in the middle, on the page at the left"
	default:
		return nil
	}
	first := all[0]
	printed, onPage := halves("display", text)
	return []Finding{{Part: partFormula, Printed: printed, OnPage: onPage, Page: first.own.Glyphs[0].Page, Formula: numbers[first.shown.ID],
		ID: first.shown.ID, Kind: "display", Text: text, Shown: first.shown.Text, Words: first.shown.Words, InPrint: first.own.spot()}}
}

// printedExtent is that of a formula on one page, without its number.
func printedExtent(glyphs []PrintedGlyph, labels []DrawnSign) (extent, bool) {
	found, em := extent{math.Inf(1), math.Inf(-1)}, printedUnit(glyphs)
	_, signs := numberApart(printedSigns(glyphs), labels)
	for _, sign := range signs {
		if sign.Row != signs[0].Row {
			return found, false
		}
		found.left, found.right = min(found.left, float64(sign.Left*em)), max(found.right, float64(sign.Right*em))
	}
	return found, len(signs) > 0
}

func drawnExtent(signs []DrawnSign) (extent, bool) {
	found := extent{math.Inf(1), math.Inf(-1)}
	for _, sign := range signs {
		found.left, found.right = min(found.left, sign.Left), max(found.right, sign.Right)
	}
	return found, len(signs) > 0
}

// standsAt is whether the displays surely stand at the left, and whether surely in the middle, of a few columns and lists.
func standsAt(all []displayed, side func(displayed) extent) (atLeft, inMiddle bool) {
	var different []extent
	for _, one := range all {
		own, seen := side(one), false
		for _, other := range different {
			seen = seen || math.Abs(own.width()-other.width()) < float64(sameWidth*own.width()) && math.Abs(own.left-other.left) < onePlace
		}
		if !seen {
			different = append(different, own)
		}
	}
	if len(different) < leastDisplays {
		return false, false
	}
	left, middle := onOnePlace(different, func(one extent) float64 { return one.left }), onOnePlace(different, extent.middle)
	return left >= mostThere && middle <= fewThere, middle >= mostThere && left <= fewThere
}

// onOnePlace is which part of the displays has a place that others have too.
func onOnePlace(all []extent, place func(extent) float64) float64 {
	count := 0
	for _, one := range all {
		same := 0
		for _, other := range all {
			if math.Abs(place(one)-place(other)) <= onePlace {
				same++
			}
		}
		if same >= leastThere {
			count++
		}
	}
	return float64(count) / float64(len(all))
}

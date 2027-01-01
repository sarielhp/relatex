package pageverify

import (
	"fmt"
	"math"
	"regexp"
	"slices"
)

// The accents and braces of a formula: which signs each stands over or under, in print and on the page (accents.rb).

const (
	// asideAccent is how far beside the middle of its letter an accent may stand, in em, more than in print.
	asideAccent = 0.35
	// A narrow accent has a box of at most narrowAccent, in em, in print, and ink of at most wideAccent on the page.
	narrowAccent = 0.64
	wideAccent   = 0.62
	// mostUnder is how many signs after an accent may be under it, edge how far beyond its ends their middles may lie.
	mostUnder = 40
	edge      = 0.12
)

// widened are the fonts of TeX with the wide accents.
var widened = regexp.MustCompile(`^(?:cmex|lmex|yhcmex|txex|ntxexx?|zplexx|MnSymbolE|mathx|stix-mathex|.*mathextension|mdbch\w*7v|zptmcm(?:7|r)v|msbm)`)

// stretchedAccents are the accents that have wide forms.
var stretchedAccents = set("ˆ", "˜", "ˇ", "˘", "→", "←", "↔")

// accentFindings: pairs are all of the formula, in print's order: an accent comes before the signs it stands
// over, a brace after or before.
func accentFindings(pairs []pair) []fault {
	var found []fault
	for index, own := range pairs {
		switch {
		case own[0].accent() || overArrow(own):
			found = append(found, accentFault(pairs, index)...)
		case own[0].Char == brace:
			if wrong, ok := braceFault(own, pairs, index); ok {
				found = append(found, wrong)
			}
		}
	}
	return found
}

// overArrow is an arrow over a part, which the page sets as an accent.
func overArrow(own pair) bool {
	return own[0].arrow() && own[1].Drawn != nil && own[1].Drawn.Attached == "over" && own[1].Size > 0.65
}

func accentFault(pairs []pair, index int) []fault {
	inPrint, page := pairs[index][0], pairs[index][1]
	var base []pair
	for _, own := range pairs[index+1 : min(index+mostUnder+1, len(pairs))] {
		if !own[0].accent() {
			base = append(base, own)
		}
	}
	if len(base) == 0 || inPrint.Row != base[0][0].Row {
		return nil
	}
	over := covered(inPrint, sideOf(base, 0))
	if inPrint.width() > narrowAccent*base[0][0].Size || widened.MatchString(inPrint.Font) {
		if wrong, ok := narrower(inPrint, page, sideOf(base, 1), over); ok {
			return []fault{wrong}
		}
		return nil
	}
	if wrong, ok := wider(inPrint, page, base[0]); ok {
		return []fault{wrong}
	}
	if wrong, ok := aside(inPrint, page, base[0]); ok {
		return []fault{wrong}
	}
	if wrong, ok := touching(inPrint, page, base[0]); ok {
		return []fault{wrong}
	}
	return nil
}

func sideOf(pairs []pair, side int) []*Sign {
	found := make([]*Sign, len(pairs))
	for index, own := range pairs {
		found[index] = own[side]
	}
	return found
}

// covered is how many of the signs that follow an accent it stands over, at least and at most: one at its end
// may be a script beside it.
func covered(accent *Sign, base []*Sign) [2]int {
	var found [2]int
	base = withoutLimits(base)
	for side, reach := range []float64{edge, -edge} {
		count := 0
		for count < len(base) && base[count].centre() > accent.Left-edge && base[count].centre() < accent.Right-reach {
			count++
		}
		found[side] = count
	}
	return found
}

// withoutLimits are the signs under an accent but for the limits under the first of them: they stand under the ring of \mathring\prod too.
func withoutLimits(base []*Sign) []*Sign {
	if len(base) == 0 {
		return base
	}
	first := base[0]
	return slices.DeleteFunc(slices.Clone(base), func(sign *Sign) bool { return sign.Size < 0.9*first.Size && sign.middle() > first.Bottom })
}

// accentCentre is the middle of a printed accent. The accents of an OpenType font have no width: they are drawn left of their place, their
// middle a quarter of an em from it (books/0004, \vec c).
func accentCentre(accent *Sign) float64 {
	if accent.width() > 0 {
		return accent.centre()
	}
	return accent.Left - float64(0.25*accent.Size)
}

func aside(inPrint, page *Sign, base pair) (fault, bool) {
	printed := (accentCentre(inPrint) - base[0].centre()) / math.Max(base[0].Size, 0.1)
	shown := (page.centre() - base[1].centre()) / math.Max(base[1].Size, 0.1)
	if math.Abs(printed-shown) <= asideAccent {
		return fault{}, false
	}
	direction := "right"
	if shown < printed {
		direction = "left"
	}
	return fault{kind: "accent", text: fmt.Sprintf("«%s» is printed over «%s», on the page %s em %s of it",
		inPrint.Char, base[0].Char, number(round(math.Abs(shown-printed), 2)), direction)}, true
}

// An accent of the text's size whose ink is nearer to its letter than touchingAccent, in em, half a pixel,
// touches it: it reads as a part of the letter. Of smaller ones the browser's places are too coarse to tell.
const (
	touchingAccent = 0.03
	fullSize       = 0.95
	// How far beside its letter's middle such an accent stands at most.
	besideAccent = 0.3
)

func touching(inPrint, page *Sign, base pair) (fault, bool) {
	letter := base[1]
	if page.Drawn == nil || min(page.Size, letter.Size) < fullSize || math.Abs(page.centre()-letter.centre()) > besideAccent ||
		letter.Top-page.Bottom >= touchingAccent {
		return fault{}, false
	}
	return fault{kind: "accent", text: fmt.Sprintf("«%s» is printed above «%s», on the page it touches it", inPrint.Char, base[0].Char)}, true
}

func wider(inPrint, page *Sign, base pair) (fault, bool) {
	if !stretchedAccents[inPrint.Char] || page.width()/math.Max(base[1].Size, 0.1) <= wideAccent || base[1].width() > page.width() {
		return fault{}, false
	}
	return fault{kind: "accent", text: fmt.Sprintf("«%s» over «%s» is printed narrow, on the page wide", inPrint.Char, base[0].Char)}, true
}

func narrower(inPrint, page *Sign, base []*Sign, over [2]int) (fault, bool) {
	shown := covered(page, base)
	// A script letter leans, and so its accent reaches over the sign after it.
	fewer := shown[1]*2 <= over[0] && over[0]-shown[1] > 1
	more := shown[0] >= over[1]*2 && shown[0] > over[1]+2
	if !fewer && !more {
		return fault{}, false
	}
	there := "narrow"
	if shown[1] != 0 {
		there = "over " + signCount(shown[1])
	}
	return fault{kind: "accent", text: fmt.Sprintf("«%s» is printed over %s, on the page %s", inPrint.Char, signCount(over[0]), there)}, true
}

func signCount(count int) string {
	if count == 1 {
		return "1 sign"
	}
	return fmt.Sprintf("%d signs", count)
}

// braceFault: a brace is as wide as its part, so the signs between its ends in print are between them on the page.
func braceFault(own pair, pairs []pair, index int) (fault, bool) {
	inPrint, page := own[0], own[1]
	printed, shown := 0, 0
	for _, near := range pairs[max(index-mostUnder, 0):min(index+mostUnder+1, len(pairs))] {
		if !underBrace(inPrint, near[0]) {
			continue
		}
		printed++
		if centre := near[1].centre(); centre >= page.Left-edge && centre <= page.Right+edge {
			shown++
		}
	}
	if printed == 0 || shown*2 >= printed {
		return fault{}, false
	}
	return fault{kind: "brace", text: fmt.Sprintf("a brace is printed along %s, on the page along %d", signCount(printed), shown)}, true
}

// underBrace is whether a printed sign is part of what the printed brace stands along.
func underBrace(inPrint, one *Sign) bool {
	if one.Char == brace || one.accent() || one.Size < 0.8*inPrint.Size {
		return false
	}
	return one.Row == inPrint.Row && one.centre() >= inPrint.Left && one.centre() <= inPrint.Right && math.Abs(one.stand()-inPrint.middle()) < 3
}

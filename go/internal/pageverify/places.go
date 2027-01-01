package pageverify

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// How a sign stands to the one before it, in print and on the page (places.rb): on its line, raised or
// lowered, beside it or over and under it, smaller or larger; and the alphabet of each letter.

const (
	// onLine: two signs stand on one line when their lines differ by less than this, in em.
	onLine = 0.1
	// apartLetters and apartSigns are how far, in em, the two differences must be apart for a finding:
	// TeX's box of a letter's line is exact, that of a sign is not its ink.
	apartLetters = 0.12
	apartSigns   = 0.32
	// The two rows of a formula stand on each other when the page leaves less than rowPart of the printed
	// distance, below rowHeight em.
	rowPart   = 0.62
	rowHeight = 0.95
	// A limit begins before the end of its sign by underLimit, in em; a script begins at it.
	underLimit  = -0.45
	besideLimit = -0.12
	smallerSize = 0.88
	// scriptOfScript: a letter smaller than this part of another is a script in a script.
	scriptOfScript = 0.6
	// scriptDrop is how much lower or higher than printed a script may stand, in em.
	scriptDrop = 0.25
	// scriptReach: a sign printed as far as this below or above a letter, in em, is none of its scripts. It belongs to a
	// denominator or to another limit, which a browser sets in its own way.
	scriptReach = 1
	largerSize  = 1.14
	// reachOver is how far, in em, a sign may reach over the one before it.
	reachOver = 0.3
)

// checkedApart are the signs that belong to the ones around them otherwise: checked by themselves, and roots.
var checkedApart = union(set("√", "⏞", "′"), accents)

// alphabetLetters are the letters that have alphabets.
var alphabetLetters = regexp.MustCompile(`^[A-Za-z0-9\x{391}-\x{3C9}]$`)

func union(sets ...map[string]bool) map[string]bool {
	found := map[string]bool{}
	for _, own := range sets {
		for char := range own {
			found[char] = true
		}
	}
	return found
}

// brackets have an index beside them, never a limit.
var brackets = set("(", ")", "[", "]", "{", "}", "|", "∥", "⟨", "⟩", "⌊", "⌋", "⌈", "⌉")

// rowOpeners are the delimiters whose first row is higher over its middle when the rows are wider apart.
var rowOpeners = set("(", "[", "{", "|")

var lineNames = map[int]string{0: "on its line", -1: "raised", 1: "lowered"}

// placeFindings are the faults of places; lines are the printed lines of the formula, those of its
// fractions among them.
func placeFindings(pairs []pair, display bool, lines []Line) []fault {
	var shown []pair
	for _, own := range pairs {
		if !checkedApart[own[0].Char] && !overArrow(own) {
			shown = append(shown, own)
		}
	}
	var breaks map[int]bool
	if !display {
		breaks = breaksAt(sideOf(shown, 0), lines)
	}
	found := neighbours(shown, breaks, lines)
	found = append(found, primes(pairs)...)
	return append(found, alphabetFaults(pairs)...)
}

// misplaced is a sign that stands otherwise than printed to the one before it.
type misplaced struct {
	before pair
	char   string
	difference
}

// neighbours puts each sign against the last one of its size, or larger, on whose line or beside which it is
// printed: what follows a script stands to what the script belongs to. What follows a sign that is out of its
// place is not misplaced itself, but a script of a misplaced script is one.
func neighbours(shown []pair, breaks map[int]bool, lines []Line) []fault {
	if len(shown) == 0 {
		return nil
	}
	open := []pair{shown[0]}
	var found []misplaced
	// resized is the last sign that stands in another size than printed: only its scripts are put against it.
	var resized pair
	for index := 1; index < len(shown); index++ {
		other := shown[index]
		if open[len(open)-1][0].Row != other[0].Row || breaks[index] {
			open = []pair{other}
			continue
		}
		last := open[len(open)-1]
		if len(open) > 1 && last == resized && level(other[0]) >= 0.9*level(last[0]) {
			open = open[:len(open)-1]
		}
		for len(open) > 1 && past(open[len(open)-1][0], other[0], open[len(open)-2][0]) {
			open = open[:len(open)-1]
		}
		one := open[len(open)-1]
		wrong, ok := neighbour(one, other, lines)
		if ok && wrong.kind == "place" && last != one && inPlace(last, other, lines) {
			ok = false
		}
		if ok && wrong.kind == "size" {
			resized = other
		}
		if !ok || other == resized || level(other[0]) < 0.9*level(one[0]) {
			open = append(open, other)
		}
		if ok {
			found = append(found, misplaced{one, other[0].Char, wrong})
		}
	}
	return worded(found)
}

// inPlace: an exponent as small as the index it belongs to is told from the next script of the letter by standing
// right beside that index.
func inPlace(last, other pair, lines []Line) bool {
	wrong, ok := neighbour(last, other, lines)
	moved := relate(last[0], other[0]).lower - relate(last[1], other[1]).lower
	return (!ok || wrong.kind == "size") && math.Abs(moved) < apartSigns
}

// worded makes one finding of a part that is raised or lowered as a whole, not one for each of its signs.
func worded(found []misplaced) []fault {
	var faults []fault
	start := 0
	for index := 1; index <= len(found); index++ {
		if index < len(found) && together(found[index-1], found[index]) {
			continue
		}
		group := found[start:index]
		start = index
		var signs []string
		for _, own := range group[:min(len(group), 20)] {
			signs = append(signs, own.char)
		}
		verb := "are"
		if len(group) == 1 {
			verb = "is"
		}
		first := group[0]
		faults = append(faults, fault{kind: first.kind, text: fmt.Sprintf("«%s» after «%s» %s printed %s, on the page %s",
			strings.Join(signs, " "), first.before[0].Char, verb, first.printed, first.shown)})
	}
	return faults
}

func together(one, other misplaced) bool {
	return one.before == other.before && one.kind == "place" && other.kind == "place"
}

// past is whether a script is over when the next sign comes: a larger one, or one of its size that is on
// another line, as the lower index is after the upper one.
func past(last, other, before *Sign) bool {
	if level(last) < 0.9*level(other) {
		return true
	}
	return level(before) > 1.1*level(last) && level(last) < 1.1*level(other) && step((other.stand()-last.stand())/math.Max(last.Size, 0.1)) != 0
}

func level(sign *Sign) float64 {
	if sign.tall() {
		return 1
	}
	return sign.Size
}

// primes: a prime hangs at the top of its letter.
func primes(pairs []pair) []fault {
	var found []fault
	for index := 0; index+1 < len(pairs); index++ {
		one, other := pairs[index], pairs[index+1]
		if other[0].Char != "′" || !one[0].letter() {
			continue
		}
		inPrint := (other[0].middle() - one[0].Line) / math.Max(one[0].Size, 0.1)
		page := (other[1].middle() - one[1].Line) / math.Max(one[1].Size, 0.1)
		if inPrint < -0.3 && page > -0.15 {
			found = append(found, fault{kind: "place", text: fmt.Sprintf("the prime after «%s» is printed raised%s, on the page%s", one[0].Char, ems(inPrint), ems(page))})
		}
	}
	return found
}

// relation is how much lower the second stands, how far it begins after the end of the first, how much
// smaller it is, and how far it is above or below it, in ems of the larger.
type relation struct{ lower, gap, ratio, clear float64 }

func relate(one, other *Sign) relation {
	em := math.Max(level(one), level(other))
	if em == 0 {
		em = 1
	}
	return relation{(other.stand() - one.stand()) / em, (other.Left - one.Right) / em, other.Size / one.Size,
		math.Max(other.Top-one.Bottom, one.Top-other.Bottom) / em}
}

// parted is whether one of two signs is over or under a line and the other is not: the parts of a fraction
// stand where its line puts them.
func parted(one, other *Sign, lines []Line) bool {
	return slices.ContainsFunc(lines, func(line Line) bool {
		if line.Row != other.Row || line.Right-line.Left < line.Bottom-line.Top {
			return false
		}
		at := func(sign *Sign) bool {
			return sign.centre() >= line.Left && sign.centre() <= line.Right && math.Abs(sign.middle()-line.Top) < 1
		}
		return at(one) != at(other)
	})
}

func step(lower float64) int {
	switch {
	case math.Abs(lower) <= onLine:
		return 0
	case lower > 0:
		return 1
	}
	return -1
}

// difference is the kind of a misplaced sign, what is printed and what the page shows.
type difference struct{ kind, printed, shown string }

// neighbour is what is wrong with the place of other beside one; false when it stands as printed.
func neighbour(one, other pair, lines []Line) (difference, bool) {
	if one[0].Set == other[0].Set || one[1].Set == other[1].Set {
		return difference{}, false
	}
	inPrint, page := relate(one[0], other[0]), relate(one[1], other[1])
	letters := one[0].letter() && other[0].letter()
	limit := apartSigns
	if letters && !parted(one[0], other[0], lines) {
		limit = apartLetters
	}
	// The index of an index: its line may stand near that of the letter before.
	if other[0].Size < scriptOfScript*one[0].Size {
		limit = apartSigns
	}
	if found, ok := heightFault(one, other, inPrint, page, limit); ok {
		return found, true
	}
	if found, ok := orderFault(one, other, inPrint, page); ok {
		return found, true
	}
	// Two scripts of one letter, the lower after the upper one: how far it stands to the right makes it no limit.
	scripts := letters && one[0].Size < 0.9 && inPrint.ratio >= smallerSize && inPrint.ratio <= largerSize
	// Nothing is set under a bracket: the index of one with an exponent may begin before its end.
	if found, ok := limitFault(inPrint, page); ok && !scripts && !brackets[one[0].Char] {
		return found, true
	}
	if found, ok := sizeFault(one, other, inPrint, page); ok {
		return found, true
	}
	return scriptFault(one, other, inPrint, page)
}

// centredLetter is whether a letter stands with its middle on the axis of its neighbour's line: TeX sets a letter used as an operator so
// (\stackrel{\rightarrow}{p}, 0.13 em higher), a browser leaves it on the line.
func centredLetter(sign, beside *Sign) bool {
	const same, most = 0.03, 0.2
	raised := math.Abs(sign.stand() - beside.stand())
	return sign.letter() && sign.Size > 0.9 && beside.Size > 0.9 && raised < most && math.Abs(sign.middle()-(beside.stand()-0.25)) < same
}

func heightFault(one, other pair, inPrint, page relation, limit float64) (difference, bool) {
	printed, shown := step(inPrint.lower), step(page.lower)
	if printed == shown {
		return closeRows(inPrint, page)
	}
	// The first row after a tall delimiter is higher over its middle when the rows are wider apart.
	if printed*shown == 0 && rowOpeners[one[0].Char] && one[0].height() > tallDelimiter && !other[0].delimiter() {
		return difference{}, false
	}
	if math.Abs(inPrint.lower-page.lower) < limit || shown == 0 && (centredLetter(one[0], other[0]) || centredLetter(other[0], one[0])) {
		return difference{}, false
	}
	return difference{"place", lineNames[printed] + ems(inPrint.lower), lineNames[shown] + ems(page.lower)}, true
}

// orderFault: a sign that is printed after the one before it and stands before it on the page, or on it.
func orderFault(one, other pair, inPrint, page relation) (difference, bool) {
	if step(inPrint.lower) != 0 || step(page.lower) != 0 || inPrint.gap <= -0.1 || page.gap >= -reachOver {
		return difference{}, false
	}
	if other[1].centre() < one[1].Left {
		return difference{"order", "to the right of it", "to the left of it"}, true
	}
	return difference{"order", "beside it", number(round(-page.gap, 2)) + " em over it"}, true
}

func ems(value float64) string {
	if math.Abs(value) <= onLine {
		return ""
	}
	return " " + number(round(math.Abs(value), 2)) + " em"
}

// closeRows finds rows that run into each other.
func closeRows(inPrint, page relation) (difference, bool) {
	if inPrint.lower < rowHeight || inPrint.gap > -1 || page.lower >= rowHeight || page.lower > rowPart*inPrint.lower {
		return difference{}, false
	}
	return difference{"rows", "a row" + ems(inPrint.lower) + " below", "only" + ems(page.lower) + " below"}, true
}

// limitFault finds a limit under or over its sign against a script beside it.
func limitFault(inPrint, page relation) (difference, bool) {
	if step(inPrint.lower) == 0 || math.Abs(inPrint.lower) > 2.5 {
		return difference{}, false
	}
	if inPrint.gap >= besideLimit && inPrint.gap <= 0.6 && limitPlace(page) {
		return difference{"limits", "beside it", "under or over it"}, true
	}
	if limitPlace(inPrint) && page.gap >= besideLimit && page.gap <= 0.6 {
		return difference{"limits", "under or over it", "beside it"}, true
	}
	return difference{}, false
}

func limitPlace(place relation) bool {
	return place.gap >= -3 && place.gap <= underLimit && place.clear > -0.1
}

// scriptFault finds a script that hangs lower, or stands higher, than printed.
func scriptFault(one, other pair, inPrint, page relation) (difference, bool) {
	if math.Abs(inPrint.lower) >= scriptReach {
		return difference{}, false
	}
	if !one[0].letter() || !other[0].letter() || inPrint.ratio >= smallerSize || step(inPrint.lower) == 0 || math.Abs(inPrint.lower-page.lower) <= scriptDrop {
		return difference{}, false
	}
	return difference{"script", lineNames[step(inPrint.lower)] + ems(inPrint.lower), lineNames[step(page.lower)] + ems(page.lower)}, true
}

func sizeFault(one, other pair, inPrint, page relation) (difference, bool) {
	// Signs are set in other sizes than the letters they stand between, as the stroke of a small fraction is.
	if !one[0].letter() || !other[0].letter() || one[1].Size <= 0 || other[1].Size <= 0 {
		return difference{}, false
	}
	printed, shown := grade(inPrint.ratio), grade(page.ratio)
	if printed == shown || math.Abs(inPrint.ratio/page.ratio-1) <= 0.2 {
		return difference{}, false
	}
	return difference{"size", printed, shown}, true
}

func grade(ratio float64) string {
	switch {
	case ratio < smallerSize:
		return "smaller"
	case ratio > largerSize:
		return "larger"
	}
	return "in the same size"
}

// alphabetFaults finds the letters drawn in another alphabet than printed, once for each letter and alphabet.
func alphabetFaults(pairs []pair) []fault {
	states := make([]string, len(pairs))
	for index, own := range pairs {
		states[index] = alphabetState(own[0], own[1])
	}
	words := alphabetRuns(pairs, states)
	var found []fault
	for index, own := range pairs {
		if states[index] != "" {
			found = append(found, fault{kind: "alphabet", text: "«" + own[0].Char + "» " + states[index], word: words[index], state: states[index]})
		}
	}
	return distinct(found)
}

// sameCaps is the most by which the height of a printed small capital differs from the page's, in ems. The name of an OpenType font does
// not say that its letters are printed as small capitals (papers5/1461); a small capital I is a fifth of an em lower than an i.
const sameCaps = 0.1

// alphabetState is how the alphabet of a letter differs on the page, "" when it does not.
func alphabetState(inPrint, page *Sign) string {
	if !alphabetLetters.MatchString(inPrint.Char) {
		return ""
	}
	printed, shown := plainAlphabet(inPrint), plainAlphabet(page)
	if shown == printed|Caps && math.Abs(inPrint.height()-page.height()) < sameCaps {
		printed = shown
	}
	digit := strings.IndexFunc(inPrint.Char, isNumber) >= 0
	if printed == shown || (digit && (printed|shown)&(Bold|Blackboard) == 0) {
		return ""
	}
	return "is printed " + alphabetName(printed) + ", on the page " + alphabetName(shown)
}

// plainAlphabet is the alphabet without what the page's fonts do not tell apart. A Greek letter of a font of
// blackboard letters is not one of them.
func plainAlphabet(sign *Sign) Alphabet {
	found := sign.Alphabet &^ Sans
	if strings.IndexFunc(sign.Char, latinOrDigit) < 0 {
		found &^= Blackboard
	}
	// Only a small letter shows whether it is set in small capitals.
	if strings.IndexFunc(sign.Char, unicode.IsLower) < 0 {
		found &^= Caps
	}
	return found
}

func latinOrDigit(r rune) bool {
	return (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
}

func alphabetName(alphabet Alphabet) string {
	var found []string
	for index, name := range alphabetNames {
		if alphabet&(1<<index) != 0 {
			found = append(found, name)
		}
	}
	if len(found) == 0 {
		return "upright"
	}
	return strings.Join(found, " ")
}

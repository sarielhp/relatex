package reading

import (
	"slices"
	"unicode"
	"unicode/utf8"
)

// A text-mode LaTeX thin space is a user kern of .16667em (\thinspace, \,), with amsmath one of .1667em. TeX reads
// the fraction in 16.16 fixed point.
var thinSpaceFractions = []int64{10923, 10925}

// In text \: is a kern of .2222em and \; one of .2777em (\medspace, \thickspace). They part two words as a space does (papers2/0433).
var wideSpaceFractions = []int64{14562, 18199}

// spaceOf reports whether width, in sp, is that of one of these spaces in a font whose quad is quad sp. TeX takes the
// fraction of the em and cuts off what is less than 1 sp.
func spaceOf(fractions []int64, width, quad int64) bool {
	return quad > 0 && quad < 1<<30 &&
		slices.ContainsFunc(fractions, func(fraction int64) bool { return quad*fraction>>16 == width })
}

type textKerns struct {
	quads  map[int64]int64
	widths map[int64]map[int64]int64 // owner -> preceding slot -> kern width (sp)
	wide   map[KernSlot]wideGap      // the gap before an item
	// inContents: the records are those of a contents list; entries are the owners of the wide gaps in one.
	inContents bool
	entries    map[int64]bool
}

func (k *textKerns) observeFont(font, quad int64) {
	if prev, seen := k.quads[font]; seen && prev != quad {
		quad = 0 // conflicting observations
	}
	k.quads[font] = quad
}

func (k *textKerns) observeKern(owner, slot, width int64) {
	if k.widths[owner] == nil {
		k.widths[owner] = map[int64]int64{}
	}
	if _, seen := k.widths[owner][slot]; seen {
		width = 0 // several kerns do not identify a single thin space
	}
	k.widths[owner][slot] = width
}

// KernSlot identifies the text item immediately before a recorded user kern.
type KernSlot struct{ Owner, Slot int64 }

// ThinSpaceCandidate names the text item after a kern with the exact width
// of a thin space or of a wider one. Keep it only where the shipped glyphs show that gap.
type ThinSpaceCandidate struct {
	Width int64
	// Formula is whether a formula stands before the kern or after it: how far its ink is from the end of its box is not recorded.
	Formula bool
	wide    bool
	next    *FlowItem
}

// Keep marks the start of the following text item with the observed space.
func (c ThinSpaceCandidate) Keep() {
	c.next.Space, c.next.HasSpace = "\u2009", true
	if c.wide {
		c.next.Space = " "
	}
}

func (k *textKerns) candidates(candidate *FlowCandidate, found map[KernSlot]ThinSpaceCandidate) {
	owner, ok := candidate.Owner.(int64)
	if !ok || candidate.Group == "math" || candidate.Role == "code" {
		return
	}
	thin, wide := map[int64]bool{}, map[int64]bool{}
	for slot, width := range k.widths[owner] {
		thin[slot], wide[slot] = k.parts(candidate.Items, slot, width)
	}
	for slot, width := range k.widths[owner] {
		if thin[slot] && !spacedOut(candidate.Items, thin, slot) {
			found[KernSlot{owner, slot}] = ThinSpaceCandidate{Width: width, Formula: candidate.Items[slot-1].Type == "math" || candidate.Items[slot].Type == "math", wide: wide[slot], next: candidate.Items[slot]}
		}
	}
}

// parts reports whether the kern before the item at slot is a thin space between two texts, or between a text and a formula, or a wider one.
func (k *textKerns) parts(items []*FlowItem, slot, width int64) (space, wide bool) {
	if slot < 1 || slot >= int64(len(items)) || width <= 0 {
		return false, false
	}
	left, right := items[slot-1], items[slot]
	if right.Space != "" {
		return false, false
	}
	// The font is that of the text, before the kern if one is there.
	var font int64
	switch {
	case left.Type == "text" && left.Text != "" && (right.Type == "math" || right.Type == "text" && right.Text != ""):
		font = fontOf(left)
	case left.Type == "math" && right.Type == "text" && right.Text != "":
		font = fontOf(right)
	default:
		return false, false
	}
	wide = spaceOf(wideSpaceFractions, width, k.quads[font])
	return wide || spaceOf(thinSpaceFractions, width, k.quads[font]), wide
}

func fontOf(text *FlowItem) int64 {
	if style, styled := text.Style.(int64); styled {
		return style
	}
	return text.Font
}

// spacedWord is the number of letters from which a row of single letters with thin spaces between them is a word set wide
// (A\,B\,S\,T\,R\,A\,C\,T), whose spaces part nothing.
const spacedWord = 4

// spacedOut reports whether the thin space before the item at slot is inside a word set wide.
func spacedOut(items []*FlowItem, thin map[int64]bool, slot int64) bool {
	first, last := slot-1, slot
	for thin[first] {
		first--
	}
	for thin[last+1] {
		last++
	}
	alone := func(item *FlowItem) bool {
		letter, size := utf8.DecodeRuneInString(item.Text)
		return size == len(item.Text) && unicode.IsLetter(letter)
	}
	return last-first+1 >= spacedWord && !slices.ContainsFunc(items[first:last+1], func(item *FlowItem) bool { return !alone(item) })
}

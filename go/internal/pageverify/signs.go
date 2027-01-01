package pageverify

import (
	"math"
	"strings"
	"unicode"
)

// The signs of both sides, spelled alike and in one unit (signs.rb). The pieces a tall delimiter, a root, a
// brace or a long arrow is printed of are one sign.

func set(chars ...string) map[string]bool {
	found := map[string]bool{}
	for _, char := range chars {
		found[char] = true
	}
	return found
}

var (
	delimiters = set(strings.Split("( ) [ ] { } | ∥ ⟨ ⟩ ⌊ ⌋ ⌈ ⌉ ∑ ∏ ∫ √", " ")...)
	accents    = set("ˆ", "˜", "¯", "˙", "¨", "ˇ", "˘", "´", "ˋ", "˚")
	points     = set(",", ".", ";", ":", "!", "?")
	shaftPairs = map[[2]string]bool{{"−", "→"}: true, {"=", "⇒"}: true, {"←", "−"}: true, {"⇐", "="}: true, {"−", "−"}: true, {"=", "="}: true}
	across     = set("−", "=", "→", "←", "⇒", "⇐", "↦")
	overEach   = set("√")
	// pieced are the delimiters printed of pieces of their own character, one over the other.
	pieced     = set("(", ")", "[", "]", "{", "}", "|", "∥")
	joinedPair = map[[2]string]string{{"−", "→"}: "→", {"=", "⇒"}: "⇒", {"←", "−"}: "←", {"⇐", "="}: "⇐", {"⇐", "⇒"}: "⇔", {"←", "→"}: "↔",
		{"↦", "−"}: "↦", {"↦", "→"}: "↦", {"−", "−"}: "−", {"⊂", "→"}: "↪", {"↪", "→"}: "↪", {"⇒", "⇒"}: "⇒", {"√", "|"}: "√", {"√", "√"}: "√",
		{"√", "⌜"}: "√", {"⏞", "⏞"}: "⏞",
		// The tail of an arrow that the records have no name for: the arrow may be any with a tail.
		{nameless, "→"}: nameless, {"→", "→"}: "→", {"←", "⊃"}: "↩", {"←", "↩"}: "↩", {"⌜", "√"}: "√", {"⌜", "|"}: "√", {"⌜", "⌜"}: "√"}
	// stackedPair are the signs that papers set of one relation over another.
	stackedPair = map[[2]string]string{{"<", "∼"}: "≲", {">", "∼"}: "≳", {"<", "≈"}: "⪅", {">", "≈"}: "⪆", {"≺", "∼"}: "≾", {"≻", "∼"}: "≿"}
)

const (
	brace = "⏞"
	// shaftReach is how far two signs of a shaft may be from each other where no head follows, in em.
	shaftReach = 3.0
	// thickSpace is the space TeX sets between a relation and the sign after it, in em, which is no shaft.
	thickSpace = 0.278
	// accentDepth is how far the ink of an accent reaches down from the top of its box: TeX's box of it
	// reaches down to the letters' line.
	accentDepth = 0.25
	// nameless is a glyph the records have no name for.
	nameless = "\uFFFD"
	// stackShift and stackStep are how far the lower of two stacked relations may stand to a side, and how far it stands under the
	// upper one at least, in em.
	stackShift, stackStep = 0.15, 0.2
	// dotDepth is how far under its top the dot of ≐ stands, which is at the top of its box.
	dotDepth = 0.1
	// slashed is a font whose slash and backslash the records both call a slash.
	slashed = "MnSymbolE"
)

// unnamed is whether the records have no name for a glyph: private or unassigned characters, or blanks.
func unnamed(text string) bool {
	if strings.Trim(text, " \t\r\n\f\v") == "" {
		return true
	}
	first := []rune(text)[0]
	return first == 0xFFFD || unicode.Is(unicode.Co, first) ||
		!unicode.In(first, unicode.L, unicode.M, unicode.N, unicode.P, unicode.S, unicode.Z, unicode.C)
}

// sized is a text and its size.
type sized struct {
	text string
	size float64
}

// unit is the size of a formula's letters: the largest that several of its signs have.
func unit(texts []sized) float64 {
	letters, all := 0.0, 0.0
	for _, own := range texts {
		if own.size == 0 {
			continue
		}
		all = larger(all, own.size)
		first := " "
		if parts := spell(own.text); len(parts) > 0 {
			first = parts[0]
		}
		if isLetter(first) {
			letters = larger(letters, own.size)
		}
	}
	switch {
	case letters != 0:
		return letters
	case all != 0:
		return all
	}
	return 1
}

// larger is the larger of the two, b when a is nothing yet.
func larger(a, b float64) float64 {
	if a == 0 {
		return b
	}
	return math.Max(a, b)
}

// spelled appends a sign as the ones it is spelled with: dots and primes stand beside each other in its
// box, those of ⋮ under each other and those of ⋱ down a slope, the others over each other.
func spelled(signs []*Sign, text string, values Sign) []*Sign {
	parts := spell(text)
	split := len(parts) > 1 && allAlike(parts)
	for index, char := range parts {
		sign := values
		sign.Char = char
		switch {
		case split:
			if text != "⋮" {
				part(&sign.Left, &sign.Right, index, len(parts))
			}
			if text == "⋮" || text == "⋱" {
				part(&sign.Top, &sign.Bottom, index, len(parts))
				sign.Line = sign.Bottom
			}
		case char == "." && text == "≐":
			sign.Bottom = sign.Top + float64(dotDepth*sign.Size)
			sign.Line = sign.Bottom
		}
		signs = append(signs, &sign)
	}
	return signs
}

func allAlike(parts []string) bool {
	for _, own := range parts {
		if own != parts[0] {
			return false
		}
	}
	return true
}

// part keeps one of count equal parts of a length.
func part(first, last *float64, index, count int) {
	start := *first
	step := (*last - start) / float64(count)
	*first = start + float64(float64(index)*step)
	*last = start + float64(float64(index+1)*step)
}

// joined makes one sign of the pieces that are printed as one; allowed says which may be joined at all.
func joined(signs []*Sign, allowed func(one, other *Sign) bool) []*Sign {
	found := make([]*Sign, 0, len(signs))
	for _, sign := range signs {
		char := ""
		if len(found) > 0 && (allowed == nil || allowed(found[len(found)-1], sign)) {
			char = joins(found[len(found)-1], sign)
		}
		if char == "" {
			found = append(found, sign)
			continue
		}
		join(found[len(found)-1], sign, char)
	}
	return found
}

func join(whole, sign *Sign, char string) {
	if whole.Char != "√" {
		whole.Char = char
	}
	whole.Left = math.Min(whole.Left, sign.Left)
	whole.Right = math.Max(whole.Right, sign.Right)
	whole.Top = math.Min(whole.Top, sign.Top)
	whole.Bottom = math.Max(whole.Bottom, sign.Bottom)
}

// joins is the sign two pieces next to each other are printed as, "" when they are two signs.
func joins(one, other *Sign) string {
	if one.Set == other.Set || one.Row != other.Row {
		return ""
	}
	if continued(one, other) {
		if one.Char == "⌜" {
			return "√"
		}
		return one.Char
	}
	if one.Char == other.Char && pieced[one.Char] {
		if stacked(one, other, 0.02) {
			return one.Char
		}
		return ""
	}
	if whole, ok := stackedPair[[2]string{one.Char, other.Char}]; ok && closeUnder(one, other) {
		return whole
	}
	// The page names the lower one first, as the base of the upper.
	if whole, ok := stackedPair[[2]string{other.Char, one.Char}]; ok && closeUnder(other, one) {
		return whole
	}
	whole := joinedPair[[2]string{one.Char, other.Char}]
	switch {
	case whole == "":
		return ""
	case overEach[whole]:
		if stacked(one, other, 0.7) {
			return whole
		}
		return ""
	}
	return sideBySide(one, other, whole)
}

// closeUnder is whether one sign stands close under another, in the middle of it.
func closeUnder(upper, lower *Sign) bool {
	em := math.Max(upper.Size, lower.Size)
	step := lower.middle() - upper.middle()
	return math.Abs(upper.centre()-lower.centre()) < stackShift*em && step > stackStep*em && step < em
}

// sideBySide is whole when the two stand on one line and reach each other.
func sideBySide(one, other *Sign, whole string) string {
	// The shaft of an arrow over a narrow letter lies within the arrow that ends it.
	within := shaftPairs[[2]string{one.Char, other.Char}] && one.Right <= other.Right+0.02
	if math.Abs(one.Line-other.Line) >= 0.1 || other.Left < one.Left-0.02 && !within {
		return ""
	}
	// The bar of ↦ has no width of its own.
	if one.Char == "↦" {
		if other.Left < math.Max(one.Right, one.Left+0.1) {
			return whole
		}
		return ""
	}
	if whole == brace || other.Left < one.Right-0.02 {
		return whole
	}
	return ""
}

// continued is whether a glyph goes on exactly where the one before it ends, in the same column of the same
// font: the pieces of a tall delimiter, whatever the records call them.
func continued(one, other *Sign) bool {
	return sameStyle(one, other) && math.Abs(one.Left-other.Left) < 0.005 && math.Abs(one.Right-other.Right) < 0.005 &&
		math.Abs(one.Bottom-other.Top) < 0.02 && (one.delimiter() || one.Char == "⌜" || other.Char == nameless)
}

// sameStyle is whether the two have one font in print, or one record on the page.
func sameStyle(one, other *Sign) bool {
	if one.Drawn != nil && other.Drawn != nil {
		return *one.Drawn == *other.Drawn
	}
	return one.Font == other.Font
}

// stacked is whether a piece goes on above or below the ones before it.
func stacked(one, other *Sign, aside float64) bool {
	return math.Abs(one.Left-other.Left) <= aside && math.Abs(other.Top-one.Top) > 0.1 && other.Top >= one.Top-other.height()-0.1 &&
		other.Top <= one.Bottom+0.1 && (other.Bottom > one.Bottom+0.1 || other.Top < one.Top-0.1)
}

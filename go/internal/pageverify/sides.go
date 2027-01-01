package pageverify

import (
	"math"
	"regexp"
	"slices"
	"strings"
)

var monoFamily = regexp.MustCompile(`(?i)mono|typewriter|courier`)

// The two sides made of signs (signs.rb: printed and drawn).

// printedSigns are the signs of the printed glyphs of one formula.
func printedSigns(glyphs []PrintedGlyph) []*Sign {
	em := printedUnit(glyphs)
	glyphs = oneEnded(glyphs)
	var signs []*Sign
	for index, glyph := range glyphs {
		text := glyph.Text
		if text == "⃖" {
			text = arrowPiece(glyphs, index)
		}
		if unnamed(text) || text == "/" && strings.Contains(glyph.Font, slashed) {
			text = nameless
		}
		alphabet := alphabetOf(text)
		if alphabet&^Italic == 0 {
			alphabet |= alphabetOfFont(glyph.Font)
		}
		signs = spelled(signs, text, Sign{Alphabet: alphabet, Left: glyph.Left / em, Right: glyph.Right / em, Top: glyph.Top / em,
			Bottom: glyph.Bottom / em, Line: glyph.Line / em, Size: glyph.Size / em, Set: index, Row: glyph.Page, Font: glyph.Font, Behind: glyph.Drawn, Squeezed: glyph.Squeezed})
	}
	shafts(signs)
	for _, sign := range signs {
		if sign.accent() {
			sign.Bottom = math.Min(sign.Bottom, sign.Top+float64(accentDepth*sign.Size))
		}
	}
	return joined(barred(once(signs)), nil)
}

func printedUnit(glyphs []PrintedGlyph) float64 {
	texts := make([]sized, len(glyphs))
	for index, glyph := range glyphs {
		texts[index] = sized{glyph.Text, glyph.Size}
	}
	return unit(texts)
}

// again is how far apart, in em, the copies of a sign made bold by printing it again are at most.
const again = 0.08

// near3 is whether the left, the top and the bottom of two copies of a sign are all that close.
func near3(left, top, bottom float64) bool {
	return math.Abs(left) < again && math.Abs(top) < again && math.Abs(bottom) < again
}

// once reads what \pmb prints several times, each a little aside of the first: the sign is seen once, and bold.
func once(signs []*Sign) []*Sign {
	type own struct {
		char string
		row  int
	}
	seen := map[own][]*Sign{}
	kept := signs[:0]
	for _, sign := range signs {
		at := own{sign.Char, sign.Row}
		first := slices.IndexFunc(seen[at], func(other *Sign) bool {
			return other.Set != sign.Set && near3(other.Left-sign.Left, other.Top-sign.Top, other.Bottom-sign.Bottom)
		})
		if first >= 0 {
			seen[at][first].Alphabet |= Bold
			continue
		}
		seen[at] = append(seen[at], sign)
		kept = append(kept, sign)
	}
	return kept
}

// barred reads the macron TeX prints through the stem of an h as ℏ, and the short stroke that MnSymbol sets there as an accent.
func barred(signs []*Sign) []*Sign {
	for index := 0; index+1 < len(signs); index++ {
		bar, letter := signs[index], signs[index+1]
		through := bar.Char == "\u0335" || bar.Char == "¯" && bar.Top > letter.Top+float64(0.05*letter.Size)
		if !through || letter.Char != "h" || bar.Left >= letter.Right || bar.Right <= letter.Left {
			continue
		}
		letter.Char = "ℏ"
		bar.Char = ""
	}
	kept := signs[:0]
	for _, sign := range signs {
		if sign.Char != "" {
			kept = append(kept, sign)
		}
	}
	return kept
}

// shafts reaches the shaft of a long arrow to its head: it is as long as the leaders TeX fills it with,
// which the records do not list.
func shafts(signs []*Sign) {
	for index := 0; index+1 < len(signs); index++ {
		one, other := signs[index], signs[index+1]
		gap := other.Left - one.Right
		if !shaftPairs[[2]string{one.Char, other.Char}] || !sameStyle(one, other) || one.Line != other.Line || other.Behind || !shaftGap(gap, one.Char != other.Char) {
			continue
		}
		one.Right = other.Left + 0.05
	}
}

// shaftGap is whether the space after a shaft is one its leaders fill: the space TeX sets between a relation
// and the sign after it is none. An arrow with a head is as long as its labels (papers4/0942).
func shaftGap(gap float64, headed bool) bool {
	return gap >= 0 && (headed || gap <= shaftReach) && math.Abs(gap-thickSpace) > 0.02
}

// arrowPiece is the arrow a shaft is a piece of, which the records name like the arrow to the left: the one
// whose head follows it.
func arrowPiece(glyphs []PrintedGlyph, index int) string {
	for index+1 < len(glyphs) && glyphs[index].Text == "⃖" && glyphs[index+1].Left < glyphs[index].Right {
		index++
	}
	if glyphs[index].Text == "⃗" {
		return "⃗"
	}
	return "⃖"
}

// drawnSigns are the signs of the records of drawn_formulas.js.
func drawnSigns(rows []DrawnSign) []*Sign {
	em := drawnUnit(rows)
	var signs []*Sign
	for index := range rows {
		row := &rows[index]
		alphabet := alphabetOf(row.Text)
		if row.Bold {
			alphabet |= Bold
		}
		if row.Caps {
			alphabet |= Caps
		}
		if row.Slanted {
			alphabet |= Italic
		}
		if monoFamily.MatchString(row.Family) {
			alphabet |= Mono
		}
		signs = spelled(signs, row.Text, Sign{Alphabet: alphabet, Left: row.Left / em, Right: row.Right / em, Top: row.Top / em,
			Bottom: row.Bottom / em, Line: row.Line / em, Size: row.Size / em, Start: row.Start / em, End: row.End / em, Set: index, Label: row.Label, Drawn: row})
	}
	return joined(signs, func(one, other *Sign) bool {
		_, relation := stackedPair[[2]string{one.Char, other.Char}]
		if !relation {
			_, relation = stackedPair[[2]string{other.Char, one.Char}]
		}
		return relation || across[one.Char] && across[other.Char]
	})
}

func drawnUnit(rows []DrawnSign) float64 {
	texts := make([]sized, len(rows))
	for index, row := range rows {
		texts[index] = sized{row.Text, row.Size}
	}
	return unit(texts)
}

package pageverify

import (
	"math"
	"slices"
)

// The lines of a printed page that stand close to a formula and are none of its own: those of a drawing whose
// label it is, and the line under words above it (strays.rb).

const (
	// ticksMeet is how far apart the ends of two lines that meet are at most, in bp.
	ticksMeet = 0.6
	// A line that reaches further than the signs on both sides by more than this, in bp, is no line over them or
	// under them.
	lineBeyond = 2.0
	// aSpace is wider than a word space, and evenly the most by which two of them differ, in bp.
	aSpace, evenly = 4.0, 0.1
	// The baselines of a formula of one row are at most this far apart, in bp.
	oneRow = 8.0
	// How far the line under words may be from three of its thicknesses below them, in bp.
	underWords = 0.6
	// A graphic is wider and higher than this, in bp.
	leastGraphic = 12.0
)

// stray is whether a line is none of the formula's it would be given to. signs are those of the formula, lines
// those of the page, loose its glyphs that are in no formula. Only a line wholly above or below the signs is.
func stray(line PageRule, signs []glyph, lines []PageRule, loose []glyph) bool {
	top, bottom := math.Inf(1), math.Inf(-1)
	for _, sign := range signs {
		top, bottom = math.Min(top, sign.Top), math.Max(bottom, sign.Bottom)
	}
	above := line.Bottom <= top
	if !above && line.Top < bottom {
		return false
	}
	return line.Bottom-line.Top > line.Right-line.Left || bracket(line, above, lines) ||
		reachesBeyond(line, signs, above) && oneRowOf(signs) || underTheWords(line, loose) && !fits(signs, line)
}

// bracket is whether a line has a tick at each end that leads away from the signs.
func bracket(line PageRule, above bool, lines []PageRule) bool {
	tickAt := func(x float64) bool {
		return slices.ContainsFunc(lines, func(tick PageRule) bool {
			middle := (tick.Left + tick.Right) / 2
			if tick.Bottom-tick.Top <= tick.Right-tick.Left || middle < x-ticksMeet || middle > x+ticksMeet {
				return false
			}
			if above {
				return math.Abs(tick.Bottom-line.Top) < ticksMeet
			}
			return math.Abs(tick.Top-line.Bottom) < ticksMeet
		})
	}
	return tickAt(line.Left) && tickAt(line.Right)
}

// outsideGraphics are the lines of a page that no graphic draws: a label may be set over one.
func outsideGraphics(rules []PageRule, graphics [][4]float64) []PageRule {
	return slices.DeleteFunc(slices.Clone(rules), func(rule PageRule) bool {
		return slices.ContainsFunc(graphics, func(own [4]float64) bool {
			left, top, right, bottom := own[0]/spPerBP, own[1]/spPerBP, own[2]/spPerBP, own[3]/spPerBP
			return right-left > leastGraphic && bottom-top > leastGraphic && rule.Left >= left && rule.Right <= right && rule.Top >= top && rule.Bottom <= bottom
		})
	})
}

// reachesBeyond is not said of a line over a sign with an equal space on both sides, \overline{~\cdot~} (papers5/1304).
func reachesBeyond(line PageRule, signs []glyph, above bool) bool {
	left, right := math.Inf(1), math.Inf(-1)
	for _, sign := range signs {
		left, right = math.Min(left, sign.Left), math.Max(right, sign.Right)
	}
	before, after := left-line.Left, line.Right-right
	return before > lineBeyond && after > lineBeyond && (!above || math.Abs(before-after) > evenly || after > aSpace)
}

func oneRowOf(signs []glyph) bool {
	first, last := math.Inf(1), math.Inf(-1)
	for _, sign := range signs {
		first, last = math.Min(first, sign.Line), math.Max(last, sign.Line)
	}
	return last-first < oneRow
}

// underTheWords is whether a line is under words as TeX sets one there.
func underTheWords(line PageRule, loose []glyph) bool {
	var words []glyph
	lowest := math.Inf(-1)
	for _, one := range loose {
		if one.Line >= line.Top-oneRow && one.Line <= line.Top && one.Left < line.Right && one.Right > line.Left {
			words, lowest = append(words, one), math.Max(lowest, one.Bottom)
		}
	}
	return len(words) > 0 && fits(words, line) && math.Abs(line.Top-lowest-float64(3*(line.Bottom-line.Top))) < underWords
}

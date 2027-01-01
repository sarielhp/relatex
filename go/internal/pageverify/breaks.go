package pageverify

import "math"

// Where a formula of a paragraph goes on in the next line of print: the page breaks its lines elsewhere
// (breaks.rb).

const (
	// lowerLine: the next line is at least this much lower, in em.
	lowerLine = 0.9
	// nextColumn: the next column goes on this much higher.
	nextColumn = 12.0
	// overLine is how far the next line may reach up over this one, in em.
	overLine = 0.35
	// A small sign may be a limit under the last one, or the numerator of a fraction: it is far to the left
	// when it begins a line, and may be less lower.
	smallLeft  = 4.0
	smallLower = 0.5
	// textSize: a sign larger than this, in em, is no script.
	textSize = 0.9
)

// breaksAt is the places in signs, in print's order, of those that begin a line: all from there on stand below
// the line of the last one before, and no line of a fraction lies between.
func breaksAt(signs []*Sign, lines []Line) map[int]bool {
	highest := make([]float64, len(signs))
	top := math.Inf(1)
	for index := len(signs) - 1; index >= 0; index-- {
		top = math.Min(top, signs[index].Top)
		highest[index] = top
	}
	found := map[int]bool{}
	var full *Sign
	for index := 1; index < len(signs); index++ {
		last, sign := signs[index-1], signs[index]
		if last.Size > textSize {
			full = last
		}
		if last.Row != sign.Row || last.stand()-sign.stand() > nextColumn || nextLine(last, full, sign, highest[index], lines) {
			found[index] = true
		}
	}
	return found
}

// nextLine: full is the last sign of the text's size before, nil for none.
func nextLine(last, full, sign *Sign, highest float64, lines []Line) bool {
	if highest <= last.Line-overLine || !beginsLine(last, sign) && !afterScript(last, full, sign) {
		return false
	}
	for _, line := range lines {
		if parts(line, last, sign) {
			return false
		}
	}
	return true
}

// afterScript: the line ended with a lower index, which stands nearer to the next line than its letter does.
func afterScript(last, full, sign *Sign) bool {
	return full != nil && last.Size <= textSize && sign.Size > textSize && last.Left-sign.Left > smallLeft && sign.stand()-full.stand() > lowerLine
}

func beginsLine(last, sign *Sign) bool {
	left, lower := smallLeft, smallLower
	if sign.Size > textSize {
		left, lower = 0, lowerLine
	}
	return last.Left-sign.Left > left && sign.stand()-last.stand() > lower
}

// parts is whether a line parts the two, as that of a fraction does.
func parts(line Line, last, sign *Sign) bool {
	if line.Row != sign.Row || line.Top <= last.middle() || line.Bottom >= sign.middle() {
		return false
	}
	for _, own := range []*Sign{last, sign} {
		if own.centre() < line.Left || own.centre() > line.Right {
			return false
		}
	}
	return true
}

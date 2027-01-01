package pageverify

import (
	"cmp"
	"math"
	"slices"
)

// The room between a frame and the formula in it (frame_rooms.rb): TeX leaves \fboxsep on all sides. A frame that
// lies on its signs cuts through their accents.

// The least side of the room, in em, is this much smaller or larger than in print: more than three pixels.
const roomDiffers = 0.2

// roomFindings: printed and drawn are the lines of both sides, seen as whole lines.
func roomFindings(printed, drawn []Line, pairs []pair) []fault {
	if len(pairs) == 0 {
		return nil
	}
	own, ok := frameRoom(printed, sideOf(pairs, 0))
	shown, seen := frameRoom(drawn, sideOf(pairs, 1))
	if !ok || !seen || math.Abs(own-shown) <= roomDiffers {
		return nil
	}
	return []fault{{kind: "line", text: "a frame is printed " + number(round(own, 2)) + " em around its signs, on the page " + atLeastZero(shown) + " em"}}
}

// atLeastZero writes a distance that is no less than zero, zero as a whole number.
func atLeastZero(value float64) string {
	if value < 0 {
		return "0"
	}
	return number(round(value, 2))
}

// frameRoom is the least distance between a frame and the signs in it, the outermost two upright lines being its
// sides; false without one.
func frameRoom(lines []Line, signs []*Sign) (float64, bool) {
	var upright, across []Line
	for _, line := range lines {
		if line.across() {
			across = append(across, line)
		} else {
			upright = append(upright, line)
		}
	}
	if len(upright) == 0 {
		return 0, false
	}
	byLeft := func(a, b Line) int { return cmp.Compare(a.Left, b.Left) }
	first, last := slices.MinFunc(upright, byLeft), slices.MaxFunc(upright, byLeft)
	var within []*Sign
	for _, sign := range signs {
		if sign.Row == first.Row && sign.centre() >= first.Left && sign.centre() <= last.Right {
			within = append(within, sign)
		}
	}
	if first.Row != last.Row || len(within) == 0 {
		return 0, false
	}
	return leastRoom(first, last, across, within)
}

func leastRoom(first, last Line, across []Line, within []*Sign) (float64, bool) {
	left, right, top, bottom := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
	for _, sign := range within {
		left, right = min(left, sign.Left), max(right, sign.Right)
		top, bottom = min(top, sign.Top), max(bottom, sign.Bottom)
	}
	over, under := math.Inf(1), math.Inf(1)
	for _, line := range across {
		if gap := top - line.Bottom; gap > -roomDiffers {
			over = min(over, gap)
		}
		if gap := line.Top - bottom; gap > -roomDiffers {
			under = min(under, gap)
		}
	}
	least := min(left-first.Right, last.Left-right, over, under)
	return least, !math.IsInf(over, 1) && !math.IsInf(under, 1) && least > -roomDiffers
}

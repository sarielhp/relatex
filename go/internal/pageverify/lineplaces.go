package pageverify

import "math"

// standsThere is whether a line over a sign of one side has a counterpart over the same sign on the other, whatever else each of them stands beside. Pieces
// on one level are one line only by chance: the bar over the r of c_{\bar r} ends where the line of the next fraction begins (papers2/0511), and
// a bar in the middle of the group (·) is as near to the bracket as to the dot (papers3/0602). Of two lines over each other neither may be lost.
func standsThere(line Line, beside besides, side int, own, others []Line, pairs []pair) bool {
	const across, above, longer = 0.15, 0.3, 0.3
	if !line.across() {
		return false
	}
	for _, index := range beside {
		here, there := pairs[index/2][side], pairs[index/2][1-side]
		count := func(lines []Line, sign *Sign) int {
			found := 0
			for _, one := range lines {
				if one.across() && one.Row == sign.Row && math.Abs(one.x()-sign.centre()-(line.x()-here.centre())) <= across &&
					math.Abs(one.y()-sign.Top-(line.y()-here.Top)) <= above && math.Abs(one.length()-line.length()) <= longer {
					found++
				}
			}
			return found
		}
		if same := count(others, there); same > 0 && same >= count(own, here) {
			return true
		}
	}
	return false
}

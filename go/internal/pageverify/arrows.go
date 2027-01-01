package pageverify

import (
	"math"
	"slices"
	"strings"
)

// A long arrow that print paints of a shaft and a head in one stroke, and the page as two signs with a gap:
// nothing is added, the arrow is in pieces (shafts.rb).

const (
	// The printed arrow is at least so much longer than the head the page has for it.
	longerArrow = 1.2
	// A shaft of the arrow is at most this far from its head, in em; a minus before an arrow stands further away.
	shaftToHead = 0.3
)

// arrowPieces gives the findings, and the added signs that are no shaft.
func arrowPieces(added []*Sign, pairs []pair) (found []fault, others []*Sign) {
	var heads []pair
	for _, own := range pairs {
		if across[own[0].Char] && own[0].width() > longerArrow*own[1].width() {
			heads = append(heads, own)
		}
	}
	for _, sign := range added {
		at := slices.IndexFunc(heads, func(head pair) bool { return shaftOf(sign, head[1]) })
		if at < 0 {
			others = append(others, sign)
			continue
		}
		// Two signs in print without a head are the two of the page (Γ^{--}, papers5/1407), read as one shaft.
		if char := heads[at][0].Char; char == "−" || char == "=" {
			continue
		}
		two := []*Sign{sign, heads[at][1]}
		if two[1].Left < two[0].Left {
			two[0], two[1] = two[1], two[0]
		}
		found = append(found, fault{kind: "arrow", text: "a long arrow is printed, on the page it is in two pieces, «" +
			strings.Join(chars(two), " ") + "»"})
	}
	return found, others
}

func shaftOf(sign, head *Sign) bool {
	if sign.Row != head.Row || max(sign.Set-head.Set, head.Set-sign.Set) != 1 || math.Abs(sign.middle()-head.middle()) >= shaftToHead {
		return false
	}
	first, last := sign, head
	if last.Left < first.Left {
		first, last = last, first
	}
	return shaftPairs[[2]string{first.Char, last.Char}] && last.Left-first.Right < shaftToHead
}

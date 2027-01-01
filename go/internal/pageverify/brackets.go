package pageverify

import (
	"math"
	"slices"
)

// sameColumn is how far apart, in bp, the pieces of one bracket stand across the page at most.
const sameColumn = 0.1

// corner is one side of a tall bracket: its upper, middle and lower piece, and what is printed without the upper or
// without the lower one.
type corner struct{ upper, middle, lower, floor, ceiling string }

var corners = [...]corner{{"⎡", "⎢", "⎣", "⌊", "⌈"}, {"⎤", "⎥", "⎦", "⌋", "⌉"}}

func (c corner) has(text string) bool { return text == c.upper || text == c.middle || text == c.lower }

// oneEnded names the pieces of tall floors and ceilings, which are those of a bracket but for one end.
func oneEnded(glyphs []PrintedGlyph) []PrintedGlyph {
	named := slices.Clone(glyphs)
	for _, side := range corners {
		start := 0
		for start < len(named) {
			end := start
			for end < len(named) && side.has(named[end].Text) && math.Abs(named[end].Left-named[start].Left) < sameColumn {
				end++
			}
			if name := side.whole(named[start:end]); name != "" {
				for at := start; at < end; at++ {
					named[at].Text = name
				}
			}
			start = max(end, start+1)
		}
	}
	return named
}

// whole is the floor or the ceiling the pieces make, "" when they make a bracket.
func (c corner) whole(glyphs []PrintedGlyph) string {
	found := func(text string) bool {
		return slices.ContainsFunc(glyphs, func(one PrintedGlyph) bool { return one.Text == text })
	}
	switch {
	case !found(c.middle) || found(c.upper) == found(c.lower):
		return ""
	case found(c.upper):
		return c.ceiling
	}
	return c.floor
}

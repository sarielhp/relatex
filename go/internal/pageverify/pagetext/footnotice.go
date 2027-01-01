package pagetext

// A notice at the foot of a column (the copyright of an AAAI paper) is printed inside the paragraph that goes on in the
// next column. The page tells the paragraph as a whole and the notice behind it (papers6/0885).

// atFoot is whether a group of words out of order is such a notice: the words printed around it are of one paragraph of
// the page, it stands behind that one there, and in print below the words before it, with those after it in another
// column or on another page.
func (c *comparison) atFoot(printed, page run) bool {
	before, after := c.pairedNear(printed[0], -1), c.pairedNear(printed[len(printed)-1], 1)
	if before < 0 || after < 0 || page[0] == 0 {
		return false
	}
	around := c.blockAt(c.pairs[before])
	if around != c.blockAt(c.pairs[after]) || around != c.blockAt(page[0]-1) || around == c.blockAt(page[0]) {
		return false
	}
	notice, above, next := c.wordAt(printed[0]), c.wordAt(before), c.wordAt(after)
	if above.Page != notice.Page || above.Y >= notice.Y {
		return false
	}
	return next.Page > notice.Page || next.Page == notice.Page && next.X > notice.X && next.Y < notice.Y
}

// pairedNear is the nearest printed atom before or after one that the page has too, -1 for none near.
func (c *comparison) pairedNear(at, step int) int {
	for range nearSign {
		if at += step; at < 0 || at >= len(c.pairs) {
			return -1
		}
		if c.pairs[at] >= 0 {
			return at
		}
	}
	return -1
}

func (c *comparison) blockAt(at int) int { return c.shown[c.page[at].word].Block }

func (c *comparison) wordAt(at int) PrintedWord { return c.printed[c.print[at].word] }

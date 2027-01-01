package reading

// A notice that a class puts at the foot of the page by itself (\insert\footins of AAAI's \maketitle: the copyright)
// ships between two pieces of the paragraph that the page or column breaks. It is no part of that paragraph, which goes
// on behind it (papers6/0885): it reads as a line of its own, and stands behind the paragraph.

// besideText finds the paragraphs that stand beside the text: each ships as a whole inside another paragraph and was
// built before a paragraph that the text had finished when that one began, so it is no box inside it. And its context is
// older than that paragraph's: the body of a tcolorbox is built before its title too, in a newer one (papers5/1187).
func (e *Evidence) besideText() map[any]bool {
	beside := map[any]bool{}
	if e.input == nil {
		return beside
	}
	rows := e.input.FlowOccurrences
	last := map[any]int{}
	for at, row := range rows {
		last[row.Owner] = at
	}
	begun := map[any]bool{}
	var open []*brokenParagraph
	var newest *FlowCandidate // the paragraph built last, of those finished
	for at, row := range rows {
		for len(open) > 0 && last[open[len(open)-1].owner.Owner] < at {
			open = open[:len(open)-1]
		}
		owner, found := e.owners.Get(row.Owner)
		if !found || owner.Group != "paragraph" || !owner.HasSeq {
			continue
		}
		if !begun[row.Owner] {
			begun[row.Owner] = true
			if len(open) > 0 && open[len(open)-1].builtAfter(owner) && last[row.Owner] < last[open[len(open)-1].owner.Owner] {
				beside[row.Owner] = true
			}
			if last[row.Owner] > at {
				open = append(open, &brokenParagraph{owner: owner, before: newest})
			}
		}
		if last[row.Owner] == at && !beside[row.Owner] && (newest == nil || less(newest.Seq, owner.Seq)) {
			newest = owner
		}
	}
	return beside
}

// brokenParagraph is a paragraph with more to ship, and the newest one the text had finished before.
type brokenParagraph struct {
	owner, before *FlowCandidate
}

// builtAfter: a paragraph of the text, in a newer context than owner's, was built between owner and this one.
func (p *brokenParagraph) builtAfter(owner *FlowCandidate) bool {
	return p.before != nil && asInt(owner.Entity) < asInt(p.before.Entity) &&
		less(owner.Seq, p.before.Seq) && less(p.before.Seq, p.owner.Seq)
}

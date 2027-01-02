package reading

import (
	"regexp"
	"slices"
)

// pageAnchorBlocks: a label on a user counter that only \pageref uses (the HoTT book's \symlabel,
// \refstepcounter{symindex}\label{..}, for its index of symbols, books/0007) marks a place in the
// text, not a numbered element: nothing prints its number, and every use prints the page. It names
// the paragraph it runs in: the first paragraph of its context recorded after it (a paragraph's
// candidate is recorded when the paragraph ends, and a label set between paragraphs belongs to the
// one that follows it). The page references then verify the target: each use must print a page the
// paragraph is set on (resolvePageReference).
func (e *Evidence) pageAnchorBlocks(label *LabelRecord) []*Block {
	if !customCounterLabel(label) || !e.pageAnchorCounter(label) {
		return []*Block{}
	}
	return e.followingParagraphBlocks(label)
}

// followingParagraphBlocks: the block of the paragraph a label stands in, the first paragraph of its context recorded
// after it (a paragraph's candidate is recorded when the paragraph ends, so a display that splits a context's text
// leaves the label with the part that follows it).
func (e *Evidence) followingParagraphBlocks(label *LabelRecord) []*Block {
	for _, row := range e.input.FlowCandidates {
		if row.Group == "paragraph" && equalValues(row.Entity, label.Entity) && !less(row.Seq, label.Seq) {
			return one(e.blocksWhere(func(block *Block) bool { return equalValues(block.Owner, row.Owner) }))
		}
	}
	return []*Block{}
}

// countedParagraphBlocks: a label on a counter of the author's own whose number opens the paragraph it stands in, alone or behind
// one word (\refstepcounter{part}\textbf{\Alph{part}. }\label{..}, "B. Here are ...", "Exercise 3. Show ..."): the paragraph. It was
// named by nothing, and a reference to it printed its letter without a link (books/0014).
func (e *Evidence) countedParagraphBlocks(label *LabelRecord) []*Block {
	if label.Counter == "" || standardCounters[label.Counter] || label.Number == "" {
		return nil
	}
	opening := regexp.MustCompile(`\A\s*(?:\pL+\s+)?` + regexp.QuoteMeta(label.Number) + `[.)]?(?:\s|\z)`)
	return slices.DeleteFunc(e.followingParagraphBlocks(label), func(block *Block) bool { return !opening.MatchString(leadingText(block)) })
}

// documentEndBlocks: a label used only by \pageref that no paragraph follows (jmlr's `\label{jmlrend}\null` at the end
// of the document) marks the last page: it names the document's last block, not the heading whose context it runs in.
func (e *Evidence) documentEndBlocks(label *LabelRecord) []*Block {
	used, pages := e.pageUses(map[any]bool{label.Name: true})
	follows := slices.ContainsFunc(e.input.FlowCandidates, func(row *FlowCandidate) bool {
		return row.Group == "paragraph" && less(label.Seq, row.Seq)
	})
	if !used || !pages || follows || len(e.blocks) == 0 {
		return []*Block{}
	}
	return e.blocks[len(e.blocks)-1:]
}

// pageAnchorCounter: the label's uses are all \pageref, at least one; or it has none (two \symlabel of
// books/0007 nothing uses) and the other labels of its counter are used only by \pageref, at least once:
// the counter marks places, none of its labels is a numbered element.
func (e *Evidence) pageAnchorCounter(label *LabelRecord) bool {
	if used, pages := e.pageUses(map[any]bool{label.Name: true}); used {
		return pages
	}
	names := map[any]bool{}
	for _, row := range e.input.Labels {
		if row.Counter == label.Counter {
			names[row.Name] = true
		}
	}
	used, pages := e.pageUses(names)
	return used && pages
}

// pageUses: whether some reference record targets one of the labels, and whether every one such is a
// \pageref (the collector's reference records by their \@setref selector).
func (e *Evidence) pageUses(names map[any]bool) (used, pages bool) {
	pages = true
	for _, row := range e.input.References {
		if !names[row.Target] {
			continue
		}
		used = true
		if row.Selector != pageSelector {
			pages = false
		}
	}
	return used, pages
}

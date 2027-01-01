package reading

import (
	"regexp"
	"slices"
	"strings"
)

// closingMarks end what stands before them: no line of its own begins with one.
const closingMarks = ".,;:!?)]}”’"

// endsFormulaBox: the owner is the box of a line that begins with a formula (\centerline{$a = b$.}). The formula has a flow of its own and is read
// before the box, whose first text is what stands behind it: with a space or a mark that ends the sentence it is the formula's line, not the
// next (papers3/0790). So it is behind a raised mark, with a space or without (\centerline{$^2$Physics Division}). The box of the equation's number stands behind a formula too (fleqn), and is no part of its line (papers/1237).
func (e *Evidence) endsFormulaBox(last *Block, previousID any, owner *FlowCandidate) bool {
	if last == nil || last.Type == "display_math" || !lineBox(owner) || len(owner.Items) == 0 || owner.leadingLabel != nil {
		return false
	}
	previous, ok := e.owners.Get(previousID)
	if !ok || previous.Group != "math" || !equalValues(previous.Entity, owner.Entity) || !equalValues(last.Entity, e.floatOf(e.labelOwner(owner).Entity)) {
		return false
	}
	if _, read := e.mathSpace[ruleKey{previous.Owner, int64(1)}]; !read {
		return false
	}
	if final := lastSpan(last); final == nil || final.Type != "math" {
		return false
	}
	first := owner.Items[0]
	return first.Type == "text" && !slices.ContainsFunc(owner.Items, func(item *FlowItem) bool { return item.Tag }) && e.activeSlot == 1 &&
		(first.Space != "" || strings.IndexAny(first.Text, closingMarks) == 0 || e.raisedMark(previous))
}

// opensNextLine: the formula stands in the line set after the finished box, not in the box. TeX sets what a box holds
// before the box, so a formula with a later number than the finished box is none of its own; the next box, the one that
// reads the formula again, is a line of the same place ("Greece" and below it "$^2$ Theoretical Physics", papers4/0942).
func (e *Evidence) opensNextLine(finished, formula *FlowCandidate) bool {
	line, ok := finished.Owner.(int64)
	number, known := formula.Owner.(int64)
	if !ok || !known || number < line {
		return false
	}
	for next := number + 1; ; next++ {
		owner, found := e.owners.Get(next)
		if !found {
			return false
		}
		if owner.Group != "math" {
			return lineBox(owner) && equalValues(owner.Entity, formula.Entity)
		}
	}
}

// raisedMark: the formula is a mark raised beside nothing ("$^2$"), which stands before a text and is no line of its own.
func (e *Evidence) raisedMark(formula *FlowCandidate) bool {
	for _, item := range formula.Items {
		if !raisedAlone.MatchString(e.payload(item.Formula)) {
			return false
		}
	}
	return len(formula.Items) > 0
}

var raisedAlone = regexp.MustCompile(`^<math[^>]*><msup><mrow/>`)

package notes

import (
	"slices"

	"github.com/sarielhp/relatex/internal/evidence"
)

// returnTitleMarks gives a title mark to the title note that prints it. In \maketitle the collector pairs a body whose
// number no mark has with the oldest mark still free, since a mark and its body may spell one symbol differently. A
// body that has no mark at all (A&A's \offprints, \footnotetext[0]) then takes the mark of the \thanks set after it:
// the title's star led to "Send offprint requests to" and the note printed with the star had no call (papers/0015,
// 0136). A mark moves only when its body prints another text and exactly one title body set after it prints the mark's.
func (n *Notes) returnTitleMarks() {
	kept, gained := map[int64][]int64{}, map[int64][]int64{}
	n.bodies.Each(func(id int64, body BodyRec) {
		for _, mark := range body.Marks {
			if printer, found := n.titlePrinter(body, mark); found {
				gained[printer] = append(gained[printer], mark)
			} else {
				kept[id] = append(kept[id], mark)
			}
		}
	})
	if len(gained) == 0 {
		return
	}
	for _, id := range n.bodies.Keys() {
		body, _ := n.bodies.Get(id)
		body.Marks = slices.Concat(kept[id], gained[id])
		slices.Sort(body.Marks)
		n.bodies.Set(id, body)
	}
}

// titlePrinter is the one title body that prints the mark's text when the title body the mark is recorded for prints
// another text or none.
func (n *Notes) titlePrinter(recorded BodyRec, id int64) (int64, bool) {
	mark, known := n.marks.Get(id)
	if !known || !recorded.Title || recorded.Printed == nil || mark.Printed == nil {
		return 0, false
	}
	text := mark.Printed.Text
	if text == "" || samePrint(recorded, text) {
		return 0, false
	}
	var printers []BodyRec
	n.bodies.Each(func(_ int64, body BodyRec) {
		if body.Title && samePrint(body, text) {
			printers = append(printers, body)
		}
	})
	if len(printers) != 1 || printers[0].Seq <= mark.Seq {
		return 0, false
	}
	return printers[0].Note, true
}

// samePrint says that the body prints the text as its mark, an asterisk in any of its forms being one mark.
func samePrint(body BodyRec, text string) bool {
	return body.Printed != nil && evidence.SameMark(stripSpace(body.Printed.Text), &text)
}

// titleTwin is the note that printed the text of a call whose own body never reached the page. A class that sets its title twice, once in a
// box it throws away, leaves the text of the \thanks to the first pass and prints the mark of the second (ijcai24, papers6/1315): the mark
// led to an empty note, and the note with the text had no call. It is the one title body with the call's mark of which no mark was printed.
func (n *Notes) titleTwin(empty *view, mark MarkRec) *view {
	if !empty.body.Title || mark.Printed == nil || mark.Printed.Text == "" {
		return nil
	}
	var twins []*view
	n.views.Each(func(_ int64, v *view) {
		if v.body.Title && len(v.blocks) > 0 && samePrint(v.body, mark.Printed.Text) &&
			!slices.ContainsFunc(v.body.Marks, func(id int64) bool { return n.printedMarks[id] }) {
			twins = append(twins, v)
		}
	})
	if len(twins) != 1 || len(twins[0].callsites) > 0 {
		return nil
	}
	return twins[0]
}

// bodyTwin is the note that an author sets by hand for a call whose own text TeX does not print: LaTeX drops the text of a \footnote in
// a table, whose mark stays, and a \footnotetext behind the table prints it (papers6/1419). It is the next body after the call's with its
// mark, and made without one.
func (n *Notes) bodyTwin(empty *view, mark MarkRec) *view {
	if empty.body.Title || mark.Printed == nil || mark.Printed.Text == "" {
		return nil
	}
	var next *view
	n.views.Each(func(_ int64, v *view) {
		if v.body.Seq > empty.body.Seq && samePrint(v.body, mark.Printed.Text) && (next == nil || v.body.Seq < next.body.Seq) {
			next = v
		}
	})
	if next == nil || next.body.Title || len(next.body.Marks) > 0 || len(next.blocks) == 0 {
		return nil
	}
	return next
}

// marksPrinted is the set of the marks the blocks print.
func marksPrinted(blocks []*Block) map[int64]bool {
	marks := map[int64]bool{}
	for _, block := range blocks {
		for _, span := range block.Content {
			if span.Type == "note_reference" && span.HasMark {
				marks[span.Mark] = true
			}
		}
	}
	return marks
}

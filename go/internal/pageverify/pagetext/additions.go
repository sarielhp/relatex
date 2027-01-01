package pagetext

import "slices"

// What the page shows that no print shows, on purpose (additions.rb): each a part of the page by name
// (drawn_text.js), with its decision. Nothing else may be added.
//
//	skip           the link that skips to the main content (decision 109)
//	pagelinks      the links between the files of the export above the page (decision 081)
//	contents       the table of contents made from the headings (decision 081)
//	backlinks      the links from a note or a bibliography entry back to the text (decision 109)
//	theme          the button of the dark and light theme (decision 109)
//	described      the long description of a figure, opened on demand (decision 110): not compared at all (Compare)
//	mathreference  the link after a formula that prints a reference (decision 210)
//	headername     the spoken name of a table head, clipped in its cell (decision 196 item 11)
//	pagetotal      the statement of how many pages the printed document has (decision 037)
//	linkname       the name of a link for a screen reader, clipped beside it (WCAG 2.5.3)
//	formulamark    the mark of a note after a formula: not an addition, it is printed with the formula
//	number, qed    not additions either: matched when the print has them as words

var additions = []string{"skip", "pagelinks", "contents", "backlinks", "theme", "mathreference", "headername",
	"pagetotal", "linkname", "formulamark", "number", "qed"}

// beside is whether no printed word may take the word while others are free: a display's number and the end of a
// proof are not among these, the print has them as words.
func (w Word) beside() bool {
	return slices.ContainsFunc(w.In, func(part string) bool {
		return part != "number" && part != "qed" && slices.Contains(additions, part)
	})
}

func (w Word) intended() bool {
	return slices.ContainsFunc(w.In, func(part string) bool { return slices.Contains(additions, part) })
}

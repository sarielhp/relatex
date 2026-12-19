package core

import (
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

// BeginPass starts a rendering pass (the writer renders twice, decision 204): every service's pass state is reset,
// in this order, the units' own (theorems, headings) through their typed interfaces. The notes are planned again from
// the document's note order, and a deck with front matter printing a title or authors has begun.
func (c *Ctx) BeginPass() {
	c.Losses.Reset()
	c.NoteNumbers.Reset()
	for _, id := range c.Doc.Document.NoteOrder {
		if _, done := c.NoteNumbers.Directive(id); !done {
			c.NoteNumbers.Plan(id, c.NoteNumbers.Series().Next(PrintedMark(c.Node(id))))
		}
	}
	c.Notes.Reset()
	c.Counters.Reset()
	c.Scope.Reset()
	c.Deck.SetBegun(c.Front.PrintsTitleOrAuthors())
	c.Qed.Set("")
	c.Abstract.SetOpen(false)
	c.Labels.ResetClaims()
	c.Theorems.BeginPass(c)
	c.Figures.Reset()
	c.Headings.BeginPass(c)
}

// PrintedMark is the mark a note printed.
func PrintedMark(note *paperdoc.Node) string {
	// A margin note (\marginpar, typed NoteKindMarginpar or legacy number "marginpar") has no mark.
	if note.IsMarginpar() {
		return ""
	}
	// A mark LaTeX left as code (amsart's title notes print \@thefnmark) prints no mark.
	printed := strtext.PtrText(note.Number)
	if strings.Contains(printed, `\`) {
		printed = ""
	}
	return printed
}

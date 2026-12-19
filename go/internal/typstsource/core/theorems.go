package core

import (
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	"github.com/sarielhp/relatex/internal/typstsource/text"
)

// Theorems is what the writer reads of the theorems construct's state (decision 204): the characters of a
// paragraph's text a theorem's head takes (the head opens a list's first item). The construct installs its state as
// Ctx.Theorems and reads it back as its own type.
type Theorems interface {
	HeadSkip(id string) int
	// BeginPass starts a pass: no kind defined, no numbering chosen.
	BeginPass(c *Ctx)
}

// noTheorems is the Ctx's Theorems before the construct installs one: no head skips any text.
type noTheorems struct{}

func (noTheorems) HeadSkip(string) int { return 0 }

func (noTheorems) BeginPass(*Ctx) {}

// QedMark is the \qedhere mark a proof leaves for the next display equation to print on its line ("" for none).
type QedMark struct {
	mark string
}

// Set leaves the mark ("" clears it).
func (q *QedMark) Set(mark string) { q.mark = mark }

// Pending is the mark waiting, "" for none.
func (q *QedMark) Pending() string { return q.mark }

// DisplayFormula is the index of the display's own formula among the spans: its block formula, not an inline formula
// of a tag typeset with math (\tag{$A$} reads "(" A ")" beside it); else its first formula; -1 for none.
func (c *Ctx) DisplayFormula(spans []*paperdoc.Span) int {
	first := -1
	for index, span := range spans {
		if span.Type != "math" {
			continue
		}
		if strings.Contains(text.PtrText(c.Node(markup.ReqStr(span.Node, "node")).MathML), `display="block"`) {
			return index
		}
		if first < 0 {
			first = index
		}
	}
	return first
}

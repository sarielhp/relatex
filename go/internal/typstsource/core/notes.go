package core

import (
	"slices"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/numbering"
)

// notesAsCalled is the document's notes, those that the text calls in the order of their first calls: Typst counts the footnotes as it
// meets them, and the texts can come in another order (\footnotemark[2] before \footnotemark[1]).
func (c *Ctx) notesAsCalled() []string {
	order := c.Doc.Document.NoteOrder
	listed := map[string]bool{}
	for _, id := range order {
		listed[id] = true
	}
	var called []string
	call := func(span *paperdoc.Span) {
		if span.Type == "note_reference" && span.Target != nil && listed[*span.Target] {
			called, listed[*span.Target] = append(called, *span.Target), false
		}
	}
	visited := map[string]bool{}
	var visit func(id string)
	visit = func(id string) {
		node := c.Doc.Nodes[id]
		if node == nil || visited[id] || node.Type == "note" {
			return
		}
		visited[id] = true
		eachSpan(node.Content, call)
		for _, child := range node.Children {
			visit(child)
		}
	}
	visit(c.Doc.Document.Root)
	result := make([]string, 0, len(order))
	for _, id := range order {
		if !listed[id] && len(called) > 0 {
			id, called = called[0], called[1:]
		}
		result = append(result, id)
	}
	return result
}

// eachSpan visits the spans, and behind a table those of its cells.
func eachSpan(spans []*paperdoc.Span, visit func(*paperdoc.Span)) {
	for _, span := range spans {
		visit(span)
		if span.Grid == nil {
			continue
		}
		for _, cell := range span.Grid.CellsInReadingOrder() {
			eachSpan(cell.Content, visit)
		}
	}
}

// NoteNumbers is the footnote numbering of a pass (decision 204): the series the notes are numbered in, the
// directive planned for each note in document order, and the Typst label each written note got.
type NoteNumbers struct {
	series     *numbering.Series
	directives map[string]numbering.SeriesDirective
	labels     map[string]string
}

// Reset starts a pass: a new series ("%s"), no directive planned, no label given.
func (n *NoteNumbers) Reset() {
	n.series = numbering.NewSeries("%s")
	n.directives = map[string]numbering.SeriesDirective{}
	n.labels = map[string]string{}
}

// Directive is the numbering planned for the note, and whether one was.
func (n *NoteNumbers) Directive(id string) (numbering.SeriesDirective, bool) {
	directive, ok := n.directives[id]
	return directive, ok
}

// Plan plans the numbering of the note from the mark it printed. Each note of a series in another pattern than numbers
// names it, for Typst has no change of the pattern in the middle of a paragraph: the letters of a paper whose numbers are
// citations (papers/0124) or of a minipage's notes.
func (n *NoteNumbers) Plan(id, printed string) numbering.SeriesDirective {
	directive := n.series.NextNote(printed)
	directive.Mode = nil
	if mode := n.series.Mode; directive.Override == nil && mode != nil && mode.Kind == "plain" && mode.Pattern != "1" {
		directive.Mode = mode
	}
	n.directives[id] = directive
	return directive
}

// Label is the Typst label the note was given, and whether it has one.
func (n *NoteNumbers) Label(id string) (string, bool) {
	label, ok := n.labels[id]
	return label, ok
}

// SetLabel gives the note its Typst label; LabelCount is how many notes have one.
func (n *NoteNumbers) SetLabel(id, label string) { n.labels[id] = label }

// LabelCount is how many notes have a label.
func (n *NoteNumbers) LabelCount() int { return len(n.labels) }

// Descriptions is the long descriptions of the images in the block being written, printed after it, or after the block behind it for one that
// waits: that block is the picture's caption.
type Descriptions struct {
	list []description
}

type description struct {
	text  string
	waits bool
}

// Block begins a block with a list of its own. waited are the descriptions that waited for this block. end closes it and is the block's own;
// with wait they are left for the next one, and it is none.
func (d *Descriptions) Block() (waited []string, end func(wait bool) []string) {
	var outer []description
	for _, one := range d.list {
		if one.waits {
			waited = append(waited, one.text)
		} else {
			outer = append(outer, one)
		}
	}
	d.list = nil
	return waited, func(wait bool) []string {
		own := d.All()
		d.list = outer
		if !wait {
			return own
		}
		for _, text := range own {
			d.list = append(d.list, description{text, true})
		}
		return nil
	}
}

// All is the list in the order the images came.
func (d *Descriptions) All() []string {
	var texts []string
	for _, one := range d.list {
		texts = append(texts, one.text)
	}
	return texts
}

// Add appends the description unless the block already has it.
func (d *Descriptions) Add(text string) {
	if !slices.Contains(d.list, description{text: text}) {
		d.list = append(d.list, description{text: text})
	}
}

// AbstractState tells whether the #abstract[ wrapper is open (written and not yet closed).
type AbstractState struct {
	open bool
}

// SetOpen records whether the wrapper is open.
func (a *AbstractState) SetOpen(open bool) { a.open = open }

// Open reports whether the wrapper is open.
func (a *AbstractState) Open() bool { return a.open }

// DeckState tells whether a slide deck has printed body content in this pass.
type DeckState struct {
	begun bool
}

// SetBegun records whether the deck has printed body content.
func (d *DeckState) SetBegun(begun bool) { d.begun = begun }

// Begun reports whether the deck has printed body content.
func (d *DeckState) Begun() bool { return d.begun }

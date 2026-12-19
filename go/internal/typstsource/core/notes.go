package core

import (
	"slices"

	"github.com/sarielhp/relatex/internal/typstsource/numbering"
)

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

// Series is the pass's footnote series.
func (n *NoteNumbers) Series() *numbering.Series { return n.series }

// Directive is the numbering planned for the note, and whether one was.
func (n *NoteNumbers) Directive(id string) (numbering.SeriesDirective, bool) {
	directive, ok := n.directives[id]
	return directive, ok
}

// Plan records the numbering of the note.
func (n *NoteNumbers) Plan(id string, directive numbering.SeriesDirective) {
	n.directives[id] = directive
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

// Descriptions is the long descriptions of the images in the block being written, printed after it.
type Descriptions struct {
	list []string
}

// Swap replaces the list (a block starts with its own) and is the list it held.
func (d *Descriptions) Swap(list []string) []string {
	held := d.list
	d.list = list
	return held
}

// All is the list in the order the images came.
func (d *Descriptions) All() []string { return d.list }

// Add appends the description unless the block already has it.
func (d *Descriptions) Add(text string) {
	if !slices.Contains(d.list, text) {
		d.list = append(d.list, text)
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

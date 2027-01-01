// Package core holds what the Typst writer's constructs share (decision 204): the document's fixed facts, the nesting
// environment passed by value, the services, and Ctx, through which a construct renders a child node: every node renders
// through the writer's driver, the Ctx's one Renderer (the units render each other recursively, so the import graph
// needs this one seam).
package core

import (
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
	"github.com/sarielhp/relatex/internal/typstsource/typstmath"
)

// DocFacts are the document's fixed facts: set once before rendering, never written while it runs.
type DocFacts struct {
	Document *paperdoc.Document
	Nodes    map[string]*paperdoc.Node
	// Directory is the export directory; Root the resource root.
	Directory, Root string
	// FirstWords are page 1's layout words (the front matter reads the author columns off them); nil without layout.
	FirstWords []pagesetup.LayoutWord
}

// Env is the nesting a node renders in. It is passed by value: a construct that opens a float or a table renders its
// children with a changed copy, and nothing has to be restored afterwards.
type Env struct {
	// FloatDepth, TableDepth, TheoremDepth, NoteDepth: floats, tables, theorem bodies and footnotes being written (a
	// nested tabular gains no rules of its own; a display inside a theorem stays an explicit block equation).
	FloatDepth, TableDepth, TheoremDepth, NoteDepth int
	// AlgorithmFloat counts the algorithm floats whose body is being written.
	AlgorithmFloat int
	// AlgorithmNesting: the algorithm float's blocks are written as nested blocks with their bars and end
	// ticks (code.algorithmBlocks), so a line's own bar and tick spans print nothing (code.NestingMark).
	AlgorithmNesting bool
	// AlgorithmFrame: the algorithm float draws the rules above and below its lines itself (code.AlgorithmSegments), so
	// the line that holds one of them prints nothing for it.
	AlgorithmFrame bool
	// Wide: the float being rendered spans both columns.
	Wide bool
	// FloatWidthPt: recorded TeX container width of the enclosing float in bp, 0 when unknown.
	FloatWidthPt float64
	// TableRoomPt: the width a table has beside others in one row, 0 for one with the line to itself.
	TableRoomPt float64
	// ColorText and Upright: the text is set in a colour, or upright inside a slanted context.
	ColorText, Upright bool
	// Ground is the colour of the table cell the text is set on (contrast.CellFillOf), "" on the paper.
	Ground string
	// TableFloat is the table float whose body is being written, nil at the top level: wholeTable reads its caption
	// and its recorded page span from it.
	TableFloat *paperdoc.Node
	// PageFloat: a page-wide float is being written (a two-column title block or abstract); Typst prints no note set
	// in it, so a note called there is written after it (typstinline.ReleaseFloatNotes).
	PageFloat bool
	// UncalledNote: the page prints no mark where the note being written is set: its mark opens its entry only.
	UncalledNote bool
}

// consumedNodes records the nodes that print nothing because another node printed them (a tag paragraph beside its
// display, a note merged into the title).
type consumedNodes struct {
	consumed map[string]bool
}

func (c *consumedNodes) consume(id string) {
	if c.consumed == nil {
		c.consumed = map[string]bool{}
	}
	c.consumed[id] = true
}

// Renderer renders through the old writer, each call on the Ctx and in the env given.
type Renderer interface {
	// Render is the markup of a node, rendered in env.
	Render(c *Ctx, id string, env Env) string
	// Inline is the markup of a run of spans in the block ownerID, skipping the first skip characters, in env.
	Inline(c *Ctx, spans []*paperdoc.Span, ownerID string, skip int, env Env) string
	// InlineRun is one span's markup in the block ownerID, in env.
	InlineRun(c *Ctx, span *paperdoc.Span, ownerID string, env Env) string
	// MathRun is a math span's markup, in env; LinkedFormula wraps a formula's markup in the span's link, in env.
	MathRun(c *Ctx, span *paperdoc.Span, env Env) string
	LinkedFormula(c *Ctx, span *paperdoc.Span, formula string, env Env) string
	// RenderNodes is the markup of the blocks with the ids, in order (tabbing rows merged), in env.
	RenderNodes(c *Ctx, ids []string, env Env) string
	// Paragraph is a paragraph's markup, in env.
	Paragraph(c *Ctx, node *paperdoc.Node, env Env) string
	// Image is an inline image span's markup.
	Image(c *Ctx, span *paperdoc.Span) string
	// Footnote writes the note as a Typst footnote (its label, or its call and body), in the env.
	Footnote(c *Ctx, note *paperdoc.Node, env Env) string
}

// Ctx is what a construct renders through.
type Ctx struct {
	Doc DocFacts
	// Labels is the labels service: names, targets, numbers, claims and placements.
	Labels *Labels
	// Math is the writer's MathML-to-Typst converter (it keeps the state of the formulas it converted).
	Math *typstmath.MathWriter
	// Scope is the rule-scoping service: content blocks open, hoisted rules, a book's active rules.
	Scope *RuleScope
	// Counters is the numbering service: equations, series by kind, section restarts and the section being written.
	Counters *Counters
	// Figures is the figure-style service: each figure kind's supplement and caption separator.
	Figures *FigureStyles
	// Widths caches the panels construct's two document-wide widths.
	Widths *PanelWidths
	// Bibliography is the bibliography construct's state as the rest of the writer reads it.
	Bibliography Bibliography
	// Citations is the citation index: calls, entries, printed numbers and the entries each block prints.
	Citations *Citations
	// Theorems is the theorems construct's state as the rest of the writer reads it.
	Theorems Theorems
	// Qed is the \qedhere mark waiting for the next display equation.
	Qed *QedMark
	// Losses records what a pass lost and the report's counts.
	Losses *Losses
	// Tags is the tag index: each display's printed tags and their labels.
	Tags *Tags
	// Parents is the document tree's parent index.
	Parents *ParentIndex
	// Page is the page geometry the export writes to, derived once from the document and its layout record.
	Page pagesetup.PageSetup
	// NoteNumbers is the pass's footnote numbering; Descriptions the long descriptions of the block being
	// written; Abstract whether the #abstract[ wrapper is open.
	NoteNumbers  *NoteNumbers
	Descriptions *Descriptions
	Abstract     *AbstractState
	// Deck tells whether a slide deck has printed body content in this pass (the next frame title starts a page).
	Deck *DeckState
	// Assets is the image bookkeeping: the files written, the figure names claimed, the path prefix.
	Assets *Assets
	// Headings is the headings unit's state (its own type); Level is a heading's level and whether the node is one.
	Headings Headings
	// Front is the front-matter construct's state as the rest of the writer reads it.
	Front FrontMatter
	// Notes records the footnotes written in this pass.
	Notes *WrittenNotes
	// Floats is the floats unit's answers (its own type, installed when the writer starts).
	Floats Floats

	claims   consumedNodes
	renderer Renderer
	hrefs    map[string]string // ExternalHref, decoded on first use
}

// New is a Ctx on the document's facts whose nodes render through the renderer (the writer's driver).
func New(doc DocFacts, renderer Renderer) *Ctx {
	return &Ctx{Doc: doc, renderer: renderer, Labels: &Labels{}, Math: &typstmath.MathWriter{}, Scope: &RuleScope{}, Counters: newCounters(), Figures: &FigureStyles{}, Widths: &PanelWidths{}, Bibliography: noBibliography{}, Citations: NewCitations(nil, nil), Theorems: noTheorems{}, Qed: &QedMark{}, Losses: &Losses{}, Tags: &Tags{}, Parents: NewParents(map[string]string{}), NoteNumbers: &NoteNumbers{}, Descriptions: &Descriptions{}, Abstract: &AbstractState{}, Deck: &DeckState{}, Assets: &Assets{written: map[string]string{}}, Headings: noHeadings{}, Front: noFront{}, Notes: &WrittenNotes{written: map[string]bool{}}, Floats: noFloats{}}
}

// Consume marks the node as printed by another node.
func (c *Ctx) Consume(id string) { c.claims.consume(id) }

// Consumed reports whether another node printed this one.
func (c *Ctx) Consumed(id string) bool { return c.claims.consumed[id] }

// ResetConsumed forgets every consumed node.
func (c *Ctx) ResetConsumed() { c.claims.consumed = map[string]bool{} }

// Render is a node's markup in the environment, through the renderer.
func (c *Ctx) Render(id string, env Env) string { return c.renderer.Render(c, id, env) }

// Inline is the markup of a run of spans in the block ownerID, in env, through the renderer.
func (c *Ctx) Inline(spans []*paperdoc.Span, ownerID string, skip int, env Env) string {
	return c.renderer.Inline(c, spans, ownerID, skip, env)
}

// TextWidthPt is the text block's width in points (the page setup's, or the default).
func (c *Ctx) TextWidthPt() float64 {
	return c.Page.TextWidthOrDefault()
}

// Renderer is the writer's driver: a construct renders another unit's nodes and spans through it (decision 204).
func (c *Ctx) Renderer() Renderer { return c.renderer }

// LabelReader returns the read-only view of the labels service.
func (c *Ctx) LabelReader() LabelReader { return c.Labels }

// AnchorPlacer returns the anchor-only view of the labels service.
func (c *Ctx) AnchorPlacer() AnchorPlacer { return c.Labels }

// ScopeReader returns the read-only view of the rule-scoping service.
func (c *Ctx) ScopeReader() ScopeReader { return c.Scope }

// ScopeNester returns the nesting-only view of the rule-scoping service.
func (c *Ctx) ScopeNester() ScopeNester { return c.Scope }

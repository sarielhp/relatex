package reading

import (
	"slices"

	"github.com/sarielhp/relatex/internal/areas"
	"github.com/sarielhp/relatex/internal/omap"
	"github.com/sarielhp/relatex/internal/printtree"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/structure"
)

// runningSize is a rule dimension TeX left running (the box's own).
const runningSize = -1_073_741_824

var keptDiagnostics = []string{"unclassified_flow_glyph", "unsupported_qed_definition", "unsupported_qed_context",
	"unsupported_caption_counter", "unclassified_running_rule", "unsupported_graphic_source",
	"unsupported_graphic_transform", "unsupported_table_layout", "unsupported_document_page_total",
	"unsupported_list_context", "unsupported_citation_retention",
	"unsupported_citation_hook_context", "unsupported_external_alignment",
	"unclosed_structural_context", "heading_inside_block", "hook_unattached"}

type ruleKey struct{ owner, slot any }

type nodeKey [3]any

type blockKey struct {
	owner any
	uses  int64
}

// pendingMath is a formula whose retained nodes the reading is still consuming.
type pendingMath struct {
	block             *Block
	remaining         int64
	citation          Citation
	cell, table       any
	externalLink      any
	formula           any
	nested            map[any]int64
	calls             []any // the footnote calls the formula holds, whose boxes occurrences read after it
	span              *Span
	occurrence        any
	noteMark          any
	noteNumber        any
	foreign           int
	citationsUnlinked bool
	// references are the reference spans printed inside this formula, one per source use.
	references  []*Span
	referenceAt map[any]int
	// enclosing is the one reference every node of the formula prints in (a formula set wholly
	// inside a \hyperref text), nil when a node prints outside it or in another one.
	enclosing any
	read      bool
	// tag is the display's number span, given its glyphs' style when the formula is read (tagSpan).
	tag *Span
}

// enclosingLink: the reference a formula is set wholly inside, and the formula's math span.
type enclosingLink struct {
	reference any
	span      *Span
}

// Evidence is ReadingEvidence.
type Evidence struct {
	// tagSpans and tagMath: the text spans and formulas read from tag-marked items (tagmarks.go).
	tagSpans map[*Span]int
	tagMath  map[string]bool
	// tagStyles: the text style a formula's tag glyphs are set in (item tag_style), by formula id.
	tagStyles map[string]*StyleValue
	input     *StreamInput
	// tabularray: the tabularray tables TeX set as one formula, their source line by formula id (tabularray.go).
	tabularray map[string]int64
	// homes: the float paragraph each picture was set in, by graphic id (picturehome.go).
	homes map[string]int64
	// marksOutsideTitles: the note marks printed outside a run-in title (dropRunInMark), built once.
	marksOutsideTitles map[any]bool
	textStyles         *styleCatalog
	ownerStyles        map[any]*StyleValue
	cellStyles         map[string]*StyleValue
	// fontStyles: the style of a direct TeX font its items name by ID (item.font).
	fontStyles    map[int64]*StyleValue
	pages         *pageEvidence
	retention     *MathRetention
	scopes        *scopes
	media         *readingMedia
	externalLinks map[int64]*ExternalLink
	droppedLinks  []any
	owners        *omap.Map[any, *FlowCandidate]
	references    *omap.Map[any, *ReferenceRecord]
	formulas      *omap.Map[any, *FormulaCandidate]
	fragments     *omap.Map[any, *MathFragment]
	symbols       *omap.Map[any, *SymbolCandidate]
	symbolShapes  *omap.Map[any, []any]
	parents       map[any]any
	floats        map[any]bool
	bodies        map[any]any
	// floatTree is the floats area's membership (decision 200; areas.NoFloats without one).
	floatTree areas.Floats
	// formulaTree is the formulas area's places (decision 200; areas.NoFormulas without one).
	formulaTree areas.Formulas
	// listTree is the lists area's places (decision 200; areas.NoLists without one).
	listTree areas.Lists
	// headingTree is the headings area's titles (decision 200; areas.NoHeadings without one).
	headingTree areas.Headings
	rulePaint   map[ruleKey][][]any
	// textPaint is the non-black fill color the shipout recorded for a glyph's flow slot.
	textPaint map[ruleKey]string
	// textLanguage is the BCP 47 tag of a glyph set in a language other than the document's.
	textLanguage map[ruleKey]string
	// mathSpace is the word space ahead of a formula an enclosing box reads again (code math_space).
	mathSpace map[ruleKey]string
	// paragraphStarts are the flow items a paragraph starts at inside one owner (slot_fact records of type paragraph_boundary), by owner and slot;
	// paragraphStart is set while such an item is read, and the first span it makes records it in its table origin.
	paragraphStarts map[ruleKey]bool
	paragraphStart  bool
	// captionEntities are the numbered caption contexts; captionStart is the one whose paragraph starts at the item being read.
	captionEntities map[any]bool
	// paragraphNext is the owner whose paragraph starts at a paragraph boundary (its next_owner), by owner and slot.
	paragraphNext map[ruleKey]any
	captionStart  any
	// rowIndents is the leading width of the row of a box that a flow slot opens (rowlines.go).
	rowIndents  map[ruleKey]int64
	mainTag     string
	symbolCount int
	origins     map[*Span]*SpanOrigin
	blocks      []*Block
	diagnostics []*Diagnostic

	mathNodes []nodeKey
	mathNext  int
	mathIndex int
	pending   *pendingMath
	// foreignPending: a formula of a foreign flow (a float set beside an open formula) that a line
	// break left open; the flow's next line, read beside the same open formula, resumes it (papers6/0519).
	foreignPending *pendingMath
	// foreignFlow: the float (else the context) of the flow whose line left foreignPending open: the
	// float's text and its displays are contexts and flow owners of their own.
	foreignFlow any
	nestedMath  []any
	// multline: the lines of a multline recorded as several formulas, read into one display (multline.go).
	multline multlineJoins
	// callHosts: the block of the formula that holds each footnote call (by note id); the call box's
	// occurrence (tex/relatex-flow.lua note_owner) is read into that block, not a block of its own.
	callHosts map[any]*Block
	// mathReferences holds the reference spans each occurrence prints inside its formula.
	mathReferences []*MathReferenceEntry
	// enclosingLinks: by occurrence, the formulas set wholly inside one reference's text, with the
	// reference and the formula's math span.
	enclosingLinks map[any]enclosingLink
	payloads       map[string]string
	// taggedFormulas: the formulas whose glyphs the collector marked as a display tag (tagmarks.go).
	taggedFormulas map[string]int64
	ownerProgress  *omap.Map[any, int64]
	ownerUses      map[any]int64
	referenceCnt   int
	retainedRefs   []any
	targets        []*Target
	mathRows       *mathRows
	structure      *structure.Result
	notes          *readingNotes
	noteReport     *NotesReport
	lastOwners     map[partition]any
	lastBlocks     map[partition]*Block
	lastKeys       map[partition]blockKey
	// readPartition is the partition of the owner read last (readAny: one was read).
	readPartition partition
	readAny       bool
	shipped       map[any][]FlowOccurrence
	formulaMathML map[any]string
	// printedPages is each shipped page's printed number (\thepage); blockIndex finds a block by id.
	printedPages map[int64]string
	blockIndex   map[any]*Block
	// slotBlocks: the block each shipped flow item went into (slots.go).
	slotBlocks map[SlotKey]*Block
	// titleSlots: the flow items of run-in titles (runin.go).
	titleSlots map[SlotKey]bool
	// headingMath: a run-in title's formula, by the heading context that set it (runin.go).
	headingMath map[any]any
	// titles: the plain title \nameref prints for each resolved label (namerefs.go).
	titles map[any]string
	// starredTitles: the labels whose target is a heading that prints no number (anchortargets.go).
	starredTitles map[any]bool
	// unowned: the labels the reading found no block for before the tables were projected (targets.go).
	unowned []*LabelRecord
	// marks: the labels that name a front-matter mark, not a numbered element (frontmark.go).
	marks map[any]bool
	// restated: the printed number of the labels whose recorded number names another label's (restated.go).
	restated map[any]string

	activeTable, activeCell any
	activeSlot              int64
	// activeOwner: the flow owner whose items are being read.
	activeOwner any
	activeCopy  int64
	// tablesReader, tree and glyphs supply table membership when the report starts.
	tablesReader TablesReader
	tree         []printtree.Entity
	glyphs       printtree.Glyphs
	tables       areas.Tables
}

// Retain sets the math retention a report is read against.
func (e *Evidence) Retain(retention *MathRetention) *Evidence {
	e.retention = retention
	return e
}

// Glyphs sets the pass's glyph map (nil without one), which the tables area reads.
func (e *Evidence) Glyphs(glyphs printtree.Glyphs) *Evidence {
	e.glyphs = glyphs
	return e
}

// New builds the reading pass from the decoded stream and its construct area registry.
func New(input *StreamInput, tree []printtree.Entity, proof *PageProof, plugged Areas) (*Evidence, error) {
	e := &Evidence{
		input: input, tree: tree,
		textStyles: input.styles, media: input.media,
		externalLinks: input.ExternalLinks, mainTag: input.MainLanguageTag,
	}
	if err := e.bindAreas(plugged); err != nil {
		return nil, err
	}
	if input.styles != nil {
		if err := e.inferStyles(input.records, input.styles); err != nil {
			return nil, err
		}
	}
	e.cellStyles = unobservedCellStyles(input.FlowCandidates, e.ownerStyles)
	e.pages = &pageEvidence{input: input, proof: proof}
	e.printedPages = input.PrintedPages()
	e.floatTree = readFloatsTyped(plugged.Floats, tree, input.ContextBoxes)
	e.formulaTree = readFormulasTyped(plugged.Formulas, tree, input.ContextBoxes)
	e.listTree = readListsTyped(plugged.Lists, tree, input.ContextBoxes)
	e.headingTree = readHeadingsTyped(plugged.Headings, tree)
	scopes, err := newScopes(input, e.floatTree)
	if err != nil {
		return nil, err
	}
	e.scopes = scopes
	if err := e.initInventories(input); err != nil {
		return nil, err
	}
	if err := e.initMaps(input); err != nil {
		return nil, err
	}
	e.declareUntreedFloats()
	e.declareUntreedFormulas()
	return e, nil
}

func (e *Evidence) initInventories(input *StreamInput) error {
	e.owners = omap.New[any, *FlowCandidate]()
	for _, row := range e.panelOwners(input.FlowCandidates) {
		if e.owners.Has(row.Owner) {
			return stagefail.Failure{Message: "Duplicate flow_candidate identity"}
		}
		e.owners.Set(row.Owner, row)
	}
	e.references = omap.New[any, *ReferenceRecord]()
	for _, row := range input.References {
		if e.references.Has(row.Reference) {
			return stagefail.Failure{Message: "Duplicate reference identity"}
		}
		e.references.Set(row.Reference, row)
	}
	e.formulas = omap.New[any, *FormulaCandidate]()
	for _, row := range input.Formulas {
		if e.formulas.Has(row.Formula) {
			return stagefail.Failure{Message: "Duplicate math_candidate identity"}
		}
		e.formulas.Set(row.Formula, row)
	}
	e.fragments = omap.New[any, *MathFragment]()
	for _, row := range input.Fragments {
		if e.fragments.Has(row.Fragment) {
			return stagefail.Failure{Message: "Duplicate math_fragment identity"}
		}
		e.fragments.Set(row.Fragment, row)
	}
	e.symbols = omap.New[any, *SymbolCandidate]()
	for _, row := range input.Symbols {
		if e.symbols.Has(row.Symbol) {
			return stagefail.Failure{Message: "Duplicate symbol_candidate identity"}
		}
		e.symbols.Set(row.Symbol, row)
	}
	e.symbolShapes = omap.New[any, []any]()
	return nil
}

func (e *Evidence) initMaps(input *StreamInput) error {
	e.parents = map[any]any{}
	e.floats = map[any]bool{}
	bodies, err := floatBodies(input, e.floatTree)
	if err != nil {
		return err
	}
	e.bodies = bodies
	e.rulePaint = map[ruleKey][][]any{}
	e.textPaint = map[ruleKey]string{}
	e.textLanguage = map[ruleKey]string{}
	e.mathSpace = map[ruleKey]string{}
	e.paragraphStarts = map[ruleKey]bool{}
	e.captionEntities = map[any]bool{}
	e.paragraphNext = map[ruleKey]any{}
	e.rowIndents = map[ruleKey]int64{}
	for _, ctx := range input.Contexts {
		e.parents[ctx.Entity] = ctx.Parent
	}
	for _, row := range input.FlowRows {
		e.rowIndents[ruleKey{row.Owner, row.Slot}] = row.Indent
	}
	for _, fact := range input.SlotFacts {
		if fact.Type == "paragraph_boundary" && fact.HasSlot {
			e.paragraphStarts[ruleKey{fact.Owner, fact.Slot}] = true
			e.paragraphNext[ruleKey{fact.Owner, fact.Slot}] = fact.NextOwner
		}
	}
	e.initDiagnostics(input.Diagnostics)
	e.origins = map[*Span]*SpanOrigin{}
	e.blocks = []*Block{}
	e.ownerProgress = omap.New[any, int64]()
	e.ownerUses = map[any]int64{}
	e.targets = []*Target{}
	e.lastOwners = map[partition]any{}
	e.lastBlocks = map[partition]*Block{}
	e.lastKeys = map[partition]blockKey{}
	return nil
}

func (e *Evidence) initDiagnostics(records []*DiagnosticRecord) {
	e.diagnostics = []*Diagnostic{}
	for _, row := range records {
		if row.Code == "caption_context" && row.Numbered == true {
			e.captionEntities[row.Entity] = true
		}
		e.recordFloatContext(row)
		switch row.Code {
		case "text_paint":
			e.recordTextPaint(row)
		case "math_space":
			e.mathSpace[ruleKey{row.Owner, row.Slot}] = row.Space
		case "text_language":
			e.recordTextLanguage(row)
		case "rule_paint":
			name := ruleKey{row.Owner, row.Slot}
			e.rulePaint[name] = append(e.rulePaint[name],
				[]any{row.Width, row.Height, row.Depth, row.Raw["color"], row.MarginLeft, row.MarginRight})
		}
		if slices.Contains(keptDiagnostics, row.Code) {
			e.diagnostics = append(e.diagnostics, decodeReadingDiagnostic(row.Raw, row.Code))
		}
	}
}

// Report runs the reading pass.
func (e *Evidence) Report() (_ *Report, err error) {
	// Scope membership and numeric record checks still raise stage failures.
	defer stagefail.Recover(&err)
	header := e.input.Header
	if !header.Retained || !slices.Contains([]string{"0.3", "0.4", "0.5", "0.6"}, header.Protocol) {
		return e.result("unavailable"), nil
	}
	if e.retention == nil || e.retention.Status != "verified" {
		return e.result("unresolved"), nil
	}
	if err := e.readTables(); err != nil {
		return nil, err
	}
	e.mathNodes = e.retainedMathNodes()
	e.promoteHeadingCopies()
	for _, record := range e.input.FlowOccurrences {
		if err := e.observe(record); err != nil {
			return nil, err
		}
	}
	if err := e.finishCoverage(); err != nil {
		return nil, err
	}
	e.blocks = attachEquationNumbers(e.blocks, e.isMarkedEquationNumber)
	e.attachFlushLeftNumbers()
	if e.notes == nil {
		if err := e.readStructure(); err != nil {
			return nil, err
		}
	}
	if header.Protocol == "0.5" || header.Protocol == "0.6" {
		var err error
		e.mathRows, err = newMathRows(e.input.Maths, e.retention.Occurrences, e.formulaTree)
		if err != nil {
			return nil, err
		}
	}
	if err := e.resolveTargets(); err != nil {
		return nil, err
	}
	if target := e.pages.target(); target != nil {
		e.targets = append(e.targets, target)
	}
	e.diagnostics = append(e.diagnostics, e.pages.diagnostics...)
	e.resolveReferences()
	if err := e.projectNotesAndTables(); err != nil {
		return nil, err
	}
	e.declareDrawnLists()
	e.declareUntreedHeadings()
	e.filterResolvedDiagnostics()
	if len(e.diagnostics) == 0 {
		return e.result("verified"), nil
	}
	return e.result("unresolved"), nil
}

func (e *Evidence) projectNotesAndTables() error {
	if e.notes != nil {
		var err error
		e.noteReport, e.blocks, err = e.notes.project(e.blocks)
		if err != nil {
			return err
		}
		e.diagnostics = append(e.diagnostics, e.noteReport.Diagnostics...)
		if err := e.readStructure(); err != nil {
			return err
		}
	}
	rich, err := e.projectTables()
	if err != nil {
		return err
	}
	if err := e.resolveProjectedTargets(); err != nil {
		return err
	}
	if rich {
		if e.notes != nil {
			relocateCallsites(&e.noteReport.result, e.blocks)
		}
		return e.readStructure()
	}
	return nil
}

func (e *Evidence) filterResolvedDiagnostics() {
	if e.media == nil {
		return
	}
	kept := make([]*Diagnostic, 0, len(e.diagnostics))
	for _, diagnostic := range e.diagnostics {
		if !e.media.DiagnosticResolved(diagnostic) {
			kept = append(kept, diagnostic)
		}
	}
	e.diagnostics = kept
}

func (e *Evidence) result(status string) *Report {
	var rows []*MathRow
	if e.mathRows != nil {
		rows = e.mathRows.rows
	}
	discardedReferences := []any{}
	for _, id := range e.references.Keys() {
		if !slices.Contains(e.retainedRefs, id) {
			discardedReferences = append(discardedReferences, id)
		}
	}
	discardedSymbols := []any{}
	for _, id := range e.symbols.Keys() {
		if !e.symbolShapes.Has(id) {
			discardedSymbols = append(discardedSymbols, id)
		}
	}
	return &Report{
		Status:              status,
		Blocks:              e.blocks,
		Targets:             shownTargets(e.targets),
		MathRows:            rows,
		TaggedFormulas:      e.taggedFormulaList(),
		Structure:           e.structure,
		DiscardedReferences: discardedReferences,
		DiscardedSymbols:    discardedSymbols,
		Diagnostics:         e.diagnostics,
		HasNotes:            e.notes != nil,
		Notes:               e.noteReport,
		NestedMath:          e.nestedMath,
		MathContinuations:   e.multline.report(),
		MathReferences:      e.mathReferences,
	}
}

func (e *Evidence) retainedMathNodes() []nodeKey {
	nodes := []nodeKey{}
	for _, record := range e.input.MathOccurrences {
		for position := record.First; position <= record.Last; position++ {
			nodes = append(nodes, nodeKey{record.Formula, record.Fragment, position})
		}
	}
	return nodes
}

func (e *Evidence) observe(record FlowOccurrence) error {
	owner, ok := e.owners.Get(record.Owner)
	if !ok {
		return failure("Dangling or premature flow owner")
	}
	before, err := orderedNumbers(owner.Seq, record.Seq)
	if err != nil {
		return err
	}
	if !before {
		return failure("Dangling or premature flow owner")
	}
	first, last := record.First, record.Last
	if !(first > 0 && first <= last && last <= int64(len(owner.Items))) {
		return failure("Invalid retained flow range")
	}
	e.interruptBesideCaption(owner)
	if painted, err := e.paintedIntoBlock(owner, first, last, record.Page); painted || err != nil {
		return err
	}
	if err := e.trackOwner(owner, first, last); err != nil {
		return err
	}
	if e.foreignToOpenFormula(owner) {
		return e.besideOpenFormula(e.foreignFlowOf(owner), func() error { return e.observeItems(owner, first, last, record) })
	}
	if e.foreignPending != nil {
		return failure("Formula left open inside a flow beside an open formula")
	}
	return e.observeItems(owner, first, last, record)
}

func (e *Evidence) observeItems(owner *FlowCandidate, first, last int64, record FlowOccurrence) error {
	items := owner.Items[first-1 : last]
	for index, item := range items {
		e.activeTable = item.Table
		e.activeCell = item.TableCell
		e.activeSlot = first + int64(index)
		e.activeOwner = owner.Owner
		e.activeCopy = e.ownerUses[owner.Owner]
		e.placeInTable(record.Page)
		e.breakRow(owner, e.activeSlot)
		if e.paragraphStarts[ruleKey{owner.Owner, e.activeSlot}] {
			e.paragraphStart = true
			// The paragraph that starts is the next owner's: a numbered caption when that owner's context is one.
			if next, found := e.owners.Get(e.paragraphNext[ruleKey{owner.Owner, e.activeSlot}]); found && e.captionEntities[next.Entity] {
				e.captionStart = next.Entity
			}
		}
		// A numbered caption's own paragraph owner, read from its first item in a table cell, is that caption's paragraph (a
		// figure's \caption in a minipage of a cell, papers3/0776: no repack boundary names it).
		if first+int64(index) == 1 && item.TableCell != nil && e.captionEntities[owner.Entity] {
			e.paragraphStart, e.captionStart = true, owner.Entity
		}
		if err := e.observeTitled(item, owner, record.Page); err != nil {
			return err
		}
		e.recordSlot(owner, record.Page)
		e.paragraphStart = false
		e.captionStart = nil
	}
	return nil
}

// paintedIntoBlock: a box holding only rules (a frame piece copied into each line of a
// listing) paints into the block it ships in; it does not interrupt that paragraph. A paragraph that
// prints such rules between the lines of material nested in it (a listing with a background colour
// inside a box: the box's paragraph holds one rule per listing line) reads them the same way: they
// are painted into the line before, and the paragraph goes on after them without a block of its own.
// The rules are flow items of the block they painted into: their slots are recorded there, or the
// block names no flow item and the native checks fail closed.
func (e *Evidence) paintedIntoBlock(owner *FlowCandidate, first, last int64, page any) (bool, error) {
	block := e.lastBlocks[e.readingPartition(owner)]
	if block == nil || (owner.Group == "paragraph" && !e.interruptedAt(owner, first)) {
		return false, nil
	}
	sizes := [][]any{}
	all := true
	for slot := first; slot <= last; slot++ {
		item := owner.Items[slot-1]
		e.activeTable = item.Table
		e.activeSlot = slot
		size := e.ruleSize(item, owner)
		sizes = append(sizes, size)
		all = all && size != nil
	}
	if !all {
		return false, nil
	}
	for index, size := range sizes {
		if err := e.appendRule(block, owner.Items[int(first)+index-1], size); err != nil {
			return false, err
		}
		e.activeSlot = first + int64(index)
		e.recordSlot(owner, page)
	}
	if owner.Group == "paragraph" {
		e.ownerProgress.Set(owner.Owner, last)
	}
	return true, nil
}

// interruptedAt: the paragraph owner has read up to slot first-1 and the block read last belongs
// to other material, printed inside it.
func (e *Evidence) interruptedAt(owner *FlowCandidate, first int64) bool {
	id := owner.Owner
	progress, ok := e.ownerProgress.Get(id)
	previous, read := e.lastKeys[e.readingPartition(owner)]
	return ok && read && progress == first-1 && progress < int64(len(owner.Items)) && !equalValues(previous.owner, id)
}

// neverShipped: slots no page ever ships (a trial typesetting, as IEEEtran measures a
// biography) are absent, not reordered: the paragraph reads on, reported incomplete.
func (e *Evidence) neverShipped(owner *FlowCandidate, from, to int64) bool {
	if from > to {
		return false
	}
	if e.shipped == nil {
		e.shipped = map[any][]FlowOccurrence{}
		if e.input != nil {
			for _, row := range e.input.FlowOccurrences {
				e.shipped[row.Owner] = append(e.shipped[row.Owner], row)
			}
		}
	}
	for _, row := range e.shipped[owner.Owner] {
		if row.First <= to && row.Last >= from {
			return false
		}
	}
	return true
}

func (e *Evidence) readingPartition(owner *FlowCandidate) partition {
	if e.notes != nil {
		if note, found := e.notes.NoteForOwner(owner); found {
			return partition{"note", note}
		}
	}
	scope, _ := e.scopes.partition(owner)
	return scope
}

func (e *Evidence) trackOwner(owner *FlowCandidate, first, last int64) error {
	id := owner.Owner
	part := e.readingPartition(owner)
	if previousID, ok := e.lastOwners[part]; ok && !equalValues(previousID, id) {
		previousOwner, _ := e.owners.Get(previousID)
		progress, _ := e.ownerProgress.Get(previousID)
		size := int64(len(previousOwner.Items))
		if previousOwner.Group == "paragraph" && progress != size && !e.neverShipped(previousOwner, progress+1, size) &&
			!e.strayCopy(owner) && !e.strayCopy(previousOwner) {
			e.diagnostics = append(e.diagnostics, &Diagnostic{Code: "interleaved_reading_paragraph", Owner: previousID})
		}
	}
	e.lastOwners[part] = id
	previous, _ := e.ownerProgress.Get(id)
	if previous == int64(len(owner.Items)) {
		previous = 0
		e.ownerUses[id]++
	}
	if first != previous+1 && owner.Group == "paragraph" && !e.neverShipped(owner, previous+1, first-1) {
		return failure("Missing, reversed, or overlapping paragraph slots")
	}
	e.ownerProgress.Set(id, last)
	return nil
}

package reading

import (
	"github.com/sarielhp/relatex/internal/area/tables"
	"github.com/sarielhp/relatex/internal/areas"
	"github.com/sarielhp/relatex/internal/evidence"
	"github.com/sarielhp/relatex/internal/media"
	"github.com/sarielhp/relatex/internal/notes"
	"github.com/sarielhp/relatex/internal/printtree"
	"github.com/sarielhp/relatex/internal/structure"
	"github.com/sarielhp/relatex/internal/stylemodel"
)

// Typed domain model for package reading (architecture step F2): the stream records, spans,
// blocks, targets, diagnostics, math rows, and reports the reading pass works on.
// Stream and report records are decoded and encoded at the package boundary.

// StreamHeader carries the validated header flags of a collector stream.
type StreamHeader struct {
	Protocol     string
	Adapter      string
	Retained     bool
	Notes01      bool
	Printed01    bool
	Roles01      bool
	PageTotals01 bool
}

// PrintedValue is a collector printed-0.1 observation on a record.
type PrintedValue struct {
	Text       string
	Observed   bool
	Unobserved string
	Raw        map[string]any
}

// Number returns the observed non-empty printed number (matching evidence.PrintedNumber).
func (p *PrintedValue) Number() (string, bool) {
	if p == nil || !p.Observed || p.Text == "" {
		return "", false
	}
	return p.Text, true
}

// StyleValue is a resolved text style.
type StyleValue struct {
	key   string
	style stylemodel.Style
	// raw is set when reading a published span with style fields outside the collector catalog.
	raw map[string]any
}

// Citation holds the citation fields a span or item may carry.
type Citation struct {
	Citation          any
	HasCitation       bool
	CitationLink      any
	HasCitationLink   bool
	BibliographyEntry any
	HasBibEntry       bool
}

// FlowItem is one item of a flow_candidate record.
type FlowItem struct {
	Type            string
	Text            string
	HasText         bool
	Space           string
	HasSpace        bool
	Style           any
	HasStyle        bool
	SpaceStyle      any
	HasSpaceStyle   bool
	Font            int64
	HasFont         bool
	GlyphName       string
	HasGlyphName    bool
	Decoration      string
	HasDecoration   bool
	Script          string
	HasScript       bool
	ExternalLink    int64
	HasExternalLink bool
	ExternalLinkRaw any
	Reference       any
	NoteMark        any
	NoteNumber      any
	RunInTitle      bool
	Tag             bool
	TagStyle        int64
	HasTagStyle     bool
	ItemMarker      string
	HasItemMarker   bool
	Citation        Citation
	Table           any
	TableCell       any
	Formula         any
	Fragment        any
	Position        any
	Symbol          any
	Width           any
	HasWidth        bool
	Height          any
	Depth           any
	Rules           any
	Graphic         any
	Image           *media.ImageItem
	HasGraphic      bool
	HasDepth        bool
}

// Clone returns a shallow copy of the item.
func (it *FlowItem) Clone() *FlowItem {
	cp := *it
	return &cp
}

// FlowCandidate is one flow_candidate record.
type FlowCandidate struct {
	Seq          any
	Owner        any
	Entity       any
	Group        string
	Role         string
	ItemLabel    bool
	leadingLabel *FlowCandidate // foreign label box opening a paragraph with two labels
	HasSeq       bool
	BoxEntity    int64
	HasBox       bool
	Items        []*FlowItem
}

// FlowOccurrence is one flow_occurrence record.
type FlowOccurrence struct {
	Seq   any
	Owner any
	First int64
	Last  int64
	Page  any
}

// MathOccurrenceRecord is one math_occurrence record.
type MathOccurrenceRecord struct {
	Formula  any
	Fragment any
	First    int64
	Last     int64
}

// ReferenceRecord is one reference record.
type ReferenceRecord struct {
	Seq       any
	Reference any
	Target    any
	Selector  string
}

// FormulaCandidate is one math_candidate record.
type FormulaCandidate struct {
	Seq     any
	Formula any
	Entity  any // where the formula was set
	Display bool
}

// MathFragment is one math_fragment record.
type MathFragment struct {
	Fragment any
	Nodes    int64
}

// MathRecord is one math record.
type MathRecord struct {
	Formula    any
	Entity     any
	MathML     string
	SourceEnv  string
	SourceLine any
}

// SymbolCandidate is one symbol_candidate record.
type SymbolCandidate struct {
	Seq    any
	Symbol any
	Name   any
}

// ContextRecord is one context record.
type ContextRecord struct {
	Seq    any
	Entity any
	Parent any
	Role   string
}

// LabelRecord is one label record.
type LabelRecord struct {
	Seq             any
	Name            any
	Number          string
	HasNumber       bool
	Anchor          string
	Counter         string
	Entity          any
	TargetEntity    any
	Formula         any
	MathEnvironment string
	MathRow         any
	Title           string
	HasTitle        bool
	TreeHeading     int64
	HasTreeHeading  bool
	Enclosing       bool
	Printed         *PrintedValue
	Raw             map[string]any
}

// RoleSpan is one flow item range in a role_fact diagnostic.
type RoleSpan struct {
	Owner, First, Last int64
}

// DiagnosticRecord is one stream diagnostic record.
type DiagnosticRecord struct {
	Seq                any
	Code               string
	Source             string
	Entity             any
	Parent             any
	Category           string
	Numbered           any
	HasNumbered        bool
	Float              any
	HasFloat           bool
	Environment        string
	Owner              any
	Slot               any
	Color              string
	RawColor           any
	Language           string
	Space              string
	Width              any
	Height             any
	Depth              any
	MarginLeft         any
	MarginRight        any
	Table              any
	Cell               any
	Anchor             any
	Entry              any
	Number             string
	Key                any
	Role               string
	Profile            any
	Spans              []RoleSpan
	Printed            *PrintedValue
	PackageSHA256      string
	Label              any
	Total              any
	Cached             any
	Shipouts           any
	ValidScopeKeys     bool
	ValidPageTotalKeys bool
	Raw                map[string]any
}

// SlotFactRecord is one slot_fact record.
type SlotFactRecord struct {
	Owner     any
	Slot      any
	HasSlot   bool
	Type      string
	NextOwner any
}

// FlowRowRecord is one flow_row record.
type FlowRowRecord struct {
	Owner  any
	Slot   any
	Indent int64
}

// PageNumberRecord is one page record of type number.
type PageNumberRecord struct {
	Page    int64
	IsPage  bool
	Printed string
	IsText  bool
}

// HeadingContextRecord is one heading record of type context.
type HeadingContextRecord struct {
	Seq     any
	Entity  any
	Counter string
	RunIn   bool
}

// TheoremContextRecord is one theorem record of type context.
type TheoremContextRecord struct {
	Seq    any
	Entity any
	Source string
	Title  string
}

// CandidateRecord is one candidate record.
type CandidateRecord struct {
	Entity any
	Text   string
}

// RichTablePresenceRecord is one rich_table record of type presence.
type RichTablePresenceRecord struct {
	Table any
	Page  any
}

// RichTableCaptionRecord is one rich_table record of type caption.
type RichTableCaptionRecord struct {
	Seq    any
	Source string
	Table  any
	Cell   any
	Anchor any
}

// EndRecord is the terminal end record of a stream.
type EndRecord struct {
	Seq   any
	Pages any
}

// ExternalLink is one external link catalog entry.
type ExternalLink struct {
	Seq            any
	Link           any
	Href           any
	Unsupported    any
	HasUnsupported bool
}

// StreamInput is a decoded collector stream for package reading.
type StreamInput struct {
	Root            string
	Header          StreamHeader
	MainLanguageTag string
	FlowCandidates  []*FlowCandidate
	ThinSpaces      map[KernSlot]ThinSpaceCandidate
	FlowOccurrences []FlowOccurrence
	MathOccurrences []MathOccurrenceRecord
	References      []*ReferenceRecord
	Formulas        []*FormulaCandidate
	Fragments       []*MathFragment
	Maths           []MathRecord
	Symbols         []*SymbolCandidate
	Contexts        []ContextRecord
	Labels          []*LabelRecord
	TableAnchors    []TableAnchor
	// AnchorPages is the physical page of the PDF destination of each starred anchor a heading label carries, and of the anchor that the
	// heading with the label's number has where the PDF holds one.
	AnchorPages map[string]int64
	Diagnostics []*DiagnosticRecord
	SlotFacts   []SlotFactRecord
	// Behind are the printed flow items FlowOccurrences leaves out: the words printed behind code (Page is 0).
	Behind   map[SlotKey]bool
	FlowRows []FlowRowRecord
	// LineLevels is the indent level of the printed line each flow item starts (a tabbing line; Page is 0).
	LineLevels map[SlotKey]int
	// LineJoins maps each flow owner of a multi-part tabbing row to its row's id (tabbing.go).
	LineJoins map[int64]int
	// LineTabs is the width in indent steps (each 2 em) of the tab stop before a further part of a tabbing row (Page is 0).
	LineTabs map[SlotKey]int
	// CodeIndents is the columns the code of a listing's line is indented by, by the flow item it starts at (Page is 0).
	CodeIndents map[SlotKey]int64
	// CodeBlanks is how many blank lines the author typed before the line of code that starts at a flow item (Page is 0).
	CodeBlanks map[SlotKey]int
	// CodeStarts and CodeEnds are the rows of numbered code, by the flow item each starts at or follows, and CodeLabels the
	// labels that name such a row by its number (coderows.go).
	CodeStarts, CodeEnds CodeRows
	CodeLabels           []CodeLabel
	// LineOwners are the flow owners of tabbing lines.
	LineOwners         map[int64]bool
	PageNumbers        []PageNumberRecord
	HeadingContexts    []HeadingContextRecord
	TheoremContexts    []TheoremContextRecord
	Candidates         []CandidateRecord
	RichTablePresences []RichTablePresenceRecord
	RichTableCaptions  []RichTableCaptionRecord
	End                EndRecord
	ExternalLinks      map[int64]*ExternalLink
	HeadingNumbers     map[string]evidence.Printed
	PageFacts          map[string]evidence.Printed
	ContextBoxes       map[int64]int64
	roleFacts          map[string][]*DiagnosticRecord
	structure          structure.StreamInput
	structureErr       error
	styles             *styleCatalog
	media              *readingMedia
	// tasks: the items of the package tasks (itemhome.go), nil without any.
	tasks *taskHomes
	// paragraphs: the contexts of paragraphs, built once (boxedformula.go).
	paragraphs map[any]bool
	// records are the collector input to the area decoders.
	records []map[string]any
}

// MathRetention is the math retention report passed to Evidence.
type MathRetention struct {
	Status      string
	Occurrences []RetentionOccurrence
}

// RetentionOccurrence is one occurrence entry in MathRetention.
type RetentionOccurrence struct {
	ID        any
	Formula   any
	Fragments []any
}

// PageProof is the independent PDF page count proof.
type PageProof struct {
	Present          bool
	ValidKeys        bool
	Pages            any
	PDFSHA256        string
	HasPDFSHA256     bool
	HasStage         bool
	StageExit        any
	StageTimeout     any
	HasHelper        bool
	HelperValidKeys  bool
	HelperAllStrings bool
	HelperSHA256     string
	HelperVersion    string
}

// SpanOrigin records a span's table origin.
type SpanOrigin struct {
	Table           any
	HasTable        bool
	Cell            any
	HasCell         bool
	Copy            int64
	HasCopy         bool
	ParagraphStart  bool
	CaptionStart    any
	HasCaptionStart bool
	LineIndentSP    int64
	HasLineIndent   bool
}

// FormulaLink is the link attached to a math span set wholly inside a \hyperref.
type FormulaLink struct {
	Target          any
	TargetBlock     any
	HasTargetBlock  bool
	TargetRow       any
	HasTargetRow    bool
	TargetPageTotal any
	HasPageTotal    bool
}

// Span is one inline span of a reading block.
type Span struct {
	Type            string
	ID              string
	Text            string
	HasText         bool
	LineBreak       bool
	Style           *StyleValue
	Color           string
	Lang            string
	GlyphName       string
	HasGlyphName    bool
	Decoration      string
	HasDecoration   bool
	Script          string
	HasScript       bool
	Citation        Citation
	ExternalLink    any
	HasExternalLink bool
	// Use marks the reference spans and linked formulas of a use printed in several pieces.
	Use any
	// math
	Occurrence any
	Formula    any
	Display    bool
	Link       *FormulaLink
	// reference
	MathTextBox string
	// Page marks a reference that prints a page: its name says no kind, and inside a formula it gets no link.
	Page            bool
	Reference       any
	Target          any
	TargetBlock     any
	HasTargetBlock  bool
	TargetRow       any
	HasTargetRow    bool
	TargetPageTotal any
	HasPageTotal    bool
	// note_reference / note_number
	Mark any
	Note any
	// symbol
	Symbol any
	Name   any
	Image  *Span
	// rule
	WidthSP       any
	HeightSP      any
	DepthSP       any
	MarginLeftSP  any
	MarginRightSP any
	HasMargins    bool
	// rendered_graphic / image / table_grid
	RegionSP        []any
	GraphicImage    *media.ImageSpan
	RenderedGraphic *media.RenderedSpan
	Raw             map[string]any
	noteProjection  *notes.Span
	tableProjection *tables.Span
}

// ItemMarker is a drawn list item marker (beamer square/ball).
type ItemMarker struct {
	Shape    string
	Color    any
	HasColor bool
}

// Block is one reading block.
type Block struct {
	ID            string
	Type          string
	Owner         any
	Entity        any
	Pages         []any
	Content       []*Span
	TitleSpans    int64
	HasTitleSpans bool
	// TitleEntity is the run-in heading context that set the title, when it differs from the
	// block's entity (a title set by inline math in another context's paragraph).
	TitleEntity    any
	HasTitleEntity bool
	ItemMarker     *ItemMarker
}

// Target is one resolved \label target or the document page total.
type Target struct {
	record         *LabelRecord // label used to resolve the block, before table projection
	GridID, CellID string
	Kind           string
	Label          any
	Number         string
	Block          any
	Anchor         any
	Row            any
	HasRow         bool
	Count          any
	PDFSHA256      any
	Printed        *PrintedValue
}

// MathRow is one row of a multi-row display formula.
type MathRow struct {
	ID         string
	Occurrence any
	Formula    any
	Index      int64
	MathMLPath string
	Tag        any
}

// MathReferenceEntry holds the reference spans printed inside one formula occurrence.
type MathReferenceEntry struct {
	Occurrence any
	Content    []*Span
	math       *Span // An enclosing link already on the formula takes precedence.
	inline     bool  // Set in running text, not a display or a display's cell.
}

// MathContinuation pairs a multline's lead occurrence with its continuing occurrences.
type MathContinuation struct {
	Occurrence any
	Rows       []any
}

// Diagnostic is one reading diagnostic emitted in the report.
type Diagnostic struct {
	Code      string
	Block     any
	Owner     any
	Slot      any
	Table     any
	HasTable  bool
	Formula   any
	Label     any
	Reference any
	Target    any
	Name      string
	HasName   bool
	Href      any
	Reason    any
	Nodes     int64
	HasNodes  bool
	Page      any
	HasPage   bool
	Line      any
	HasLine   bool
	Printed   string
	HasPrint  bool
	Pages     []any
	Marker    string
	HasMarker bool
	FrontMark bool
	Float     any
	Formulas  int64
	HasForms  bool
	Lists     int64
	HasLists  bool
	Labels    int64
	HasLabels bool
	List      any
	Role      string
	Items     int64
	Picture   string
	Text      string
	Raw       map[string]any

	feature         string
	context         any
	tableDiagnostic *tables.Diagnostic
	noteDiagnostic  *notes.Diagnostic
}

// NotesReport is the notes projection report produced by the notes area.
type NotesReport struct {
	Diagnostics []*Diagnostic
	NoteBlocks  [][]*Block
	result      notes.Report
	blocks      []*Block
	styles      notes.StyleRecords
}

// Report is the result of the reading pass.
type Report struct {
	Status              string
	Blocks              []*Block
	Targets             []*Target
	MathRows            []*MathRow
	TaggedFormulas      []any
	MergedTagFormulas   []any
	TagOccurrences      []RetentionOccurrence
	Structure           *structure.Result
	DiscardedReferences []any
	DiscardedSymbols    []any
	Diagnostics         []*Diagnostic
	Notes               *NotesReport
	HasNotes            bool
	NestedMath          []any
	MathContinuations   []MathContinuation
	MathReferences      []*MathReferenceEntry
}

func readHeadingsTyped(r areas.HeadingsReader, tree []printtree.Entity) areas.Headings {
	if r == nil {
		return areas.NoHeadings{}
	}
	return r(tree)
}

func readListsTyped(r areas.ListsReader, tree []printtree.Entity, boxes map[int64]int64) areas.Lists {
	if r == nil {
		return areas.NoLists{}
	}
	return r(tree, boxes)
}

func readFormulasTyped(r areas.FormulasReader, tree []printtree.Entity, boxes map[int64]int64) areas.Formulas {
	if r == nil {
		return areas.NoFormulas{}
	}
	return r(tree, boxes)
}

func readFloatsTyped(r areas.FloatsReader, tree []printtree.Entity, boxes map[int64]int64) areas.Floats {
	if r == nil {
		return areas.NoFloats{}
	}
	return r(tree, boxes)
}

func sameStyle(a, b *StyleValue) bool {
	if a == nil || b == nil {
		return a == b
	}
	if a.raw == nil && b.raw == nil {
		return a.style == b.style
	}
	return equalValues(a.record(), b.record())
}

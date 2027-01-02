package papersource

import (
	"github.com/sarielhp/relatex/internal/frontpage"
	"github.com/sarielhp/relatex/internal/printtree"
	"github.com/sarielhp/relatex/internal/reading"
)

// SelectedPaper holds the typed fields decoded from selected-paper.json.
type SelectedPaper struct {
	ID           string
	HasID        bool
	Draw         int64
	HasDraw      bool
	SelectedMain string
	ZipSHA256    string
}

// ProbeReport holds the typed fields decoded from probe.json.
type ProbeReport struct {
	ID              string
	HasID           bool
	Draw            int64
	HasDraw         bool
	Results         map[string]StrategyResult
	Compatibility   []CompatibilityEntry
	IpeGraphics     []IpeGraphic
	HookFallbacks   []HookFallback
	ReencodedInputs []ReencodedInput
	GeneratedFonts  []string
}

// StrategyResult holds one build strategy's pass summary from probe.json.
type StrategyResult struct {
	Passes         int64
	HasPasses      bool
	SettlingErrors []string
}

// CompatibilityEntry records one compatibility shim used during the build.
type CompatibilityEntry struct {
	Shim  string
	Cause string
}

// IpeGraphic records one .ipe graphic handled by the engine.
type IpeGraphic struct {
	Path string
	How  string
}

// HookFallback records a collector hook class that crashed and was disabled.
type HookFallback struct {
	Class string
	Cause string
	Lost  []string
}

// ReencodedInput records a legacy-encoded source file re-encoded to UTF-8.
type ReencodedInput struct {
	Path         string
	Encoding     string
	SHA256       string
	ReencodedSHA string
}

// PassStage holds one pass's stage receipt decoded from pass-N-stage.json.
type PassStage struct {
	Exit       int64
	HasExit    bool
	Timeout    bool
	HasTimeout bool
	HasSignal  bool
	Settled    bool
}

// StreamHeader holds the typed fields of a stream's header record.
type StreamHeader struct {
	Adapter       string
	Input         string
	Pass          int64
	HasPass       bool
	HasPageTotals bool
	HasExtLinks   bool
	HasRoles      bool
	HasPrinted    bool
}

// PageCountProof holds the physical PDF page count proof.
type PageCountProof struct {
	Pages int64
	Raw   any
}

// MathOccurrence records one formula occurrence from math_retention.
type MathOccurrence struct {
	ID      string
	Formula int64
	Pages   []int64
}

// ReadingBlockView holds the reading block fields needed by papersource passes.
type ReadingBlockView struct {
	ID     string
	Entity int64
	Pages  []int64
}

// ReadingNoteView holds one note's reading blocks and structure entity IDs.
type ReadingNoteView struct {
	ID        int64
	Blocks    []ReadingBlockView
	Structure []int64
}

// MathContinuationView maps a multline display's lead occurrence to its continuing rows.
type MathContinuationView struct {
	Occurrence string
	Rows       []string
}

// ReadingView holds the typed reading report summary consumed by papersource.
type ReadingView struct {
	Blocks            []ReadingBlockView
	Structure         []int64
	Notes             []ReadingNoteView
	MathContinuations []MathContinuationView
}

// OwnerFlowItem is one flow item inside an OwnerStreamRecord.
type OwnerFlowItem struct {
	Type string
	Text string
	// Of a formula: its number, and which of its parts the item is.
	Formula, Position int64
	Symbol            int64
	HasSymbol         bool
	Tag               bool
	NoteMark          int64
	HasNoteMark       bool
	Box               *ownerSymbolBox
}

// ownerSymbolBox holds the rule geometry recorded on a drawn symbol flow item.
type ownerSymbolBox struct {
	Width, Height, Depth, Rules int64
}

// OwnerStreamRecord holds the typed stream fields read by glyph owner hints.
type OwnerStreamRecord struct {
	Code      string
	Kind      string
	Type      string
	Name      string
	Group     string
	Owner     int64
	Slot      int64
	Page      int64
	HasOwner  bool
	HasSlot   bool
	HasPage   bool
	Symbol    int64
	HasSymbol bool
	BoxEntity int64
	Items     []OwnerFlowItem
	Formula   int64  // of a math record
	Place     string // of a math record: where its source is (formulaPlaces)
	Parent    int64  // of a context: the one it was opened in, the entity of the context being the owner
	Context   int64  // of a flow candidate: the context it was set in
	First     int64  // of an occurrence: the glyphs of a candidate printed next, by their number in it (the candidate being the owner)
	Last      int64  // of an occurrence, and of a candidate: how many glyphs it has
	Behind    bool   // of a range: the paragraph before it is recorded after its beginning
}

// PrintedShadowReport holds one shadow comparison's diagnostic summary and disagreements.
type PrintedShadowReport struct {
	Message       string
	Code          string
	Disagreements []reading.Disagreement
}

// FrontSummary holds the typed frontmatter fields read by frontemails checks.
type FrontSummary struct {
	Title             string
	Authors           []frontpage.Author
	AbstractBlocks    []string
	HasAbstractBlocks bool
}

// StreamInspection holds the typed stream inspection results for Document.
type StreamInspection struct {
	Header        StreamHeader
	Tree          []printtree.Entity
	Reading       ReadingView
	SlotBlocks    map[reading.SlotKey]string
	FlowBlocks    map[reading.SlotKey]string
	Occurrences   []MathOccurrence
	OwnerStream   []OwnerStreamRecord
	PageLabels    map[int64]string
	LabelAnchors  map[string]string // the destination in the PDF of each label
	Shadows       []PrintedShadowReport
	TitleNotes    []string
	RoleTitle     []*reading.DiagnosticRecord
	RoleAbstract  []*reading.DiagnosticRecord
	InspectionSHA string
	record        inspectionRecord
	records       []map[string]any
	contextBoxes  map[int64]int64
}

// ChapterHeading records the PDF page where one part or chapter begins.
type ChapterHeading struct {
	Node    string
	Counter string
	Page    int64
}

// ChapterPages is the typed representation of chapter-pages.json.
type ChapterPages struct {
	SchemaVersion string
	Headings      []ChapterHeading
}

// PageEntry records the reading node where one PDF page begins. TextOffset and Word say where
// in that node's text the page begins (rune offset and the word there), 0 and "" for a page that
// begins at the node's start or whose start no glyph alignment proves (pageoffsets.go). Before
// names a descendant element of the node (a formula) the page begins at instead: its marker
// stands immediately before that element, while TextOffset and Word still say where the node's
// own text resumes after it.
type PageEntry struct {
	Page       int64
	Label      string
	Node       string
	TextOffset int64
	Word       string
	Before     string
	// Split: Before is a formula TeX broke across the previous page and this one.
	Split bool
	// Float: the page holds only floats set inside a running paragraph (pagefloat.go).
	Float bool
	// Inside is the paragraph the page's text offset is in, when it is not Node.
	Inside string
}

// PageList is the typed representation of page-list.json.
type PageList struct {
	SchemaVersion string
	Labels        string
	Pages         []PageEntry
}

// ConsumerProvenance identifies the consumer version and file manifest in provenance.json.
type ConsumerProvenance struct {
	Version string
	Files   any
}

// Provenance is the typed representation of provenance.json.
type Provenance struct {
	ID                     string
	Draw                   int64
	Qualified              bool
	ArtifactManifestSHA256 string
	StreamSHA256           string
	InspectionSHA256       string
	InputSHA256            string
	ArchiveSHA256          string
	PDFPageCount           any
	TablePaintDirectory    *string
	SourceFontsDirectory   *string
	TextPaintDirectory     *string
	Producer               any
	Consumer               ConsumerProvenance
	Scope                  string
}

// ReconcileResult is the typed summary returned by Reconcile.
type ReconcileResult struct {
	Nodes     int64
	Qualified bool
}

// NodeFlowProvenance holds the TeX-time provenance fields attached to one document node.
type NodeFlowProvenance struct {
	Flow       [][3]int64
	HasFlow    bool
	Entity     int64
	HasEntity  bool
	Formula    int64
	HasFormula bool
}

// AuthorMathReason counts unverified author-math formulas sharing one reason code.
type AuthorMathReason struct {
	Reason string
	Count  int
}

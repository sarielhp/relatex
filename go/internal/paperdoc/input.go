package paperdoc

// The typed input of paperdoc (architecture step F2): the reading fields the document is built
// from. The builder reads only these typed structs; raw inspection maps are decoded in boundary.go.

import (
	"cmp"
	"slices"

	"github.com/sarielhp/relatex/internal/areas"
	"github.com/sarielhp/relatex/internal/authorhints"
	"github.com/sarielhp/relatex/internal/bookindex"
	"github.com/sarielhp/relatex/internal/diagnostics"
	"github.com/sarielhp/relatex/internal/extlinks"
	"github.com/sarielhp/relatex/internal/frontpage"
	"github.com/sarielhp/relatex/internal/language"
	"github.com/sarielhp/relatex/internal/mediamodel"
	"github.com/sarielhp/relatex/internal/sourcealt"
)

// BuildInput is the complete typed input to BuildTyped.
type BuildInput struct {
	// Root is the repository root the build reads its language profile from; empty uses the shared
	// table root.
	Root                 string
	Reading              *readingIn
	Semantics            map[string]*Semantics
	Identity             Identity
	Assets               *AssetsIn
	Floats               areas.Floats
	FloatFrames          []FloatFrameIn
	Captions             []CaptionIn
	Equations            []EquationContextIn
	MathDefinitions      map[int64][]string
	MathOccurrences      []MathOccurrenceIn
	MathRetention        MathRetentionIn
	Citations            *CitationInput
	CitationDegraded     string
	HasCitationEvents    bool
	LanguageRecords      []language.Record
	DrawnTitleCount      int
	PageGeometry         *PageGeometry
	PageNumbers          map[int64]string
	RoleLayout           []frontpage.RoleLayoutPage
	RoleMarkFormulas     map[int64]bool
	Alternatives         *sourcealt.Evidence
	BookIndexBlocks      []bookindex.BlockInput
	BookIndexRows        []bookindex.StreamRow
	Diagnostics          *diagnostics.Diagnostics
	Hints                *authorhints.Hints
	ProjectExternalLinks func(doc *Document, uid func(scope string, key any) string) (*extlinks.Graph, error)
}

// AssetsIn holds the asset inventory status and entries keyed by SHA-256 digest.
type AssetsIn = mediamodel.Inventory

// FloatFrameIn is one float context record.
type FloatFrameIn struct {
	Entity    int64
	Seq       int64
	Parent    any
	Source    string
	Category  string
	WidthSP   *int64
	HeightSP  *int64
	Placement *string
}

// CaptionIn is one caption context record.
type CaptionIn struct {
	Entity   int64
	Float    int64
	Seq      int64
	Parent   any
	Source   string
	Numbered bool
	// Sub is the 1-based number of the subfigure the caption is set in (the caption/panel record), 0 for a caption outside a subfigure.
	Sub int64
}

// EquationContextIn is one display equation context record.
type EquationContextIn struct {
	Entity int64
}

// MathOccurrenceIn is one formula occurrence from math_retention.
type MathOccurrenceIn struct {
	ID      string
	Formula int64
}

// MathRetentionIn is the math_retention status and diagnostics.
type MathRetentionIn struct {
	Status      string
	Diagnostics []MathRetentionDiagIn
	RawDiags    []any
}

// MathRetentionDiagIn is one diagnostic row inside math_retention.
type MathRetentionDiagIn struct {
	Code     string
	Formulas []any
}

// CitationWarningIn is one warning entry in citation_retention.
type CitationWarningIn struct {
	Code         string
	Citation     int64 // of a key that leads nowhere; else 0
	Key          string
	Recorded     string
	Bibliography string
}

// CitationInput is the verified citation_retention input before projection.
type CitationInput struct {
	Status           string
	DiagnosticsCount int
	Warnings         []CitationWarningIn
	Entries          []CitationEntry
	Calls            []CitationCall
	Links            []CitationLink
}

// DegradationRow is one degradable reading diagnostic record.
type DegradationRow struct {
	Code         string
	Table        any
	Page         any
	Block        any
	Name         *string
	Label        any
	Target       any
	Reference    any
	Printed      any
	Pages        []any
	Reason       any
	HasReason    bool
	Image        *string
	Environment  any
	Contexts     []any
	Counter      any
	File         any
	Line         any
	Href         any
	Cell         any
	Row          any
	Column       any
	Columns      []any
	Kept         any
	Rowspan      any
	PrintedRow   any
	RuleAfter    any
	HasRuleAfter bool
	Role         any
	List         any
	Items        any
	Picture      any
	Text         any
	Hook         any
	Marker       *string
	FrontMark    bool
}

// readingIn is the inspection's reading.
type readingIn struct {
	verified       bool
	blocks         []*blockIn
	structure      *structureIn
	notesVerified  bool
	notesDetail    any
	notes          []*noteIn
	targets        []*targetIn
	diagnostics    []DegradationRow
	mathRows       []*mathRowIn
	mathReferences []mathReferenceIn
	continuations  []continuationIn
	nestedMath     map[string]bool
	taggedFormulas map[string]bool
	mergedTags     map[string]bool
	mathColors     formulaColors
}

// blockIn is one reading block.
type blockIn struct {
	id, kind   string
	entity     int64
	titleSpans *int64
	// titleEntity is the run-in heading context that set the title, when it is not the block's.
	titleEntity *int64
	marker      *Marker
	content     []*spanIn
}

// titleEntityOrEntity is the entity whose semantics the block carries: the run-in heading's when
// its title was set in another context's paragraph, else the block's own.
func (b *blockIn) titleEntityOrEntity() int64 {
	if b.titleEntity != nil {
		return *b.titleEntity
	}
	return b.entity
}

// structureIn is a structure tree: its nodes by id.
type structureIn struct {
	verified  bool
	nodes     []*structureNodeIn
	displaced int
}

type structureNodeIn struct {
	id        int64
	role      string
	continues *int64
	content   []structureItemIn
}

// structureItemIn is a block (block set) or a nested structure.
type structureItemIn struct {
	block     *string
	structure int64
}

type noteIn struct {
	id, entity, parent int64
	number             string
	noteKind           NoteKind
	isTitleNote        bool
	blocks             []*blockIn
	structure          *structureIn
	labels             []noteLabelIn
	callsites          []Callsite
}

type noteLabelIn struct {
	text, block string
	style       *Style
	hasStyle    bool
	occurrence  *string
}

// targetIn is a \label's target: a block or formula row, or the document's page total.
type targetIn struct {
	label, number, grid, cell string
	counter                   string
	block, row, kind          *string
	anchor, pdfSHA            *string
	count                     *int64
}

type mathRowIn struct {
	id, occurrence, mathmlPath string
	index                      int64
	tag                        *string
}

type mathReferenceIn struct {
	occurrence string
	content    []*spanIn
}

type continuationIn struct {
	occurrence string
	rows       []string
}

// spanIn is one reading span; which fields are set depends on its kind.
type spanIn struct {
	use                                *int64
	kind, id                           string
	text                               *string
	style                              *Style
	hasStyle, hasDepth                 bool
	color, lang, glyphName, decoration *string
	script                             *string
	lineBreak, display                 bool
	citation, citationLink, entry      *int64
	externalLink                       *int64
	// math: its occurrence and the \hyperref around it; reference: its label, reference and resolved target.
	occurrence  string
	link        *spanIn
	target      *string
	mathTextBox *string
	page        *string
	reference   any
	resolved    resolvedIn
	note        *int64
	// symbol
	name  *string
	image *spanIn
	// image
	sha256                     string
	widthSP, heightSP, depthSP any
	placement                  map[string]any
	filename                   *string
	graphicUse, rendered       any
	isRendered                 bool
	// rule
	rule *Span
	grid *gridIn
}

// resolvedIn is where a reference resolved: a block, a formula row or the page total (none: unresolved).
type resolvedIn struct {
	block, row, pageTotal *string
}

// gridIn is a table grid: a rich one's shape, cells, their content and cell blocks; another kept as it is.
type gridIn struct {
	shape *Grid
	cells []*cellIn
}

type cellIn struct {
	shape     *Cell
	id        any
	content   []*spanIn
	blocks    []*cellBlockIn
	hasBlocks bool
}

// cellBlockIn is a block inside a rich cell (tablemodel's cell blocks).
type cellBlockIn struct {
	kind     string
	span     any
	list     *string
	caption  *int64
	children []*cellBlockIn
}

// optionalValue is an optional string as a JSON value (nil when absent).
func optionalValue(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}

// deepInput is inline.Deep on reading spans: every span, a symbol's image, then the content of each rich cell in
// row and column order.
func deepInput(content []*spanIn) []*spanIn {
	result := []*spanIn{}
	for _, span := range content {
		result = append(result, span)
		if span.kind == "symbol" && span.image != nil {
			result = append(result, span.image)
		}
		if span.kind != "table_grid" || !span.grid.shape.Rich() {
			continue
		}
		cells := slices.Clone(span.grid.cells)
		slices.SortStableFunc(cells, func(x, y *cellIn) int {
			if order := cmp.Compare(intOr(x.shape.Row), intOr(y.shape.Row)); order != 0 {
				return order
			}
			return cmp.Compare(intOr(x.shape.Column), intOr(y.shape.Column))
		})
		for _, cell := range cells {
			result = append(result, deepInput(cell.content)...)
		}
	}
	return result
}

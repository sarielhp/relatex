package tables

import (
	"github.com/sarielhp/relatex/internal/stylemodel"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

// Typed domain model for area/tables (architecture step F2): the records, spans, blocks,
// origins, diagnostics, targets and grids the classic and rich table projections work on.
// The boundary adapters retain wire-only extension fields for publication.

// SpanOrigin records where a reading span was set inside a table.
type SpanOrigin struct {
	Table           any
	HasTable        bool
	Cell            any
	HasCell         bool
	Copy            any
	HasCopy         bool
	ParagraphStart  bool
	CaptionStart    any
	HasCaptionStart bool
	LineIndentSP    int64
	HasLineIndent   bool
}

// Span is one inline span of a reading block or a table cell.
type Span struct {
	Type           string
	ID             string
	Text           string
	HasText        bool
	LineBreak      bool
	HasLineBreak   bool
	Occurrence     any
	TargetBlock    any
	HasTargetBlock bool
	StyleSizeSP    float64
	style          *stylemodel.Style
	HasStyle       bool
	Grid           *RichGrid
	ClassicGrid    *ClassicGrid
	// Published supplies fields from the originating span for comparisons and serialization.
	Published func() map[string]any
	// Raw holds the original map fields for spans decoded at the boundary so fields owned by
	// other packages (style, citation, external_link, image metadata, etc.) round-trip verbatim.
	Raw map[string]any
}

func (s *Span) publishedFields() map[string]any {
	if s.Published != nil {
		return s.Published()
	}
	return s.Raw
}

// Clone copies the span and gives it its own decoded record for editing. Its grids
// and the fields of its Published callback are copied into storage the clone owns.
func (s *Span) Clone() *Span {
	if s == nil {
		return nil
	}
	cp := *s
	cp.Raw = nil
	if fields := s.publishedFields(); fields != nil {
		cp.Raw = cloneRecord(fields)
	}
	cp.Published = nil
	cp.Grid = cloneRichGrid(s.Grid)
	cp.ClassicGrid = cloneClassicGrid(s.ClassicGrid)
	return &cp
}

func cloneRichGrid(grid *RichGrid) *RichGrid {
	if grid == nil {
		return nil
	}
	return decodeObject[RichGrid](cloneRecord(encodeObject(grid)))
}

func cloneClassicGrid(grid *ClassicGrid) *ClassicGrid {
	if grid == nil {
		return nil
	}
	return decodeObject[ClassicGrid](cloneRecord(encodeObject(grid)))
}

// Block is one reading block.
type Block struct {
	ID        string
	HasID     bool
	Owner     any
	HasOwner  bool
	Entity    int64
	HasEntity bool
	Pages     []any
	HasPages  bool
	Content   []*Span
	// Display is a block of one displayed formula.
	Display bool
}

// Target is one resolved label target whose block may be rewritten when a rich table merges blocks.
type Target struct {
	Block any
}

// Diagnostic is one reading or table diagnostic.
type Diagnostic struct {
	Code       string
	Source     string
	Reason     string
	Table      any
	HasTable   bool
	Cell       any
	Row        any
	Column     any
	Rowspan    any
	Kept       any
	PrintedRow any
	RuleAfter  any
	Columns    []any
	Owner      any
	Slot       any
	Block      any
	Page       any
	Width      any
	Height     any
	Depth      any
	BoxHeight  any
	BoxDepth   any
	BoxKind    string
	Raw        map[string]any
}

// FlowOwner is a flow_candidate record.
type FlowOwner struct {
	Seq   any
	Owner any
	Items []FlowItem
}

// FlowItem is one item of a flow_candidate record.
type FlowItem struct {
	Type                  string
	Text                  string
	HasText               bool
	Space                 string
	HasSpace              bool
	Style                 any
	HasStyle              bool
	Table                 any
	HasTable              bool
	TableCell             any
	HasTableCell          bool
	OnlyTextFields        bool
	textInput, spaceInput flowField
}

// ContextNode is one structural context record.
type ContextNode struct {
	Entity    int64
	Parent    int64
	HasParent bool
	Role      string
}

// RulePaint is one rule_paint diagnostic record.
type RulePaint struct {
	Owner any
	Slot  any
	Color string
}

// CellDecl is one declared rich table cell (rich_table, type cell).
type CellDecl struct {
	ID            any
	Table         any
	Row           any
	Column        any
	Kind          string
	HasKind       bool
	Colspan       any
	Rowspan       any
	VerticalAlign any
	PaddingSP     any
}

// CellRun is a flow-item range [First, Last] of an owner inside a native cell.
type CellRun struct {
	Owner any
	First any
	Last  any
	recordFields
}

// NativeRowCell is one cell entry inside a native rich_table row snapshot.
type NativeRowCell struct {
	Cell          any
	Left          any
	HasLeft       bool
	Width         any
	HasWidth      bool
	Height        any
	Depth         any
	FontSize      any
	Borders       []*classicVerticalBorder
	Glyphs        any
	HasGlyphs     bool
	Rules         any
	HasRules      bool
	UnownedGlyphs any
	UnownedRules  any
	LayoutGlyphs  any
	GraphicInk    any
	Graphics      any
	Runs          []CellRun
	HasRuns       bool
	recordFields
}

// NativeRow is one rich_table row snapshot.
type NativeRow struct {
	Table       any
	Page        any
	LogicalRow  any
	Preamble    any
	HasPreamble bool
	OriginSP    []any
	Width       any
	Height      any
	Depth       any
	BlankFills  int64
	Noalign     bool
	Cells       []*NativeRowCell
	RowIndex    *int64
	inFragment  bool
	recordFields
}

// NativeRule is one rich_table event of type rule.
type NativeRule struct {
	Table        any
	Page         any
	InRow        any
	HasInRow     bool
	Cell         any
	HasCell      bool
	Color        string
	HasColor     bool
	Owner        any
	HasOwner     bool
	Slot         any
	HasSlot      bool
	Width        any
	Height       any
	Depth        any
	BoxHeight    any
	BoxDepth     any
	BoxKind      any
	NativeLeader any
	RuleStyle    string
	DashSP       any
	GapSP        any
	Math         any
	RectSP       []any
	recordFields
}

// NativeGlyph is one glyph entry in a rich_table glyphs event.
type NativeGlyph struct {
	Cell       any
	Text       string
	SizeSP     any
	BaselineSP []any
	WidthSP    any
	HasWidth   bool
	// decodedNull marks a glyph the collector published as an explicit null, so it
	// serializes as null again while directly constructed glyphs serialize their fields.
	decodedNull bool
	recordFields
}

// NativeFragment is one page fragment in a RichGrid's native_fragments.
type NativeFragment struct {
	Page   any
	Rows   []*NativeRow
	Glyphs []NativeGlyph
	Rules  []*NativeRule
	recordFields
}

// PresenceCounts is the counts object of a rich_table presence event.
type PresenceCounts struct {
	Glyphs    any
	Rules     any
	RowGlyphs any
	RowRules  any
}

// TablePreambleMeta holds parsed preamble vertical rule counts and rule weights
// emitted on a rich_table preamble record.
type TablePreambleMeta struct {
	Preamble        string
	VRules          []int64
	RuleWidthSP     *int64
	DoubleRuleSepSP *int64
	BooktabsRules   *tablemodel.BooktabsRules
}

// RichEvent is one of the collector's rich_table records.
type RichEvent struct {
	Type              string
	Source            string
	Table             any
	Page              any
	Cell              any
	HasCell           bool
	Role              any
	Cells             []any
	Parent            any
	Rows              string
	HasRows           bool
	rowsValue         any
	Counts            *PresenceCounts
	CellDecl          *CellDecl
	MalformedCell     bool
	RowSnapshot       *NativeRow
	Rule              *NativeRule
	PreambleMeta      *TablePreambleMeta
	Glyphs            []NativeGlyph
	glyphsOutsideList int
	invalidGlyphs     string
}

// CellListItem is one item range inside a CellList.
type CellListItem struct {
	Entity int64
	Start  int64
	End    int64
	recordFields
}

// CellList is one list inside a rich table cell.
type CellList struct {
	Type    string
	Entity  int64
	Item    int64
	HasItem bool
	Items   []*CellListItem
	recordFields
}

// CellBlock is one block node inside a rich table cell.
type CellBlock struct {
	Type       string
	Start      int64
	End        int64
	List       string
	Caption    any
	HasCaption bool
	Children   []*CellBlock
	recordFields
}

// GridCell is one cell of a RichGrid.
type GridCell struct {
	ID              string
	Row             int64
	Column          int64
	Rowspan         int64
	Colspan         int64
	Alignment       string
	DecimalFraction *string
	VerticalAlign   any
	WidthSP         any
	HeightSP        any
	DepthSP         any
	SourceCell      any
	HasSourceCell   bool
	Wrap            bool
	PaddingSP       any
	Role            string
	Fill            string
	Content         []*Span
	Lists           []*CellList
	Blocks          []*CellBlock
	recordFields
}

// RichGrid is a table-2 rich table grid.
type RichGrid struct {
	SchemaVersion      string
	RowCount           int64
	ColumnCount        int64
	Cells              []*GridCell
	ColumnWidthsSP     []any
	HasColumnWidths    bool
	WidthSP            any
	HasWidthSP         bool
	NativeFragments    []*NativeFragment
	NativeTable        any
	SourceVersion      string
	Sections           map[string][]any
	HasSections        bool
	NativePreamble     any
	HasNativePreamble  bool
	VRules             []int64
	RuleWidthSP        *int64
	DoubleRuleSepSP    *int64
	BooktabsRules      *tablemodel.BooktabsRules
	BodyRows           []any
	HeaderRows         []any
	FooterRows         []any
	DeclaredHeaderRows []any
	recordFields
}

// ClassicSnapshotEvent is a table record of type snapshot.
type ClassicSnapshotEvent struct {
	Seq            any
	Source         string
	Page           any
	ValidKeys      bool
	SnapshotID     any
	SnapshotHasPre bool
	snapshot       classicSnapshot
	snapshotError  error
}

// ClassicPresenceEvent is a table record of type presence.
type ClassicPresenceEvent struct {
	Source    string
	Page      any
	Table     any
	Glyphs    any
	Rules     any
	ValidKeys bool
}

// ClassicStyleAdapter supplies text-style resolution for classic table grids.
type ClassicStyleAdapter interface {
	OwnerFallbackFontID(owner any) (any, bool)
	TextRuns(items []FlowItem, trim bool) []*Span
}

// ClassicInput is the typed input to ProjectTyped.
type ClassicInput struct {
	Root            string
	Tables01Enabled bool
	Snapshots       []ClassicSnapshotEvent
	Presences       []ClassicPresenceEvent
	FlowOwners      []FlowOwner
	Blocks          []*Block
	Diagnostics     []*Diagnostic
	Styles          ClassicStyleAdapter
}

// ClassicOutput is the typed result of ProjectTyped.
type ClassicOutput struct {
	Blocks      []*Block
	Diagnostics []*Diagnostic
}

// RichInput is the typed input to ProjectRichTyped.
type RichInput struct {
	Root            string
	Tables02Enabled bool
	Events          []RichEvent
	FlowOwners      []FlowOwner
	ReadOwners      []any
	Contexts        []ContextNode
	RulePaints      []RulePaint
	Blocks          []*Block
	Origins         map[*Span]*SpanOrigin
	Diagnostics     []*Diagnostic
	Targets         []*Target
}

// RichOutput is the typed result of ProjectRichTyped.
type RichOutput struct {
	Blocks      []*Block
	Diagnostics []*Diagnostic
	Targets     []*Target
	DroppedMath []any
	Projected   bool
}

package tablemodel

import (
	"fmt"

	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/stylemodel"
)

// ModelError is a table model validation or lookup failure.
type ModelError struct {
	Message string
	Lookup  bool
}

func (e ModelError) Error() string { return e.Message }

func modelError(format string, args ...any) error {
	return ModelError{Message: fmt.Sprintf(format, args...)}
}

func failModel(format string, args ...any) {
	panic(modelError(format, args...))
}

func failLookup(message string) {
	panic(ModelError{Message: message, Lookup: true})
}

func recoverModelError(err *error) {
	handleModelError(recover(), err)
}

func handleModelError(recovered any, err *error) {
	if model, ok := recovered.(ModelError); ok {
		*err = model
		return
	}
	stagefail.Handle(recovered, err)
}

// BooktabsRules holds the compiled booktabs rule weights in scaled points.
type BooktabsRules struct {
	HeavyRuleWidthSP *int64
	LightRuleWidthSP *int64
	CmidRuleWidthSP  *int64
}

// Grid is the typed representation of a rich (table-2) or classic table grid.
type Grid struct {
	SchemaVersion          string
	SourceVersion          string
	NativePreamble         string
	VRules                 []int64
	RuleWidthSP            *int64
	DoubleRuleSepSP        *int64
	BooktabsRules          *BooktabsRules
	RowCount               int64
	HasRowCount            bool
	ColumnCount            int64
	HasColumnCount         bool
	WidthSP                any
	HasWidthSP             bool
	ColumnWidthsSP         []any
	HasColumnWidthsSP      bool
	InvalidColumnWidths    bool
	InvalidColumnWidthsVal any
	Cells                  []*Cell
	NativeFragments        []*NativeFragment
	Sections               map[string][]int64
	HasSections            bool
	RawSections            map[string][]any
	BodyRows               []int64
	HasBodyRows            bool
	RawBodyRows            []any
	HeaderRows             []int64
	HasHeaderRows          bool
	RawHeaderRows          []any
	FooterRows             []int64
	HasFooterRows          bool
	RawFooterRows          []any
	DeclaredHeaderRows     []int64
	RawDeclaredHeaderRows  []any
	AuthorHeaderRows       []int64
	HasAuthorHeaderRows    bool
	RawAuthorHeaderRows    []any
	AuthorHeaderColumns    []int64
	HasAuthorHeaderColumns bool
	RawAuthorHeaderColumns []any
	HorizontalBorders      []HorizontalBorder
	HasHorizontalBorders   bool
	Classic                *ClassicGrid
}

// Cell is one typed cell of a rich table grid.
type Cell struct {
	ID               string
	Row              int64
	Column           int64
	Rowspan          int64
	Colspan          int64
	RowValid         bool
	ColumnValid      bool
	RowspanValid     bool
	ColspanValid     bool
	Alignment        string
	HasAlignment     bool
	VerticalAlign    string
	HasVerticalAlign bool
	Role             string
	HasRole          bool
	DecimalFraction  string
	Fill             string
	HasFill          bool
	FillValid        bool
	WidthSP          any
	HasWidthSP       bool
	HeightSP         any
	HasHeightSP      bool
	DepthSP          any
	HasDepthSP       bool
	PaddingSP        any
	HasPadding       bool
	Wrap             bool
	HasWrap          bool
	SourceCell       any
	HasSourceCell    bool
	Content          []InlineSpan
	ContentValid     bool
	Borders          []VerticalBorder
	ContinuedFrom    string
}

// InlineSpan is one typed inline span inside a table cell.
type InlineSpan struct {
	Type              string
	TypeValid         bool
	Text              string
	TextValid         bool
	ImageLabel        bool
	Grouped           bool // a picture that is silent for the text of its whole figure
	Node              string
	Series            string
	Style             any
	HasStyle          bool
	TypedStyle        stylemodel.Style
	HasTypedStyle     bool
	TypedStyleInvalid bool
	Grid              *Grid
	HasGrid           bool
	GridNonObject     bool
	GridNonObjVal     any
	ExtraKeys         bool
}

// ClassicRun is one text run inside a classic cell.
type ClassicRun struct {
	Text     string
	Style    any
	HasStyle bool
}

// VerticalBorder is one vertical border entry of a classic or native cell.
type VerticalBorder struct {
	X      any
	Width  any
	Height any
	Depth  any
}

// HorizontalBorder is one horizontal border entry of a classic grid.
type HorizontalBorder struct {
	AfterRow any
	Width    any
	Height   any
	Depth    any
}

// NativeFragment is one printed page fragment of a native rich table.
type NativeFragment struct {
	Page           any
	Rows           []*NativeRow
	Rules          []*NativeRule
	NilPlaceholder bool
}

// NativeRow is one printed row of a native table fragment.
type NativeRow struct {
	Row         int64
	RowValid    bool
	Noalign     bool
	OriginSP    []any
	OriginValid bool
	Width       any
	Height      any
	Depth       any
	// TakenSP is the printed height of an empty row whose own the print takes back (takenrows.go), nil for any other.
	TakenSP *float64
	Cells   []NativeCellEntry
}

// NativeCellEntry is one printed cell entry inside a native table row.
type NativeCellEntry struct {
	Cell     any
	Left     any
	Width    any
	Height   any
	Depth    any
	FontSize any
	Borders  []VerticalBorder
}

// NativeRule is one painted rule rectangle inside a native table fragment.
type NativeRule struct {
	RectSP       []any
	RectValid    bool
	Width        any
	Height       any
	Depth        any
	Math         bool
	InRow        bool
	Part         string // the part of a longtable the line was set in: a role of its rows, "" in the body
	NativeLeader bool
	RuleStyle    string
	DashSP       any
	HasDashSP    bool
	GapSP        any
	HasGapSP     bool
	Color        string
}

// RuleLook is the visual style of a rule segment beyond solid black.
type RuleLook struct {
	Style     string
	DashSP    any
	HasDashSP bool
	GapSP     any
	HasGapSP  bool
	LineSP    any
	HasLineSP bool
	Color     string
}

// Empty reports whether the look has no non-default styling attributes.
func (k RuleLook) Empty() bool {
	return k.Style == "" && !k.HasDashSP && !k.HasGapSP && !k.HasLineSP && k.Color == ""
}

// RuleSegment is one border rule segment attached to a cell edge.
type RuleSegment struct {
	ID          string
	Axis        string
	Side        string
	Start       any
	End         any
	ThicknessSP any
	OffsetSP    any
	Look        RuleLook
	AreaFill    bool
}

// ClassicCell is one cell in a classic table projection.
type ClassicCell struct {
	Text       string
	WidthSP    any
	HeightSP   any
	DepthSP    any
	FontSizeSP any
	Borders    []VerticalBorder
	Runs       []ClassicRun
	HasRuns    bool
}

// ClassicGrid is the typed result of ClassicProjectionTyped.
type ClassicGrid struct {
	Preamble          string
	WidthSP           any
	Rows              [][]*ClassicCell
	HorizontalBorders []HorizontalBorder
}

// Table is the typed table model as views read it: normalized grid, rows, and occupancy.
type Table struct {
	Data      *Grid
	Rows      [][]*Cell
	Occupancy [][]string
}

// DisplayRow is one displayed row of a table: a logical row on a page.
type DisplayRow struct {
	Row        int
	Page       any
	Part       int // the column of the page (pagecolumns.go), counted through the table
	Occurrence int
	Role       string
	Cells      []*Cell
}

// CellRect describes the edges of a placed cell in scaled points.
type CellRect struct {
	Left, Top, Right, Bottom any
}

// Layout is the shared rule geometry and header layout of a table.
type Layout struct {
	heads        []int // the first rows of the copies of the head further down
	Model        *Table
	ColumnWidths []any
	RowHeights   []any
	segments     map[string][]RuleSegment
	cells        map[string]*Cell
	headers      *[]int
	columns      *[]int
	columnSource string
	headerSource string
}

// Sections holds canonical table sections paired with continuation variants.
type Sections struct {
	layout     *Layout
	sections   map[string][]int64
	Heights    []any
	Cells      []SectionCell
	Captions   []*Cell
	RepeatHead bool
	RepeatFoot bool
}

// SectionCell is one cell of a typed table section, with its optional continuation variant.
type SectionCell struct {
	Cell      *Cell
	Alternate *Cell
	Row       int
	Section   string
	First     bool
	Last      bool
}

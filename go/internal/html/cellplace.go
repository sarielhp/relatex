package html

import (
	"regexp"

	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/rubynum"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

// A column of a table is as wide as printed, and where the page's own letters need more, as wide as its widest entry that does not
// break with the printed space beside it: in columns of the printed width such an entry ran into the next cell, over the rule
// between them (papers4/1026). A browser finds that width itself (table-layout: auto) when the table asks for what its columns need.

// cellCSS lowers the first line of a cell to its printed baseline in a high row, as TeX's strut does (tablemodel.PrintedPlace). A displayed
// formula in the text of a cell stands clear of the lines beside it: the printed height of the row has the room (papers3/0640).
const cellCSS = `[data-lead="line"]::before, [data-lead="paragraph"] > p:first-of-type::before { content: ""; display: inline-block; height: var(--lead); }
[data-cell-content] [data-kind="text"] + [data-kind="math"] > math[display="block"] { margin-top: .5em; }
[data-cell-content] [data-kind="math"]:has(+ [data-kind="text"]) > math[display="block"] { margin-bottom: .5em; }
` + insideCellCSS + cornerCSS + numberedCellCSS

// insideCellCSS gives a table in a cell the alignment of the cell: it is a block, which stood at the left (papers3/0829).
const insideCellCSS = `[style*="text-align:center"] > [data-cell-content] > .table-scroll > table[role="presentation"] { margin-inline: auto; }
[style*="text-align:right"] > [data-cell-content] > .table-scroll > table[role="presentation"] { margin-inline-start: auto; }
`

// growingColumns is whether the columns of the table being written grow with their entries: not in a list as wide as the page,
// nor in the tables of Markdown.
func (p *Paper) growingColumns() bool { return !p.flowing && !p.pixelTables }

// tableWidth is the style of a rich table's width: that of its columns, and in Markdown and a list a given one.
func (p *Paper) tableWidth(printed string) string {
	switch {
	case p.flowing:
		return "width:100%;border-collapse:collapse;border-spacing:0;table-layout:fixed;"
	case p.pixelTables:
		return "width:" + printed + ";border-collapse:collapse;border-spacing:0;table-layout:fixed;"
	}
	return "width:max-content;border-collapse:collapse;border-spacing:0;table-layout:auto;"
}

// cellSpace is the room of a rich cell on the page: its printed width and the space beside its content, in the scale's unit.
type cellSpace struct{ width, left, right float64 }

// cellWidth is the style of a rich cell's width. The columns hold the width of a cell in one of them; a cell across several asks for
// what does not break only, or its long lines would widen them. With its printed width it would differ from columns that grew, and
// Chromium would widen the last one with every such row (papers3/0830).
func (p *Paper) cellWidth(colspan int64) string {
	switch {
	case !p.growingColumns():
		return "min-width:0;width:0;"
	case colspan > 1:
		return "width:1px;"
	}
	return ""
}

// contentWidth is the style of the width of a rich cell's content: the cell's, for text that stands out of its cell in print
// without a part in the width of the column.
func (p *Paper) contentWidth(scale htmlkit.TableScale, space cellSpace, standsOut bool) string {
	switch {
	case p.flowing:
		return "width:auto;min-width:0;"
	case p.pixelTables:
		return "width:" + scale.CSS(max(space.width-space.left-space.right, 0)) + ";min-width:0;"
	case space.left < 0:
		return ""
	case standsOut:
		return "width:0;min-width:calc(100% - " + scale.CSS(space.left+space.right) + ");"
	}
	return ""
}

// sideSpace is the space beside a rich cell's text, in sp: less than none where the text stands out of the cell.
func (p *Paper) sideSpace(records *tablemodel.TableRecords, cell map[string]any) (left, right float64) {
	if p.growingColumns() {
		return records.SideSpace(cell)
	}
	return records.RecordedSpace(cell)
}

// standingOut is the style of a table with text that stands out at its left, a caption wider than the table: how far it does, and the
// table's width, both for standingOutCSS.
func (p *Paper) standingOut(records *tablemodel.TableRecords, layout *tablemodel.Layout, shown []tablemodel.DisplayRow) string {
	if !p.growingColumns() {
		return ""
	}
	out := 0.0
	for _, entry := range shown {
		for _, cell := range entry.Cells {
			left, _ := records.SideSpace(records.CellRecord(cell.ID))
			out = max(out, -left-rubynum.Float(rubynum.Sum(layout.ColumnWidths[:cell.Column])))
		}
	}
	if out == 0 {
		return ""
	}
	scale := p.tableScale()
	return "--out:" + scale.Length(out) + ";--wide:" + scale.Length(rubynum.Sum(layout.ColumnWidths)) + ";"
}

// standingOutCSS gives a table the room its text needs left of it: a scroll box does not scroll to what lies before its start.
const standingOutCSS = `.table-scroll > table[style*="--out:"] { margin-left: var(--out); }
[data-align="center"] > .table-scroll > table[style*="--out:"] { margin-left: max(var(--out), calc((100% - var(--wide)) / 2)); }
[data-align="right"] > .table-scroll > table[style*="--out:"] { margin-left: max(var(--out), calc(100% - var(--wide))); }
`

// verticalPlace is the vertical alignment of a cell, and the attribute and the style of its lead.
func (p *Paper) verticalPlace(records *tablemodel.TableRecords, cell map[string]any, recorded string) (vertical, attribute, style string) {
	if p.pixelTables {
		return recorded, "", ""
	}
	place := records.PlaceOf(cell)
	if place.Middle {
		return "middle", "", ""
	}
	if place.LeadSP == 0 {
		return recorded, "", ""
	}
	part := tablemodel.LeadIn(cell, p.cellPart)
	if part == "" {
		return recorded, "", ""
	}
	return recorded, ` data-lead="` + part + `"`, ";--lead:" + p.tableScale().Length(place.LeadSP)
}

// cellPart is the type of a block of a cell and the span it starts with.
func (p *Paper) cellPart(id string) (kind string, start int64) {
	node := p.node(id)
	first, _ := cellRange(node)
	return node.Type, int64(first)
}

// startSpace is a space or a phantom that begins a formula: the page has it already.
var startSpace = regexp.MustCompile(`^(?:<math\b[^>]*>|<semantics>|<mrow>|<mstyle\b[^>]*>|<mpadded\b[^>]*>)*<(?:mspace|mphantom)\b`)

// cellIndent is the style of the space an author set beside the text of a rich cell (tablemodel.CellIndent). The space a formula
// begins or ends with is in the formula.
func (p *Paper) cellIndent(records *tablemodel.TableRecords, cell map[string]any, typed *paperdoc.Cell) string {
	if !p.growingColumns() || len(typed.Content) == 0 {
		return ""
	}
	indent, scale := records.Indent(cell), p.tableScale()
	first, last := p.cellFormula(typed.Content[0]), p.cellFormula(typed.Content[len(typed.Content)-1])
	switch {
	case startSpace.MatchString(first):
		return ""
	case records.StandsOut(cell):
		return movedText(scale, indent, cell)
	case indent.Left > 0:
		return ";box-sizing:border-box;padding-left:" + scale.Length(indent.Left)
	case indent.Right > 0 && !endSpace.MatchString(last):
		return ";box-sizing:border-box;padding-right:" + scale.Length(indent.Right)
	case indent.First > 0 && len(typed.Children) == 0:
		return ";text-indent:" + scale.Length(indent.First)
	}
	return ""
}

// movedText is the style of a text that stands out of its cell with a space before it: "(A)" beside a drawing in the next column
// (books/0003). Its column has no part in either, so the text is moved, and takes no room.
func movedText(scale htmlkit.TableScale, indent tablemodel.CellIndent, cell map[string]any) string {
	far := indent.Left - indent.Right
	if alignment := fetchOr(cell, "alignment", "l"); alignment == "c" || alignment == "center" {
		far /= 2 // the space beside a text in the middle moves it by half
	}
	switch {
	case far > 0:
		return ";position:relative;left:" + scale.Length(far)
	case far < 0:
		return ";position:relative;right:" + scale.Length(-far)
	}
	return ""
}

// cellFormula is the MathML of a span that is a formula.
func (p *Paper) cellFormula(span *paperdoc.Span) string {
	if span == nil || span.Type != "math" || span.Node == nil {
		return ""
	}
	return mustString(p.node(*span.Node).MathML, "mathml")
}

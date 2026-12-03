package tables

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/tablemodel"
)

var textFields = []string{"space", "text", "type"}

// slotKey is a retained flow slot: [owner, slot].
type slotKey struct {
	owner any
	slot  int64
}

func (s slotKey) name() string { return key(s.owner, s.slot) }

// tableGrid is TableGrid: a bounded classic table validated against the independently
// captured flow slots.
type tableGrid struct {
	table     classicSnapshot
	styles    ClassicStyleAdapter
	owners    map[string]FlowOwner
	seen      map[string]bool
	seenOrder []slotKey
	rowSlots  [][]slotKey
	columns   int
	widths    []any
	separate  *bool
	lastSlot  int64
	owner     any
	slotCount int64
}

func newGrid(table classicSnapshot, flowOwners []FlowOwner, styles ClassicStyleAdapter) *tableGrid {
	g := &tableGrid{table: table, styles: styles, owners: map[string]FlowOwner{}, seen: map[string]bool{}}
	for _, owner := range flowOwners {
		g.owners[key(owner.Owner)] = owner
	}
	if len(g.owners) != len(flowOwners) {
		fail("Duplicate table flow owner")
	}
	return g
}

func (g *tableGrid) ownerRow(owner any) FlowOwner {
	row, ok := g.owners[key(owner)]
	if !ok {
		missing(owner)
	}
	return row
}

func (g *tableGrid) flatContent() []*Span {
	row := g.ownerRow(g.owner)
	items := make([]FlowItem, len(row.Items))
	for i, item := range row.Items {
		items[i] = g.styledItem(item, g.owner)
	}
	return g.styles.TextRuns(items, false)
}

// styledItem is an item with its owner's direct TeX font where the item names no style.
func (g *tableGrid) styledItem(item FlowItem, owner any) FlowItem {
	if item.HasStyle || g.styles == nil {
		return item
	}
	fontID, ok := g.styles.OwnerFallbackFontID(owner)
	if !ok {
		return item
	}
	item.Style, item.HasStyle = fontID, true
	return item
}

func (g *tableGrid) decode() *ClassicGrid {
	preamble := g.table.preamble
	if !tablemodel.ClassicPreamble.MatchString(preamble) {
		fail("Unsupported table preamble")
	}
	g.columns = strings.Count(preamble, "l") + strings.Count(preamble, "c") + strings.Count(preamble, "r")
	if g.columns < 1 || g.columns > 16 || len(g.table.rows) < 1 || len(g.table.rows) > 64 {
		fail("Unsupported table dimensions")
	}
	rows := mapArray(g.table.rows, g.decodeRow)
	g.validateCoverage()
	borders := make([]*classicHorizontalBorder, len(g.table.borders))
	for i, border := range g.table.borders {
		borders[i] = border.clone()
	}
	return &ClassicGrid{Preamble: preamble, WidthSP: g.table.width, Rows: rows, HorizontalBorders: borders}
}

func (g *tableGrid) decodeRow(row classicEvidenceRow) []*classicCellRecord {
	widths := mapArray(row.cells, func(cell classicEvidenceCell) any { return cell.width })
	if len(row.cells) != g.columns || !equalValues(tablemodel.Sum(widths), row.width) || row.width != g.table.width {
		fail("Ambiguous native row geometry")
	}
	if g.widths == nil {
		g.widths = widths
	}
	if !equalValues(widths, g.widths) {
		fail("Inconsistent column geometry")
	}
	start := len(g.seenOrder)
	result := make([]*classicCellRecord, len(row.cells))
	for index, cell := range row.cells {
		g.validateCell(cell, row, index)
		result[index] = g.decodedCell(cell, g.decodeItems(cell.runs))
	}
	g.rowSlots = append(g.rowSlots, slices.Clone(g.seenOrder[start:]))
	return result
}

func (g *tableGrid) decodedCell(cell classicEvidenceCell, items []FlowItem) *classicCellRecord {
	var text strings.Builder
	styled := false
	for _, item := range items {
		text.WriteString(item.Space + item.Text)
		styled = styled || item.HasStyle
	}
	borders := make([]*classicVerticalBorder, len(cell.borders))
	for i, border := range cell.borders {
		borders[i] = border.clone()
	}
	decoded := &classicCellRecord{
		Text: stripSpace(text.String()), WidthSP: cell.width, HeightSP: cell.height,
		DepthSP: cell.depth, FontSize: cell.font, Borders: borders,
	}
	runs := g.styles.TextRuns(items, true)
	if styled && len(runs) > 0 {
		decoded.Runs = mapArray(runs, spanRunWithoutType)
	}
	return decoded
}

func (g *tableGrid) validateCell(cell classicEvidenceCell, row classicEvidenceRow, index int) {
	if cell.height != row.height || cell.depth != row.depth || cell.width <= 0 {
		fail("Invalid cell geometry")
	}
	expected := 1
	if index == 0 {
		expected = 2
	}
	if len(cell.borders) != expected {
		fail("Unexpected cell borders")
	}
	if g.separate == nil {
		separate := isZero(cell.borders[0].X)
		g.separate = &separate
	}
	for borderIndex, border := range cell.borders {
		width := border.Width
		x, err := tablemodel.BorderX(cell.width, index, borderIndex, width, *g.separate)
		if err != nil {
			panic(err)
		}
		if !positive(width) {
			fail("Unmatched native border geometry")
		}
		even, err := tablemodel.Even(width)
		if err != nil {
			panic(err)
		}
		if !even || !equalValues(border.X, x) ||
			!equalValues(border.Height, row.height) || !equalValues(border.Depth, row.depth) {
			fail("Unmatched native border geometry")
		}
	}
}

func (g *tableGrid) decodeItems(runs []classicSlotRange) []FlowItem {
	items := []FlowItem{}
	for _, run := range runs {
		ownerID := run.owner
		owner := g.ownerRow(ownerID)
		first, last := run.first, run.last
		if first < 1 || first > last || last > int64(len(owner.Items)) {
			fail("Invalid cell range")
		}
		for slot := first; slot <= last; slot++ {
			name := slotKey{ownerID, slot}
			if g.seen[name.name()] || slot <= g.lastSlot {
				fail("Repeated or reordered table content")
			}
			g.lastSlot = slot
			item := owner.Items[slot-1]
			if !item.OnlyTextFields || item.Type != "text" || !item.HasText || item.Text == "[unmapped]" ||
				(item.Space != "" && item.Space != " ") {
				fail("Unsupported cell content")
			}
			g.seen[name.name()] = true
			g.seenOrder = append(g.seenOrder, name)
			items = append(items, g.styledItem(item, ownerID))
		}
	}
	return items
}

func isBorderFlowItem(item FlowItem) bool {
	return item.Type == "unsupported" && item.HasText && item.Text == "[rule]" &&
		item.HasSpace && (item.Space == "" || item.Space == " ")
}

func (g *tableGrid) validateCoverage() {
	owners := []any{}
	for _, slot := range g.seenOrder {
		if !containsEql(owners, slot.owner) {
			owners = append(owners, slot.owner)
		}
	}
	if len(owners) != 1 {
		fail("Table is not a single bounded owner")
	}
	g.owner = owners[0]
	g.slotCount = int64(len(g.seenOrder))
	type border struct {
		item  FlowItem
		index int64
	}
	borders := []border{}
	for index, item := range g.ownerRow(g.owner).Items {
		if !g.seen[slotKey{g.owner, int64(index) + 1}.name()] {
			borders = append(borders, border{item, int64(index)})
		}
	}
	horizontal := g.table.borders
	valid := len(borders) == len(horizontal)
	for _, entry := range borders {
		valid = valid && isBorderFlowItem(entry.item)
	}
	if !valid {
		fail("Uncovered table flow slots")
	}
	for position, entry := range borders {
		g.validateBorder(horizontal[position], entry.index)
	}
}

func (g *tableGrid) validateBorder(border *classicHorizontalBorder, index int64) {
	after, ok := border.AfterRow.(int64)
	if !ok || after < 0 || after > int64(len(g.rowSlots)) {
		fail("Invalid border row boundary")
	}
	valid := equalValues(border.Width, g.table.width) && positive(border.Height) &&
		isZero(border.Depth)
	for row, slots := range g.rowSlots {
		for _, slot := range slots {
			if int64(row) < after {
				valid = valid && slot.slot <= index
			} else {
				valid = valid && slot.slot > index+1
			}
		}
	}
	if !valid {
		fail("Border lost row boundary ownership")
	}
}

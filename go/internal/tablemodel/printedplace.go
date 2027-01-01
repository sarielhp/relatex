package tablemodel

import (
	"math"
	"slices"
)

// TeX sets the first line of every cell of a row on one baseline, the row's height below its top, and a table in a cell
// around the middle of that line. A browser starts every cell at the top of its row: in a high row (\arraystretch, a strut, a
// table of several lines beside a word) the words stood at the top of it on the page and lower in print
// (papers4/1038, papers3/0698).

const (
	// placeSlack is how far, in sp, the middle of a printed box may lie from the middle of its row.
	placeSlack = 65536.0
	// axisHeight is the height of the middle of a line above its baseline, where TeX centres a table, in em.
	axisHeight = 0.25
	// lineStep is the least distance between the baselines of two lines, in em: a script or a part of a fraction stands nearer.
	lineStep = 0.9
	// middleSlack is how far the middle of a line may lie from the middle of its row, in em.
	middleSlack = 0.15
)

// PrintedPlace is where the print has the content of a cell in its row.
type PrintedPlace struct {
	// Middle: in the middle of a row that a table or a paragraph of several lines makes high.
	Middle bool
	// LeadSP is the distance from the top of the row to the baseline of the cell's first line, 0 where a line has it by itself.
	LeadSP float64
}

// printedLines are the baselines of a cell's signs, and the size of the largest sign.
type printedLines struct {
	baselines []float64
	size      float64
}

func (l printedLines) oneLine() bool {
	return l.size > 0 && slices.Max(l.baselines)-slices.Min(l.baselines) < lineStep*l.size
}

// startOn is whether the first line stands on a baseline, and startAbove whether it stands above it.
func (l printedLines) startOn(base float64) bool {
	return !l.startAbove(base) && slices.ContainsFunc(l.baselines, func(own float64) bool { return math.Abs(own-base) <= sideRoomSlack })
}

func (l printedLines) startAbove(base float64) bool {
	return l.size > 0 && slices.Min(l.baselines) < base-float64(lineStep*l.size)
}

// rowSpace is the place of a printed row: its top, the baseline of its cells and its bottom, and the size of its largest sign.
type rowSpace struct{ top, base, bottom, size float64 }

func (r rowSpace) middle() float64 { return float64((r.top + r.bottom) / 2) }

// cellPrint is a cell of a printed row: its record, its lines, and the rows of the tables it holds and nothing else.
type cellPrint struct {
	record map[string]any
	lines  printedLines
	rows   []map[string]any
}

// PlaceOf is the printed place of a cell: the recorded alignment stands where it is not the top.
func (r *TableRecords) PlaceOf(cell map[string]any) PrintedPlace {
	content, _ := cell["content"].([]any)
	if fetchOr(cell, "vertical_align", "top") != "top" || len(content) == 0 {
		return PrintedPlace{}
	}
	if r.places == nil {
		r.places = readPlaces(r.Grid)
	}
	return r.places[cell["source_cell"]]
}

// readPlaces reads the places of a grid's cells from their first print, by source cell.
func readPlaces(grid map[string]any) map[any]PrintedPlace {
	places, cells := map[any]PrintedPlace{}, map[any]map[string]any{}
	for cell := range records(grid["cells"]) {
		if _, known := cells[cell["source_cell"]]; !known {
			cells[cell["source_cell"]] = cell
		}
	}
	for fragment := range records(grid["native_fragments"]) {
		lines := cellLines(fragment)
		for row := range records(fragment["rows"]) {
			origin, _ := row["origin_sp"].([]any)
			if len(origin) != 2 || row["noalign"] == true {
				continue
			}
			top := number(origin[1])
			base := top + number(fetchOr(row, "height", int64(0)))
			placeRow(places, rowSpace{top: top, base: base, bottom: base + number(fetchOr(row, "depth", int64(0)))}, rowCells(row, cells, lines))
		}
	}
	return places
}

func rowCells(row map[string]any, cells map[any]map[string]any, lines map[any]printedLines) []cellPrint {
	var prints []cellPrint
	for entry := range records(row["cells"]) {
		if record := cells[entry["cell"]]; record != nil {
			prints = append(prints, cellPrint{record, lines[entry["cell"]], tableRows(record)})
		}
	}
	return prints
}

// cellLines are the lines of each cell's signs in a fragment.
func cellLines(fragment map[string]any) map[any]printedLines {
	lines := map[any]printedLines{}
	for glyph := range records(fragment["glyphs"]) {
		at, _ := glyph["baseline_sp"].([]any)
		if len(at) != 2 || glyph["cell"] == nil || glyph["size_sp"] == nil {
			continue
		}
		found := lines[glyph["cell"]]
		lines[glyph["cell"]] = printedLines{append(found.baselines, number(at[1])), math.Max(found.size, number(glyph["size_sp"]))}
	}
	return lines
}

// tableRows are the printed rows of the tables in a cell that holds nothing else.
func tableRows(cell map[string]any) []map[string]any {
	var rows []map[string]any
	for span := range records(cell["content"]) {
		text, _ := span["text"].(string)
		switch {
		case span["type"] == "table_grid":
			nested, _ := span["grid"].(map[string]any)
			rows = append(rows, printedRows(nested)...)
		case span["type"] != "text" || stripSpace(text) != "":
			return nil
		}
	}
	return rows
}

// placeRow finds the places of a row's cells; the first print of a cell counts.
func placeRow(places map[any]PrintedPlace, row rowSpace, cells []cellPrint) {
	centred := false
	for _, cell := range cells {
		row.size = math.Max(row.size, cell.lines.size)
		centred = centred || cell.makesHigh(row)
	}
	for _, cell := range cells {
		source := cell.record["source_cell"]
		if _, known := places[source]; known {
			continue
		}
		switch {
		case cell.tableInMiddle(row) || centred && cell.lineInMiddle(row):
			places[source] = PrintedPlace{Middle: true}
		case row.size > 0 && row.base-row.top > row.size && cell.startsOnBaseline(row):
			places[source] = PrintedPlace{LeadSP: row.base - row.top}
		default:
			places[source] = PrintedPlace{}
		}
	}
}

func (c cellPrint) inOneRow() bool { return fetchOr(c.record, "rowspan", int64(1)) == int64(1) }

// tableInMiddle is whether the cell holds a table in the middle of the row: one of several rows, or one lower than the row.
func (c cellPrint) tableInMiddle(row rowSpace) bool {
	if len(c.rows) == 0 || !c.inOneRow() {
		return false
	}
	top, bottom := math.Inf(1), math.Inf(-1)
	for _, own := range c.rows {
		origin, _ := own["origin_sp"].([]any)
		start := number(origin[1])
		top = math.Min(top, start)
		bottom = math.Max(bottom, start+number(fetchOr(own, "height", int64(0)))+number(fetchOr(own, "depth", int64(0))))
	}
	return math.Abs(float64((top+bottom)/2)-row.middle()) <= placeSlack && (len(c.rows) > 1 || bottom-top < row.bottom-row.top-placeSlack)
}

// makesHigh is whether the cell holds several lines around the middle of the row: a table, or a paragraph of an m column.
func (c cellPrint) makesHigh(row rowSpace) bool {
	if !c.inOneRow() {
		return false
	}
	return len(c.rows) > 1 && c.tableInMiddle(row) || c.record["vertical_align"] == "middle" && c.lines.size > 0 && !c.lines.oneLine()
}

// lineInMiddle is whether the cell is one line in the middle of the row.
func (c cellPrint) lineInMiddle(row rowSpace) bool {
	return c.inOneRow() && len(c.rows) == 0 && row.size > 0 && (c.lines.oneLine() || c.formulaAlone()) &&
		math.Abs(row.base-float64(axisHeight*row.size)-row.middle()) <= middleSlack*row.size
}

// startsOnBaseline is whether the first line of the cell stands on the row's baseline: a cell of an l, c or r column is one
// line of it, unless it breaks its text or holds a table; of any other the signs tell.
func (c cellPrint) startsOnBaseline(row rowSpace) bool {
	if holdsTable(c.record) {
		return false
	}
	if c.inOneRow() && c.formulaAlone() {
		return true
	}
	if c.lines.startAbove(row.base) && !holdsFormula(c.record) {
		return false
	}
	children, _ := c.record["children"].([]any)
	if c.inOneRow() && len(children) == 0 && !truthy(fetchOr(c.record, "wrap", true)) {
		return true
	}
	return c.lines.startOn(row.base)
}

// formulaAlone is whether the cell is one formula: a line however high it is.
func (c cellPrint) formulaAlone() bool {
	formulas := 0
	for span := range records(c.record["content"]) {
		text, _ := span["text"].(string)
		switch {
		case span["type"] == "math":
			formulas++
		case span["type"] != "text" || stripSpace(text) != "":
			return false
		}
	}
	return formulas == 1
}

func holdsFormula(cell map[string]any) bool {
	for span := range records(cell["content"]) {
		if span["type"] == "math" {
			return true
		}
	}
	return false
}

// The part of a cell that a lead (PrintedPlace.LeadSP) stands in: the cell's own first line, or its first paragraph.
const (
	LeadLine      = "line"
	LeadParagraph = "paragraph"
)

// LeadIn is the part of a cell its first line is in, "" where that is a list or a table; node reads a node of the document.
func LeadIn(cell map[string]any, node func(id string) (kind string, start int64)) string {
	children, _ := cell["children"].([]any)
	if len(children) == 0 {
		return LeadLine
	}
	id, _ := children[0].(string)
	kind, start := node(id)
	content, _ := cell["content"].([]any)
	for _, value := range content[:min(max(start, 0), int64(len(content)))] {
		span, _ := value.(map[string]any)
		text, _ := span["text"].(string)
		if span["type"] != "text" || stripSpace(text) != "" {
			return LeadLine
		}
	}
	if kind == "cell_paragraph" {
		return LeadParagraph
	}
	return ""
}

// ClassicLead is the lead of a cell of a table of plain lines, 0 where its row is no higher than a line: a browser sets a line in the
// middle of its row, and TeX on the baseline.
func ClassicLead(cell *ClassicCell) float64 {
	size, height := number(cell.FontSizeSP), number(cell.HeightSP)
	if size <= 0 || height <= size {
		return 0
	}
	return height
}

// StandsOut is whether the print has the text or a picture of an l, c or r cell outside the cell, as \makebox[0pt] sets it: TeX
// gives such a column the width of all else in it, and so does the page. A table wider than the minipage around it stands out too, but with
// the letters of the page it would run into the next cell or be cut off (papers4/1086): its column has the width it needs.
func (r *TableRecords) StandsOut(cell map[string]any) bool {
	if truthy(fetchOr(cell, "wrap", true)) || holdsTable(cell) {
		return false
	}
	if r.sides == nil {
		r.sides = readSideSpaces(r.Grid)
	}
	if room, printed := r.sides[cell["source_cell"]]; printed && math.Min(room.left, room.right) < -sideRoomSlack {
		return true
	}
	width := number(fetchOr(cell, "width_sp", int64(0)))
	for span := range records(cell["content"]) {
		if span["type"] == "image" && number(fetchOr(span, "width_sp", int64(0))) > width+sideRoomSlack {
			return true
		}
	}
	return false
}

// holdsTable is whether a cell has a table in it.
func holdsTable(cell map[string]any) bool {
	for span := range records(cell["content"]) {
		if span["type"] == "table_grid" {
			return true
		}
	}
	return false
}

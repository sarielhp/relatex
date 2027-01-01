package papersource

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"

	"github.com/sarielhp/relatex/internal/printtree"
	"github.com/sarielhp/relatex/internal/reading"
)

// The lines of a tabbing and their indents. tabbing sets each line as a box of its own in a trivlist, which the
// collector records as an hbox flow owner that carries the item-label mark, with the role of the text the tabbing
// stands in; nothing records the tab stops. The indent of a line is where TeX set its first glyph: the lines of one
// tabbing (consecutive such owners, only their formulas between them) are grouped into levels by that x, the leftmost
// being level 0; lines on several pages are measured from their columns' left edges (tabbingpages.go). The reading
// starts an indented line with that many indent steps of real text (reading/rowlines.go).

// levelTolerance is how far two lines of one level may start apart, in sp (2 pt).
const levelTolerance = 2 * 65536

// maxTabSteps caps the width of a single tab jump (in 2 em steps) so flush-right remarks stay readable.
const maxTabSteps = 12

// tabbingPart is one field of a multi-part tabbing row: its opening flow item, horizontal span and type size.
type tabbingPart struct {
	start       reading.SlotKey
	left, right int64
	size        int64
}

// tabbingLine is one printed line holding text of a tabbing, or a piece of one: a run of glyphs on one baseline, a
// whole formula, or a whole table set in the line.
type tabbingLine struct {
	start       reading.SlotKey // the flow item of its leftmost glyph (of a formula, its first)
	left, right int64           // the x of its leftmost glyph and the right edge of its rightmost
	top, bottom int64           // the height and depth of its glyphs, down the page
	y           int64
	size        int64 // the type size of its glyphs, in sp
	group       int
	box         int64
	formula     int64 // the formula it starts with, 0 for text
	table       bool  // it starts with a table
	pieces      []*tabbingLine
	parts       []tabbingPart
	owners      []int64
}

// tabbingSet tells the glyphs of a tabbing: those of a tabbing line's flow owner, and, where TeX read the lines of a
// box again as its paragraph, those of the box the tabbing lines stand in.
type tabbingSet struct {
	owners      map[int64]int
	fieldOwners map[int64]bool
	boxes       map[int64]tabbingBox
	// tables are the flow owners of the cells of a table set in a tabbing line.
	tables map[int64]int
	// innerBoxes is the box holding each formula, table, row, cell and call of a footnote.
	innerBoxes map[int64]printtree.Entity
	// rows are the flow items that open a row of a box after its first (flow_row).
	rows map[reading.SlotKey]bool
	// readers are the flow owners with such a row: a paragraph that read the lines of a box again is one.
	readers map[int64]bool
	// labels are the boxes of the items' labels: a label printed on the first line of a tabbing is no text of the line.
	labels map[int64]bool
	// labelOwners are the flow owners of those labels.
	labelOwners map[int64]bool
}

// tabbingBox is a box holding tabbing lines: the tabbing, and the flow owner of its last line. A paragraph that read the
// lines again came after them and has their rows; the text of the box before and after them (a footnote's words, a list)
// keeps owners of its own.
type tabbingBox struct {
	group int
	last  int64
}

// bindTabbingLines records the level of each indented tabbing line in the reading's input.
func (s *Source) bindTabbingLines(input *reading.StreamInput, records []map[string]any, tree []printtree.Entity) error {
	if _, inventoried := s.manifest[s.streamPath+".glyphs.jsonl"]; !inventoried {
		return nil
	}
	s.minipages = minipagesOf(input.FlowCandidates, tree)
	set := newTabbingSet(input, tree)
	if len(set.owners) == 0 {
		return nil
	}
	input.LineLevels, s.tabbingLines = map[reading.SlotKey]int{}, map[reading.SlotKey]bool{}
	input.LineOwners = map[int64]bool{}
	input.LineJoins, input.LineTabs = map[int64]int{}, map[reading.SlotKey]int{}
	for owner := range set.owners {
		input.LineOwners[owner] = true
	}
	columns := newTextColumns(records, input.PageNumbers)
	runs := []*tabbingRun{}
	_, err := s.eachGlyphPage(func(page glyphMapPage) (bool, error) {
		lines := set.pageLines(page)
		for _, line := range lines {
			s.tabbingLines[line.start] = true
			if line.formula != 0 && set.owners[line.start.Owner] != 0 && !set.rows[line.start] {
				input.FlowRows = append(input.FlowRows, reading.FlowRowRecord{Owner: line.start.Owner, Slot: line.start.Slot, Indent: reading.HeadRow})
			}
		}
		for _, run := range pageRuns(lines, int64(page.Page)) {
			columns.place(run)
			runs = append(runs, run)
		}
		return true, nil
	})
	if err != nil {
		return err
	}
	for owner := range set.labelOwners {
		delete(input.LineOwners, owner)
	}
	nextLine := 0
	for _, run := range joinRuns(runs) {
		set.levelTabbingRun(run.lines, input.LineLevels, input.LineTabs, input.LineJoins, &nextLine)
	}
	return nil
}

func newTabbingSet(input *reading.StreamInput, tree []printtree.Entity) *tabbingSet {
	set := &tabbingSet{fieldOwners: map[int64]bool{}, boxes: map[int64]tabbingBox{}, innerBoxes: map[int64]printtree.Entity{},
		rows: map[reading.SlotKey]bool{}, labels: map[int64]bool{}, labelOwners: map[int64]bool{}, readers: map[int64]bool{}}
	set.owners, set.tables = tabbingOwners(input.FlowCandidates, tree)
	dropDrawings(set.owners, input.FlowCandidates)
	for _, entity := range tree {
		switch entity.Type {
		case "formula", "table", "row", "cell", "note_mark":
			set.innerBoxes[entity.ID] = entity
		case "label":
			set.labels[entity.ID] = true
		}
	}
	for _, candidate := range input.FlowCandidates {
		owner, _ := candidate.Owner.(int64)
		if group := set.owners[owner]; group != 0 && candidate.Group == "hbox" {
			set.fieldOwners[owner] = true
			if candidate.BoxEntity != 0 {
				set.boxes[candidate.BoxEntity] = tabbingBox{group: group, last: owner}
			}
		}
	}
	for _, row := range input.FlowRows {
		owner, numbered := row.Owner.(int64)
		slot, counted := row.Slot.(int64)
		if numbered && counted {
			set.rows[reading.SlotKey{Owner: owner, Slot: slot}] = true
			set.readers[owner] = true
		}
	}
	return set
}

// container is the box a glyph's box stands in once the formulas, tables and calls around it are left, and whether it
// left a table.
func (set *tabbingSet) container(box int64) (int64, bool) {
	table := false
	for range len(set.innerBoxes) {
		inner, known := set.innerBoxes[box]
		if !known {
			break
		}
		box, table = inner.Parent, table || inner.Type == "cell"
	}
	return box, table
}

// tabbingRoles are the contexts whose text a tabbing's lines are read as: it opens none of its own.
var tabbingRoles = []string{"paragraph", "proof", "theorem", "list_item", "framed", "footnote"}

// openTabbing is the tabbing whose lines are being followed: its number, the context it stands in and its boxes so far.
type openTabbing struct {
	group   int
	context *reading.FlowCandidate
	// note is the footnote the tabbing stands in, 0 for none.
	note  int64
	boxes int
}

// headed says whether the lines after the head of a page may be the tabbing's without the mark, which a head set as a
// paragraph takes off them. The single box of a theorem, a proof or an item is its head or label, and no line.
func (open *openTabbing) headed() bool {
	return open != nil && (open.boxes > 1 || open.context.Role == "paragraph")
}

// around says whether the candidate stands in the context the open tabbing stands in.
func (open *openTabbing) around(candidate *reading.FlowCandidate) bool {
	return open != nil && open.context.Entity == candidate.Entity
}

// tabbingOwners numbers the tabbing of each flow owner that is a tabbing line or a formula of one: the marked box and
// formula owners of one context that follow one another. A box the print tree places in a table cell, or a text box
// inside a formula, carries the same mark in a list: it is no line, and a line that holds it stays in its tabbing. The
// boxes of table cells are numbered apart.
func tabbingOwners(candidates []*reading.FlowCandidate, tree []printtree.Entity) (owners, tables map[int64]int) {
	entities := make(map[int64]printtree.Entity, len(tree))
	for _, entity := range tree {
		entities[entity.ID] = entity
	}
	follower := tabbingFollower{owners: map[int64]int{}, tables: map[int64]int{}}
	for _, candidate := range candidates {
		follower.read(candidate, innerBox(candidate, entities), noteAround(candidate.BoxEntity, entities))
	}
	return follower.owners, follower.tables
}

// noteAround is the footnote the box stands in, 0 for none.
func noteAround(box int64, entities map[int64]printtree.Entity) int64 {
	for range len(entities) {
		entity, known := entities[box]
		if !known || entity.Type == "note" {
			return entity.ID
		}
		box = entity.Parent
	}
	return 0
}

// tabbingFollower goes through the flow candidates in their order and keeps the tabbing that is open.
type tabbingFollower struct {
	owners, tables map[int64]int
	open           *openTabbing
	// group is the number of the last tabbing opened.
	group int
	// headed says that the head or foot of a page came inside the open tabbing.
	headed bool
}

// read takes the next candidate, which stands in the inner box named and in the footnote: it goes on with the open tabbing, opens one, ends
// it, or is passed over.
func (f *tabbingFollower) read(candidate *reading.FlowCandidate, inner string, note int64) {
	marked := (candidate.ItemLabel || f.headed && f.open.around(candidate)) && slices.Contains(tabbingRoles, candidate.Role)
	_, numbered := candidate.Owner.(int64)
	switch {
	case inner == "furniture":
		// The head and foot of a page the tabbing is broken over.
		f.headed = f.open.headed()
	case f.open != nil && note != 0 && note != f.open.note:
		// The text of a footnote called in a line, a list in it too, stands at the foot of the page.
	case marked && inner != "":
		f.readInLine(candidate, inner)
	case numbered && marked && (candidate.Group == "hbox" || candidate.Group == "math"):
		f.readLine(candidate, note)
	default:
		f.open, f.headed = nil, false
	}
}

// readInLine takes a box inside a line (a raised letter of \LaTeX, \text in a formula): the tabbing goes on after it.
func (f *tabbingFollower) readInLine(candidate *reading.FlowCandidate, inner string) {
	if f.open == nil {
		return
	}
	owner, _ := candidate.Owner.(int64)
	switch inner {
	case "cell":
		f.tables[owner] = f.open.group
	case "adjusted_hbox":
		f.owners[owner] = f.open.group
	}
}

// readLine takes a line of a tabbing or a formula of one, which opens a tabbing where none is open around it.
func (f *tabbingFollower) readLine(candidate *reading.FlowCandidate, note int64) {
	if !f.open.around(candidate) {
		f.group++
		f.open = &openTabbing{group: f.group, context: candidate, note: note}
	}
	if candidate.Group == "hbox" {
		f.open.boxes++
	}
	owner, _ := candidate.Owner.(int64)
	f.owners[owner] = f.open.group
}

// dropDrawings takes out the tabbings whose boxes all hold no more than rules: the squares of a Young tableau (ytableau)
// and the formulas among them carry the mark of the item around them. A tabbing of formulas alone has no boxes of its own.
func dropDrawings(owners map[int64]int, candidates []*reading.FlowCandidate) {
	drawn, worded := map[int]bool{}, map[int]bool{}
	for _, candidate := range candidates {
		owner, _ := candidate.Owner.(int64)
		group := owners[owner]
		if group == 0 || candidate.Group != "hbox" {
			continue
		}
		drawn[group] = true
		worded[group] = worded[group] || slices.ContainsFunc(candidate.Items, func(item *reading.FlowItem) bool {
			// The collector records a rule with a height of its own as unsupported.
			return item.Type != "rule" && item.Type != "unsupported"
		})
	}
	maps.DeleteFunc(owners, func(_ int64, group int) bool { return drawn[group] && !worded[group] })
}

// innerBox names what a candidate that is no line of its own stands in: a page's head or foot, a table cell, a picture, a
// formula (a text box in it), or a box raised or lowered in its line; "" for any other.
func innerBox(candidate *reading.FlowCandidate, entities map[int64]printtree.Entity) string {
	id := candidate.BoxEntity
	for range len(entities) {
		entity, known := entities[id]
		if !known {
			break
		}
		if slices.Contains([]string{"furniture", "cell", "picture"}, entity.Type) || entity.Type == "formula" && candidate.Group == "hbox" {
			return entity.Type
		}
		id = entity.Parent
	}
	if candidate.Group == "adjusted_hbox" {
		return candidate.Group
	}
	return ""
}

// pageLines are the printed lines of the page's tabbings, down the page as they are set. A piece that shares the height
// of the line before it stands in that line: raised and lowered text (\LaTeX, a superscript), a formula with its scripts
// and limits. A line that starts with a table has no text to indent and is left out.
func (set *tabbingSet) pageLines(page glyphMapPage) []*tabbingLine {
	lines := []*tabbingLine{}
	for _, piece := range set.pagePieces(page) {
		if last := len(lines) - 1; last >= 0 && lines[last].holds(piece) {
			if lines[last].pieces == nil {
				first := *lines[last]
				lines[last].pieces = []*tabbingLine{&first}
			}
			copied := *piece
			lines[last].pieces = append(lines[last].pieces, &copied)
			lines[last].take(piece)
			continue
		}
		lines = append(lines, piece)
	}
	lines = slices.DeleteFunc(lines, func(line *tabbingLine) bool { return line.table })
	for _, line := range lines {
		set.buildParts(line)
	}
	return lines
}

// buildParts splits a multi-piece tabbing line into its separate tabbing fields, keeping formulas and raised boxes with
// the field that holds them.
func (set *tabbingSet) buildParts(line *tabbingLine) {
	if len(line.pieces) < 2 {
		return
	}
	fields, raised := set.lineFields(line)
	parts, byField, mathOnly := []tabbingPart{}, map[int64]int{}, []bool{}
	var prev int64
	for _, piece := range line.pieces {
		fid := set.partField(piece, fields, prev)
		if fid == 0 {
			continue
		}
		prev = fid
		if at, seen := byField[fid]; seen {
			parts[at].left = min(parts[at].left, piece.left)
			parts[at].right = max(parts[at].right, piece.right)
			parts[at].size = max(parts[at].size, piece.size)
			continue
		}
		byField[fid] = len(parts)
		parts = append(parts, tabbingPart{start: piece.start, left: piece.left, right: piece.right, size: piece.size})
		mathOnly = append(mathOnly, !set.fieldOwners[fid])
	}
	parts = mergeTouchingMathParts(parts, mathOnly)
	if len(parts) < 2 && !raised {
		return
	}
	line.parts = parts
	for _, piece := range line.pieces {
		if id := piece.start.Owner; set.owners[id] != 0 && !slices.Contains(line.owners, id) {
			line.owners = append(line.owners, id)
		}
	}
}

// lineFields are the flow owners of the line's fields, in their order, and whether the line has raised or lowered boxes beside them. A box
// raised or lowered in a field (the letters of \LaTeX, a \textsuperscript) is a flow owner of its own with the marks of a field, but
// stands off the baseline the fields share and at the words around it.
func (set *tabbingSet) lineFields(line *tabbingLine) (fields []int64, raised bool) {
	pieces := slices.Clone(line.pieces)
	slices.SortStableFunc(pieces, func(a, b *tabbingLine) int { return cmp.Compare(a.left, b.left) })
	base, gap := set.baseline(pieces), max(line.size/2, levelTolerance)
	boxes := map[int64]bool{} // whether the box is a field
	for at, piece := range pieces {
		if id := piece.start.Owner; set.fieldOwners[id] {
			beside := at > 0 && piece.left-pieces[at-1].right < gap || at+1 < len(pieces) && pieces[at+1].left-piece.right < gap
			boxes[id] = boxes[id] || piece.y == base || !beside
		}
	}
	for id, field := range boxes {
		if field {
			fields = append(fields, id)
		}
	}
	slices.Sort(fields)
	return fields, len(fields) < len(boxes)
}

// baseline is where the most boxes of the line stand; of two such, where the last box does, which is raised in no other.
func (set *tabbingSet) baseline(pieces []*tabbingLine) int64 {
	stand := map[int64][]int64{} // the boxes that stand at a height
	for _, piece := range pieces {
		if id := piece.start.Owner; set.fieldOwners[id] && !slices.Contains(stand[piece.y], id) {
			stand[piece.y] = append(stand[piece.y], id)
		}
	}
	base, most := int64(0), []int64{0}
	for y, boxes := range stand {
		if order := cmp.Or(cmp.Compare(len(boxes), len(most)), cmp.Compare(slices.Max(boxes), slices.Max(most))); order > 0 {
			base, most = y, boxes
		}
	}
	return base
}

// partField assigns a piece on a tabbing line to its field owner: an hbox field owns itself, a formula or a raised box belongs
// to the first field closed after it. Without one a formula is a math-only field, and a raised box stays with the preceding field.
func (set *tabbingSet) partField(piece *tabbingLine, fields []int64, prev int64) int64 {
	id := piece.start.Owner
	if set.owners[id] != 0 {
		if at, field := slices.BinarySearch(fields, id); field || at < len(fields) {
			return fields[at]
		}
		if piece.formula != 0 {
			return id
		}
	}
	if prev != 0 {
		return prev
	}
	if len(fields) > 0 {
		return fields[0]
	}
	return 0
}

// mergeTouchingMathParts keeps adjacent math-only pieces without a tab gap between them as one part.
func mergeTouchingMathParts(parts []tabbingPart, mathOnly []bool) []tabbingPart {
	if len(parts) < 2 {
		return parts
	}
	merged := []tabbingPart{parts[0]}
	lastMath := mathOnly[0]
	for i := 1; i < len(parts); i++ {
		prev := &merged[len(merged)-1]
		gap := max(parts[i].size/2, levelTolerance)
		if lastMath && mathOnly[i] && parts[i].left-prev.right <= gap {
			prev.left = min(prev.left, parts[i].left)
			prev.right = max(prev.right, parts[i].right)
			prev.size = max(prev.size, parts[i].size)
			continue
		}
		merged = append(merged, parts[i])
		lastMath = mathOnly[i]
	}
	return merged
}

// pagePieces are the pieces of the page's tabbing lines in the order they are shipped.
func (set *tabbingSet) pagePieces(page glyphMapPage) []*tabbingLine {
	g := page.Glyphs
	size := len(g.Text)
	if slices.ContainsFunc([]int{len(g.DX), len(g.DY), len(g.Owner), len(g.Slot), len(g.Flags), len(g.Font), len(g.Char), len(g.Formula),
		len(g.BoxEntity)}, func(column int) bool { return column != size }) {
		return nil
	}
	pieces := []*tabbingLine{}
	x, y := int64(0), int64(0)
	for at := range size {
		x, y = x+g.DX[at], y+g.DY[at]
		box, table := set.container(g.BoxEntity[at])
		group := cmp.Or(set.owners[g.Owner[at]], set.tables[g.Owner[at]])
		if around := set.boxes[box]; group == 0 && g.Owner[at] > around.last && set.readers[g.Owner[at]] {
			group = around.group
		}
		if set.labels[box] {
			set.labelOwners[g.Owner[at]] = true
			continue
		}
		if _, moved := page.Matrices[strconv.Itoa(at+1)]; group == 0 || moved || g.Flags[at]&unknownPosition != 0 {
			continue
		}
		glyph := &tabbingLine{start: reading.SlotKey{Owner: g.Owner[at], Slot: g.Slot[at]}, left: x, right: x, top: y, bottom: y, y: y,
			size: page.Fonts[strconv.FormatInt(g.Font[at], 10)].Size, group: group, box: box, formula: g.Formula[at], table: table}
		if metric := page.Metrics[fmt.Sprintf("%d:%d", g.Font[at], g.Char[at])]; len(metric) == 3 {
			glyph.right, glyph.top, glyph.bottom = x+metric[0], y-metric[1], y+metric[2]
		}
		if last := len(pieces) - 1; last >= 0 && pieces[last].samePiece(glyph) {
			pieces[last].take(glyph)
			continue
		}
		pieces = append(pieces, glyph)
	}
	return pieces
}

// samePiece tells a glyph that continues the piece: of its table, of its formula, or on its baseline from the same owner.
func (line *tabbingLine) samePiece(glyph *tabbingLine) bool {
	if line.group != glyph.group || line.box != glyph.box || line.table != glyph.table {
		return false
	}
	if !line.table && glyph.formula == 0 && line.start.Owner != glyph.start.Owner {
		return false
	}
	return line.table || line.formula == glyph.formula && (glyph.formula != 0 || line.y == glyph.y)
}

// holds tells a piece that stands in the line: they share a quarter of the height of the lower of the two, where TeX
// keeps the boxes of two lines apart.
func (line *tabbingLine) holds(piece *tabbingLine) bool {
	shared := min(line.bottom, piece.bottom) - max(line.top, piece.top)
	return line.group == piece.group && line.box == piece.box && shared >= 0 &&
		4*shared >= min(line.bottom-line.top, piece.bottom-piece.top)
}

// take adds a piece to the line, which starts with whichever is further left. A formula starts with its first glyph.
func (line *tabbingLine) take(piece *tabbingLine) {
	if piece.left < line.left {
		if piece.formula == 0 || piece.formula != line.formula {
			line.start, line.formula, line.table = piece.start, piece.formula, piece.table
		}
		line.left = piece.left
	}
	line.right = max(line.right, piece.right)
	line.top, line.bottom = min(line.top, piece.top), max(line.bottom, piece.bottom)
	line.size = max(line.size, piece.size)
}

// pageRuns are the runs of lines of one tabbing that go down one column.
func pageRuns(lines []*tabbingLine, page int64) []*tabbingRun {
	runs := []*tabbingRun{}
	for start := 0; start < len(lines); {
		end := start + 1
		for end < len(lines) && lines[end].group == lines[start].group && lines[end].box == lines[start].box && lines[end].y > lines[end-1].y {
			end++
		}
		runs = append(runs, &tabbingRun{lines: slices.Clone(lines[start:end]), page: page})
		start = end
	}
	return runs
}

// levelRun sets the level of each line of the run; lines centred on one axis carry no indent.
func (set *tabbingSet) levelRun(run []*tabbingLine, levels map[reading.SlotKey]int) {
	set.levelTabbingRun(run, levels, nil, nil, nil)
}

// levelTabbingRun sets the indent level of each line and, for multi-part rows, the row joins and tab stop widths of
// their further parts.
func (set *tabbingSet) levelTabbingRun(run []*tabbingLine, levels, tabs map[reading.SlotKey]int, joins map[int64]int, nextLine *int) {
	if centredLines(run) {
		return
	}
	stops := tabbingStops(run)
	stopOf := func(x int64) int {
		level, exact := slices.BinarySearch(stops, x)
		if !exact {
			level--
		}
		return max(level, 0)
	}
	for _, line := range run {
		level := stopOf(line.left)
		if level > 0 && (set.owners[line.start.Owner] != 0 || set.rows[line.start]) {
			levels[line.start] = level
		}
		if tabs == nil || joins == nil || len(line.owners) == 0 {
			continue
		}
		*nextLine++
		for _, owner := range line.owners {
			joins[owner] = *nextLine
		}
		for i := 1; i < len(line.parts); i++ {
			prev, part := line.parts[i-1], line.parts[i]
			tabs[part.start] = tabSteps(stopOf(part.left)-stopOf(prev.left), part.left-prev.left, max(part.size, prev.size, line.size))
		}
	}
}

// tabbingStops collects the distinct tab stop x-coordinates across all parts of a run, within levelTolerance.
func tabbingStops(run []*tabbingLine) []int64 {
	lefts := make([]int64, 0, len(run))
	for _, line := range run {
		lefts = append(lefts, line.left)
		for i := 1; i < len(line.parts); i++ {
			lefts = append(lefts, line.parts[i].left)
		}
	}
	slices.Sort(lefts)
	stops := lefts[:1]
	for _, left := range lefts[1:] {
		if left-stops[len(stops)-1] > levelTolerance {
			stops = append(stops, left)
		}
	}
	return stops
}

// tabSteps is the width of a tab stop jump in 2 em indent steps: at least the level difference and wide enough for the
// printed column width, capped at maxTabSteps.
func tabSteps(levelDelta int, gapSP, sizeSP int64) int {
	steps := max(levelDelta, 1)
	if sizeSP > 0 && gapSP > 0 {
		printed := int(math.Ceil(float64(gapSP) / float64(2*sizeSP)))
		steps = max(steps, printed)
	}
	return min(steps, maxTabSteps)
}

// centredLines tells lines that start at different places around one middle.
func centredLines(run []*tabbingLine) bool {
	first := run[0]
	differ := false
	for _, line := range run[1:] {
		if apart(line.left+line.right, first.left+first.right) > 2*levelTolerance {
			return false
		}
		differ = differ || apart(line.left, first.left) > levelTolerance
	}
	return differ
}

func apart(a, b int64) int64 { return max(a-b, b-a) }

package front

import (
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
)

// The author block (frontgrid.go, split from front.go): the authors as LaTeX prints them,
// names with marks and notes, affiliations, and e-mails; per-author blocks in a grid.

// authorBlock: the authors as LaTeX prints them: rebuilt from the front matter where that prints exactly what the
// recorded author blocks do, in their order; else those blocks themselves.
func authorBlock(ctx *core.Ctx, env core.Env) (string, bool) {
	if len(fm(ctx).authorBlocks) == 0 || len(fm(ctx).authors) == 0 {
		return "", false
	}
	plan := planAuthors(ctx)
	if plan.readsLayoutMarks() || plan.printsRecorded(ctx) {
		return plan.render(ctx, env), true
	}
	return recordedAuthors(ctx, env), true
}

// planAuthors: the author block from the front matter — the names in one centered paragraph, each followed by the
// marks and notes the model printed there; then the affiliations once, labelled as LaTeX labelled them; then the
// e-mails no note already prints. Where each author's own affiliation lines follow their name (perAuthor), each
// author prints with their own block, or in the shared list where the page sets the names as one flowing paragraph.
func planAuthors(ctx *core.Ctx) authorPlan {
	if between, ok := namesAlone(ctx); ok {
		return planNameList(ctx, between)
	}
	if fm(ctx).perAuthor {
		if plan, ok := planPerAuthor(ctx); ok {
			return plan
		}
	}
	if plan, ok := groupedAuthorGrid(ctx); ok {
		return plan
	}
	if groups, layout, ok := layoutLineGroups(ctx); ok {
		return planLineGroups(ctx, groups, layout)
	}
	return planNameList(ctx, nil)
}

// planNameList: the names in one paragraph, with the given text between them (nil: commas), then the affiliations, then the addresses.
func planNameList(ctx *core.Ctx, between []string) authorPlan {
	names := authorLine{between: between}
	for _, author := range fm(ctx).authors {
		names.pieces = append(names.pieces, authorPiece{kind: "name", author: author})
	}
	plan := authorPlan{entries: []authorEntry{{lines: []authorLine{names}}}, fromPage: fm(ctx).perAuthor}
	order, labels := affiliationList(ctx)
	affiliations := []authorLine{}
	for _, affiliation := range order {
		affiliations = append(affiliations, affiliationPiece(affiliation, labels[affiliation]))
	}
	if len(affiliations) > 0 {
		plan.entries = append(plan.entries, authorEntry{lines: affiliations})
	}
	for _, line := range emailLines(ctx) {
		plan.entries = append(plan.entries, authorEntry{lines: []authorLine{line}})
	}
	return plan
}

// planPerAuthor: each author with their own affiliation lines and printed addresses under their name, repeated lines
// repeated per author as LaTeX prints them. The blocks stand in the rows the page sets them in, or side by side in as
// many columns as they fit (IEEEtran's \IEEEauthorblockA, acmart's per-author blocks, papers3/0624, papers2/0408):
// stacked full-width they fill the first page. False where the page sets the names as one flowing paragraph
// (papers2/0388, whose source blocks still separate per author): the shared list is theirs.
func planPerAuthor(ctx *core.Ctx) (authorPlan, bool) {
	if plan, ok := planOwnLines(ctx); ok {
		return plan, true
	}
	entries, plainCells := perAuthorEntries(ctx)
	if layout, ok := readAuthorLayout(ctx); ok && layout.contiguous() {
		anyJoined, allJoined := layout.anyJoined()
		if allJoined {
			return authorPlan{}, false
		}
		if !anyJoined {
			return authorPlan{entries: entries, rows: layout.lines}, true
		}
	}
	return authorPlan{entries: entries, columns: gridColumns(ctx, plainCells)}, true
}

// perAuthorEntries: one entry per author (name, own affiliation lines, addresses), and the same lines as plain text
// for measuring a cell (gridColumns).
func perAuthorEntries(ctx *core.Ctx) (entries []authorEntry, plainCells [][]string) {
	_, labels := affiliationList(ctx)
	for _, author := range fm(ctx).authors {
		lines := []authorLine{nameLine(author)}
		plain := []string{author.Name + marksPlain(authorMarks(author))}
		for _, affiliation := range affiliationLinesOf(ctx, author) {
			lines = append(lines, affiliationPiece(affiliation, labels[affiliation]))
			plain = append(plain, affiliationPlain(ctx, affiliation, labels[affiliation]))
		}
		for _, email := range author.Emails {
			if printsEmail(ctx, author, email) {
				lines = append(lines, authorLine{pieces: []authorPiece{emailPiece(author, email)}})
				plain = append(plain, marksPlain(fm(ctx).emailMarks[email])+email)
			}
		}
		entries = append(entries, authorEntry{lines: lines})
		plainCells = append(plainCells, plain)
	}
	return entries, plainCells
}

// authorGrid: the blocks in a grid of `columns` equal columns, flowing in order.
func authorGrid(parts []string, columns int) string {
	cells := make([]string, len(parts))
	for index, part := range parts {
		cells[index] = "[" + part + "]"
	}
	return gridOfCells(cells, columns)
}

// authorGridRows: the blocks in the rows the layout prints them in (rows of indexes into parts). Rows of one length are
// one grid of equal columns. Where a row is shorter than the widest, each row is a grid of its own in the middle of the
// page (papers/0016), its columns as wide as their blocks: LaTeX sets the blocks of a row side by side at their own
// width and centres the row. One column stacks the blocks.
func authorGridRows(parts []string, rows [][]int) string {
	columns, even := 0, true
	for _, row := range rows {
		columns = max(columns, len(row))
		even = even && len(row) == len(rows[0])
	}
	if columns < 2 {
		return strings.Join(parts, "\n\n")
	}
	cells, grids := []string{}, []string{}
	for _, row := range rows {
		from := len(cells)
		for _, partIndex := range row {
			cells = append(cells, "["+parts[partIndex]+"]")
		}
		grids = append(grids, "[#align(center)[#grid(columns: "+strconv.Itoa(len(row))+", column-gutter: 1.5em, "+
			strings.Join(cells[from:], ", ")+")]]")
	}
	if even {
		return gridOfCells(cells, columns)
	}
	return gridOfCells(grids, 1)
}

// gridOfCells: the cells in a grid of equal columns.
func gridOfCells(cells []string, columns int) string {
	sizes := slices.Repeat([]string{"1fr"}, columns)
	return "#grid(columns: (" + strings.Join(sizes, ", ") + "), column-gutter: 0.5em, row-gutter: 1em, " +
		strings.Join(cells, ", ") + ")"
}

// marksPlain: the marks as plain text (their printed characters), for measuring a cell line.
func marksPlain(parts []markPart) string {
	texts := make([]string, len(parts))
	for index, part := range parts {
		texts[index] = part.text
	}
	return strings.Join(texts, ",")
}

// gridLineChars: the average characters a line of the document's text block holds, for
// measuring a cell: 84 on the default A4 page at 11pt, scaled with the text width and size.
func gridLineChars(ctx *core.Ctx) int {
	size := ctx.Page.TextSize
	if size <= 0 {
		size = pagesetup.DefaultTextSizePt
	}
	chars := int(math.Round(84 * ctx.Page.TextWidthPt() / pagesetup.TextWidthPt * pagesetup.DefaultTextSizePt / size))
	return max(chars, 1)
}

// gridColumns: the column count for the per-author grid, at most four: fewer when a cell's
// content will not stand in that many (papers/0169: e-mails wider than a third of the text
// width overflow their cells and run together, where LaTeX lays 3+2+1; papers/0226: revtex
// addresses wrap to four and five lines in a third-width cell, where LaTeX stacks them
// full-width). The line is measured against the document's own text width and size (84
// characters on the default A4 page at 11pt), so four side-by-side columns stand where
// LaTeX sets four (papers3/0781) and narrower pages or larger type narrow the grid.
func gridColumns(ctx *core.Ctx, cells [][]string) int {
	columns := min(4, len(cells))
	lineChars := gridLineChars(ctx)
	for columns > 1 && gridTooWide(cells, columns, lineChars) {
		columns--
	}
	return columns
}

// gridTooWide: a cell in `columns` columns overflows or wraps excessively: some unbreakable
// segment (an e-mail, a long word) is wider than the cell, or some line is wider than twice
// the cell (it would wrap to three lines or more; wrapping once is how LaTeX sets the blocks).
func gridTooWide(cells [][]string, columns, lineChars int) bool {
	cellChars := max(1, lineChars/columns)
	for _, cell := range cells {
		for _, line := range cell {
			if len([]rune(line)) > 2*cellChars || widestSegmentChars(line) > cellChars {
				return true
			}
		}
	}
	return false
}

// affiliationMeasured: an affiliation line as measured chunks for gridColumns: the line in
// pieces of at most half the line (50 characters on the default 84-character line) at word
// ends, as LaTeX printed it over (at most) two lines of a cell (papers4/0958's "Swiss Federal
// Technology Institute of Lausanne (EPFL) Lausanne, Switzerland" over three cell lines). A
// piece is one printed line's worth, so the wraps-too-much reading counts printed lines, not
// the joined front-matter string.
func affiliationMeasured(line string, lineChars int) []string {
	words := strings.Fields(line)
	if len(words) == 0 {
		return []string{line}
	}
	chunkChars := max(1, int(math.Round(50*float64(lineChars)/84)))
	chunks := []string{}
	current := ""
	for _, word := range words {
		if current != "" && len([]rune(current))+1+len([]rune(word)) > chunkChars {
			chunks = append(chunks, current)
			current = word
			continue
		}
		if current != "" {
			current += " "
		}
		current += word
	}
	if current != "" {
		chunks = append(chunks, current)
	}
	return chunks
}

// widestSegmentChars: the widest unbreakable segment of a line, in characters: words part at
// spaces, and Typst breaks after a hyphen or a slash, so segments end there too.
func widestSegmentChars(line string) int {
	widest := 0
	for token := range strings.FieldsSeq(line) {
		segment := 0
		for _, char := range token {
			segment++
			if char == '-' || char == '/' {
				widest = max(widest, segment)
				segment = 0
			}
		}
		widest = max(widest, segment)
	}
	return widest
}

// groupedAuthorGrid: where the recorded page-1 layout sets the authors in separated columns
// (papers4/0958: acmart sets each affiliation's authors in one cell of a three-column grid),
// the authors print in that grid: consecutive authors sharing their affiliations stand in one
// cell, their names stacked, the shared affiliation lines under them (printed once, as LaTeX
// prints them), their addresses under those. The columns are read from the layout words' boxes
// (never from a class name), and only where the names are not one flowing paragraph: names on
// a line set at a space's distance flow (llncs, a shared IEEEtran list), and today's shared
// list stands. False when the layout gives no such columns, or the cells will not stand in a
// grid (gridColumns), so the caller keeps the shared list.
func groupedAuthorGrid(ctx *core.Ctx) (authorPlan, bool) {
	assign, columns, ok := authorLayoutColumns(ctx)
	if !ok || columns < 2 {
		return authorPlan{}, false
	}
	entries, plainCells, runs := authorCells(ctx, assign)
	if len(entries) < 2 {
		return authorPlan{}, false
	}
	lineChars := gridLineChars(ctx)
	// Where the cells' first names stand in printed rows (their leaders' lines), the cells
	// print in those rows; a cell row narrower than the widest would not stand when a
	// cell's unbreakable segment (a long address) will not stand in it, and the flowing
	// grid below stands instead.
	if rows, ok := cellRows(ctx, runs); ok {
		widest := 0
		for _, row := range rows {
			widest = max(widest, len(row))
		}
		if widest >= 2 && !(widest > 2 && gridTooWide(plainCells, widest, lineChars)) {
			return authorPlan{entries: entries, rows: rows, fromPage: true}, true
		}
	}
	// The printed column count, narrowed only where a cell's unbreakable segment (a long
	// address) will not stand in it; the cells then reflow in fewer columns, still side by
	// side as printed.
	count := min(columns, len(entries))
	for count > 2 && gridTooWide(plainCells, count, lineChars) {
		count--
	}
	if count < 2 {
		return authorPlan{}, false
	}
	return authorPlan{entries: entries, columns: count, fromPage: true}, true
}

// cellRows: the printed rows of grouped cells, read off each run's first author's line:
// the runs in order, grouped by that line (the lines never go back up). False when the
// layout was not read, or a later run's first name stands on an earlier line.
func cellRows(ctx *core.Ctx, runs [][]int) ([][]int, bool) {
	layout, ok := readAuthorLayout(ctx)
	if !ok {
		return nil, false
	}
	lineOf := make([]int, len(layout.boxes))
	for lineIndex, line := range layout.lines {
		for _, author := range line {
			lineOf[author] = lineIndex
		}
	}
	rows := [][]int{}
	lastLine := -1
	for cell, run := range runs {
		line := lineOf[run[0]]
		if line < lastLine {
			return nil, false
		}
		if line == lastLine {
			rows[len(rows)-1] = append(rows[len(rows)-1], cell)
		} else {
			rows = append(rows, []int{cell})
			lastLine = line
		}
	}
	return rows, true
}

// authorCells: one cell per run of consecutive authors the layout sets in one column
// sharing their (printed) affiliation lines (a new cell where the column changes, or the
// affiliations do): each author's name, the run's affiliation lines once, then the run's
// addresses. assign is the layout column per author (authorLayoutColumns).
func authorCells(ctx *core.Ctx, assign []int) (entries []authorEntry, plainCells [][]string, runs [][]int) {
	for start := 0; start < len(fm(ctx).authors); {
		end := start + 1
		key := authorAffiliationKey(ctx, fm(ctx).authors[start])
		for end < len(fm(ctx).authors) && assign[end] == assign[start] &&
			authorAffiliationKey(ctx, fm(ctx).authors[end]) == key {
			end++
		}
		cell, plain := authorCell(ctx, fm(ctx).authors[start:end])
		entries = append(entries, cell)
		plainCells = append(plainCells, plain)
		run := make([]int, end-start)
		for index := range run {
			run[index] = start + index
		}
		runs = append(runs, run)
		start = end
	}
	return entries, plainCells, runs
}

// authorCell: one grid cell for a run of authors: their names, the run's affiliation lines
// once, then their addresses.
func authorCell(ctx *core.Ctx, run []AuthorInfo) (authorEntry, []string) {
	lines, plain := []authorLine{}, []string{}
	for _, author := range run {
		lines = append(lines, nameLine(author))
		plain = append(plain, author.Name+marksPlain(authorMarks(author)))
	}
	seen := map[string]bool{}
	for _, author := range run {
		for _, affiliation := range affiliationLinesOf(ctx, author) {
			if !seen[affiliation] {
				seen[affiliation] = true
				lines = append(lines, affiliationPiece(affiliation, nil))
				plain = append(plain, affiliationMeasured(affiliation, gridLineChars(ctx))...)
			}
		}
	}
	for _, author := range run {
		for _, email := range author.Emails {
			if printsEmail(ctx, author, email) {
				lines = append(lines, authorLine{pieces: []authorPiece{emailPiece(author, email)}})
				plain = append(plain, marksPlain(fm(ctx).emailMarks[email])+email)
			}
		}
	}
	return authorEntry{lines: lines}, plain
}

// affiliationLinesOf: an author's affiliation lines as the author blocks printed them (the
// shared list's filter, frontaffil.go).
func affiliationLinesOf(ctx *core.Ctx, author AuthorInfo) []string {
	lines := []string{}
	for _, affiliation := range author.Affiliations {
		if !isAuthorName(ctx, affiliation) && printedInAuthorBlocks(ctx, affiliation) {
			lines = append(lines, affiliation)
		}
	}
	return lines
}

// authorAffiliationKey: the run key of an author's printed affiliation lines.
func authorAffiliationKey(ctx *core.Ctx, author AuthorInfo) string {
	keys := make([]string, 0)
	for _, line := range affiliationLinesOf(ctx, author) {
		keys = append(keys, markup.ComparableText(line))
	}
	slices.Sort(keys)
	return strings.Join(keys, "\x00")
}

// authorNameBox: one author's name on page 1 as the layout recorded it: its first word's box
// (the row reading) and its whole name's box (the flowing reading), centres in points, and
// start/end the name's word indexes in the layout words (the chain reading joins neighbours
// through the words printed between them).
type authorNameBox struct {
	first       [4]float64
	full        [4]float64
	centre      float64
	baselineY   float64
	hasBaseline bool
	start       int
	end         int
}

// authorLayout: the page-1 author arrangement as the layout words print it: the names'
// boxes, the words, the printed lines (authors per line, in printed order), and the page's
// own space width (the median gap inside a name), against which a step between printed
// words is a space or a column gutter.
type authorLayout struct {
	boxes     []authorNameBox
	words     []pagesetup.LayoutWord
	lines     [][]int
	space     float64
	widths    float64 // median name width, the fallback space when no name has two words
	fromRoles bool
	rolePage  int64
	roleBoxes [][4]float64
}

// readAuthorLayout: the layout reading. The names' own words on page 1 say where each name stands and what is
// printed between two of them, so they are read first; the collector's role_layout boxes (one whole author entry
// each, its affiliation lines and any note printed with it included) place the words: a name found outside its
// author's box is another print of it. The boxes alone stand where the names are not found as words.
func readAuthorLayout(ctx *core.Ctx) (*authorLayout, bool) {
	roles, placed := readRoleLayout(ctx)
	words, found := readWordLayout(ctx, authorNames(ctx))
	if found && (!placed || words.standsIn(roles)) {
		return words, true
	}
	return roles, placed
}

// standsIn: every name's first word stands in its author's role box on page 1, the words' page.
func (layout *authorLayout) standsIn(roles *authorLayout) bool {
	if roles.rolePage != 1 {
		return false
	}
	for index, box := range layout.boxes {
		x, y := (box.first[0]+box.first[2])/2, (box.first[1]+box.first[3])/2
		entry := roles.boxes[index].full
		if x < entry[0] || x > entry[2] || y < entry[1] || y > entry[3] {
			return false
		}
	}
	return true
}

// readWordLayout: the layout read from the page-1 words that print the names.
func readWordLayout(ctx *core.Ctx, names []string) (*authorLayout, bool) {
	boxes, words, found := nameBoxes(ctx, names)
	if !found || len(boxes) < 2 {
		return nil, false
	}
	layout := &authorLayout{boxes: boxes, words: words}
	gaps := []float64{}
	for _, box := range boxes {
		for at := box.start; at < box.end; at++ {
			if gap := wordBox(words[at+1])[0] - wordBox(words[at])[2]; gap > 0 {
				gaps = append(gaps, gap)
			}
		}
	}
	if len(gaps) > 0 {
		sort.Float64s(gaps)
		layout.space = gaps[len(gaps)/2]
	}
	finalizeAuthorLayout(layout)
	return layout, true
}

func finalizeAuthorLayout(layout *authorLayout) {
	boxes := layout.boxes
	widths := make([]float64, len(boxes))
	for index, box := range boxes {
		widths[index] = box.full[2] - box.full[0]
	}
	sort.Float64s(widths)
	layout.widths = widths[len(widths)/2]
	// Printed lines: names whose first words stand on one line (baseline/centre within 4pt of the
	// line's first), in printed (left-to-right) order within the line.
	order := make([]int, len(boxes))
	for index := range order {
		order[index] = index
	}
	lineRefY := func(index int) float64 {
		box := boxes[index]
		if box.hasBaseline {
			return box.baselineY
		}
		return (box.first[1] + box.first[3]) / 2
	}
	sort.Slice(order, func(i, j int) bool {
		if lineRefY(order[i]) != lineRefY(order[j]) {
			return lineRefY(order[i]) < lineRefY(order[j])
		}
		return boxes[order[i]].full[0] < boxes[order[j]].full[0]
	})
	lineY := 0.0
	for _, index := range order {
		if len(layout.lines) == 0 || lineRefY(index)-lineY > 4 {
			layout.lines = append(layout.lines, []int{index})
			lineY = lineRefY(index)
		} else {
			layout.lines[len(layout.lines)-1] = append(layout.lines[len(layout.lines)-1], index)
		}
	}
	for _, line := range layout.lines {
		// The first word's box orders names on the line: a name that wraps has its
		// whole-name box reaching back to the next line's left margin.
		sort.Slice(line, func(i, j int) bool { return boxes[line[i]].first[0] < boxes[line[j]].first[0] })
	}
}

// contiguous: the printed lines, taken in order, are the authors in order (a name
// paragraph's wrap, or blocks in rows): the rows read off them place every author once.
func (layout *authorLayout) contiguous() bool {
	at := 0
	for _, line := range layout.lines {
		for _, author := range line {
			if author != at {
				return false
			}
			at++
		}
	}
	return at == len(layout.boxes)
}

// joined: two names next to each other on a printed line are set in one running text (a
// comma, a mark, "and" between them, each step a space wide) rather than in separate
// cells (one empty step, the gutter). Steps are measured against the page's own space:
// inside names, words stand a space apart, and a flowing join steps neighbour to
// neighbour at that distance however many mark words stand between the names.
func (layout *authorLayout) joined(previous, next int) bool {
	if layout.space > 0 {
		return layout.chainStep(previous, next) <= 3*layout.space
	}
	gap := layout.boxes[next].full[0] - layout.boxes[previous].full[2]
	return layout.widths > 0 && gap < 0.35*layout.widths
}

// chainStep: the widest step from the previous name's last word to the next name's first
// word along their printed line, over the words printed between them (marks, commas).
func (layout *authorLayout) chainStep(previous, next int) float64 {
	prev, nextBox := layout.boxes[previous], layout.boxes[next]
	centreY := float64((prev.first[1] + prev.first[3]) / 2)
	tolerance := max(5, prev.first[3]-prev.first[1])
	chain := [][4]float64{wordBox(layout.words[prev.end])}
	for at, word := range layout.words {
		if (at >= prev.start && at <= prev.end) || (at >= nextBox.start && at <= nextBox.end) {
			continue
		}
		box := wordBox(word)
		if box[2]-box[0] <= 0 {
			continue
		}
		if math.Abs(float64((box[1]+box[3])/2)-centreY) > tolerance {
			continue
		}
		if box[0] < prev.full[2]-1 || box[2] > nextBox.full[0]+1 {
			continue
		}
		chain = append(chain, box)
	}
	chain = append(chain, wordBox(layout.words[nextBox.start]))
	sort.Slice(chain, func(i, j int) bool { return chain[i][0] < chain[j][0] })
	step := 0.0
	for at := 1; at < len(chain); at++ {
		step = max(step, chain[at][0]-chain[at-1][2])
	}
	return step
}

// linePairs: the joined reading of the names next to each other on a line: whether any
// pair joins, and whether every pair on a line joins (a flowing paragraph; a row of cells
// has none joined, and a mix is neither and keeps today's output).
func (layout *authorLayout) anyJoined() (anyJoined, allJoined bool) {
	pairs, joinedPairs := 0, 0
	for _, line := range layout.lines {
		for at := 1; at < len(line); at++ {
			pairs++
			if layout.joined(line[at-1], line[at]) {
				joinedPairs++
			}
		}
	}
	return joinedPairs > 0, pairs > 0 && joinedPairs == pairs
}

// authorLayoutColumns: the column count the page-1 layout sets the author names in, and
// whether the layout was read at all: the names' centres cluster into columns (a centre more
// than 40pt from the cluster so far opens the next), at least two columns, and the names do
// not flow: no two names on a line joined by running text (a paragraph, not cells). No layout
// words, or a name the layout does not print as consecutive
// words, gives no columns and today's output stands.
func authorLayoutColumns(ctx *core.Ctx) (assign []int, columns int, ok bool) {
	layout, found := readAuthorLayout(ctx)
	if !found {
		return nil, 0, false
	}
	if anyJoined, _ := layout.anyJoined(); anyJoined {
		return nil, 0, false
	}
	boxes := layout.boxes
	// Cluster the centres: a centre more than 40pt beyond the nearest centre so far opens
	// the next column, and each author takes their centre's column.
	order := make([]int, len(boxes))
	for index := range order {
		order[index] = index
	}
	sort.Slice(order, func(i, j int) bool { return boxes[order[i]].centre < boxes[order[j]].centre })
	assign = make([]int, len(boxes))
	previous := boxes[order[0]].centre
	for _, index := range order {
		if boxes[index].centre-previous > 40 {
			columns++
		}
		assign[index] = columns
		previous = boxes[index].centre
	}
	columns++
	if columns < 2 {
		return nil, 0, false
	}
	return assign, columns, true
}

func authorNames(ctx *core.Ctx) []string {
	names := make([]string, len(fm(ctx).authors))
	for index, author := range fm(ctx).authors {
		names[index] = author.Name
	}
	return names
}

// nameBoxes: each name searched as consecutive layout words on page 1, in
// order; false when a name is not found that way (printed with initials, fused, or
// absent on page 1). A word reads as its whole text, or as any of its runs of full-size
// glyphs where a script mark is fused with it (PrintedParts: "D’Onofrioa," reads
// "D’Onofrio", so the name is found on the author line rather than in the e-mail footnote
// that prints it again, test/cases/20261215-author-rows).
func nameBoxes(ctx *core.Ctx, names []string) ([]authorNameBox, []pagesetup.LayoutWord, bool) {
	words, tokens := readableWords(ctx.Doc.FirstWords)
	if len(words) == 0 {
		return nil, nil, false
	}
	boxes := make([]authorNameBox, 0, len(names))
	from := 0
	for _, name := range names {
		box, ok := nameBoxAt(words, tokens, name, from)
		if !ok {
			return nil, nil, false
		}
		boxes = append(boxes, box)
		from = box.end + 1
	}
	return boxes, words, true
}

// readableWords: the words with a box, and how each reads: its whole text, or a run of its full-size glyphs.
func readableWords(first []pagesetup.LayoutWord) ([]pagesetup.LayoutWord, [][]string) {
	words := []pagesetup.LayoutWord{}
	tokens := [][]string{}
	for _, word := range first {
		if len(word.Boxes) == 0 {
			continue
		}
		words = append(words, word)
		readings := []string{markup.ComparableText(word.Text)}
		for _, part := range word.PrintedParts() {
			readings = append(readings, markup.ComparableText(part))
		}
		tokens = append(tokens, readings)
	}
	return words, tokens
}

// nameBoxAt: one author's name box: its tokens searched as consecutive words from `from` on
// (after the previous author's name, so repeated names or title words bind no earlier box).
func nameBoxAt(words []pagesetup.LayoutWord, tokens [][]string, name string, from int) (authorNameBox, bool) {
	parts := []string{}
	for token := range strings.FieldsSeq(name) {
		if flat := markup.ComparableText(token); flat != "" {
			parts = append(parts, flat)
		}
	}
	at := findTokens(tokens, parts, from)
	if at < 0 {
		return authorNameBox{}, false
	}
	full := wordBox(words[at])
	for _, word := range words[at : at+len(parts)] {
		box := wordBox(word)
		full[0], full[1] = min(full[0], box[0]), min(full[1], box[1])
		full[2], full[3] = max(full[2], box[2]), max(full[3], box[3])
	}
	first := wordBox(words[at])
	return authorNameBox{first: first, full: full, centre: (full[0] + full[2]) / 2, start: at, end: at + len(parts) - 1}, true
}

// findTokens: the index of parts as consecutive words from `from` on, each equal to one of
// the word's readings, or -1.
func findTokens(tokens [][]string, parts []string, from int) int {
	for start := max(from, 0); start+len(parts) <= len(tokens); start++ {
		match := true
		for offset, token := range parts {
			match = match && slices.Contains(tokens[start+offset], token)
		}
		if match {
			return start
		}
	}
	return -1
}

// wordBox: a layout word's first box.
func wordBox(word pagesetup.LayoutWord) [4]float64 {
	box := [4]float64{}
	if len(word.Boxes) == 0 {
		return box
	}
	for index := range box {
		if index < len(word.Boxes[0]) {
			box[index] = word.Boxes[0][index]
		}
	}
	return box
}

package typstmath

import (
	"math"
	"slices"
	"strconv"
	"strings"

	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
	"github.com/sarielhp/relatex/internal/xmltree"
)

// Binomial fences, stacked cases rows, space runs, alignment tables and brace tables.

// binomAt: (mfrac with linethickness 0) is \binom / {k \choose 2} (papers4/0864).
func (m *MathWriter) binomAt(nodes []*xmltree.Node, index int) (string, int, bool) {
	if index+2 >= len(nodes) || nodes[index].Name != "mo" || strtext.Strip(nodes[index].Content()) != "(" ||
		nodes[index+1].Name != "mfrac" || !isBinom(nodes[index+1]) ||
		nodes[index+2].Name != "mo" || strtext.Strip(nodes[index+2].Content()) != ")" {
		return "", 0, false
	}
	frac := nodes[index+1]
	return "binom(" + argument(m.partOf(frac, 0)) + ", " + argument(m.partOf(frac, 1)) + ")", 3, true
}

func isBinom(frac *xmltree.Node) bool {
	thickness, ok := frac.Attrs["linethickness"]
	return ok && Length(thickness) == 0
}

// casesStackAt: a cases whose rows start with & is not an mtable: LuaMML stacks the rows
// as absolutely positioned mpadded chunks after the brace (papers4/1144, 2_method.tex:8).
func (m *MathWriter) casesStackAt(nodes []*xmltree.Node, index int) (string, int, bool) {
	if nodes[index].Name != "mo" || strtext.Strip(nodes[index].Content()) != "{" {
		return "", 0, false
	}
	// IOPart \cases is \left\{ + \ialign: an mspace stands between the brace and the
	// stacked rows (papers5/1280), so spaces there are skipped.
	stack := index + 1
	for stack < len(nodes) && nodes[stack].Name == "mspace" {
		stack++
	}
	if stack >= len(nodes) || nodes[stack].Name != "mpadded" {
		return "", 0, false
	}
	if _, drawn := m.ruleDrawing(nodes[stack]); drawn {
		return "", 0, false // a tableau after a brace, in a set of tableaux
	}
	if grid, ok := m.arrayOf(nodes[stack]); ok {
		return grid.cases(), stack - index + 1, true
	}
	rows, ok := m.stackRows(nodes[stack])
	if !ok || len(rows) < 2 {
		return "", 0, false
	}
	cells := make([]string, len(rows))
	for i, row := range rows {
		cells[i] = argument(strings.Join(row, " & "))
	}
	return "cases(" + strings.Join(cells, ", ") + ")", stack - index + 1, true
}

// spaceTokenForWidth: a width in points as Typst math space: the named spaces, or an
// exact #h for a wide run.
func spaceTokenForWidth(width float64) string {
	switch {
	case width < 1.2:
		return ""
	case width < 2.0:
		return "thin"
	case width < 2.5:
		return "med"
	case width < 6.0:
		return "thick"
	case width < 15:
		return "quad"
	}
	return "#h(" + formatPt(width) + "pt)"
}

// formatPt: a point width without trailing zeros (44.838, 20).
func formatPt(width float64) string {
	text := strconv.FormatFloat(width, 'f', 3, 64)
	text = strings.TrimRight(text, "0")
	text = strings.TrimRight(text, ".")
	if text == "-0" || text == "" {
		return "0"
	}
	return text
}

// isSpaceToken: a token that prints only space (a named space or an exact #h).
// A composite token that merely starts with an #h (a whole sub-sequence whose
// first piece is a wide space, papers/0060's align continuation cells) is
// formula, not space: only the exact "#h(<width>pt)" form counts.
func isSpaceToken(token string) bool {
	if spaceNames[token] {
		return true
	}
	if !strings.HasPrefix(token, "#h(") || !strings.HasSuffix(token, "pt)") {
		return false
	}
	digits := token[len("#h(") : len(token)-len("pt)")]
	if digits == "" {
		return false
	}
	for _, char := range digits {
		if (char < '0' || char > '9') && char != '.' {
			return false
		}
	}
	return true
}

// dropTrailingSpaceTokens: invisible spacing at a sequence's end prints nothing the
// model prints (papers2/0438: a display ending in a comma trailed by spacing tokens).
func dropTrailingSpaceTokens(tokens []string) []string {
	for len(tokens) > 0 && isSpaceToken(tokens[len(tokens)-1]) {
		tokens = tokens[:len(tokens)-1]
	}
	return tokens
}

func with(set map[*xmltree.Node]bool, node *xmltree.Node) map[*xmltree.Node]bool {
	if set == nil {
		set = map[*xmltree.Node]bool{}
	}
	set[node] = true
	return set
}

// spaceRunAt: a run of consecutive mspace siblings is one space of the summed width
// (papers/0060 align continuations: 18 and 29 mspaces of 2.491pt printed as repeated
// "med"). A single wide mspace is exact too; a run carrying a negative width (a cursor
// move, a phantom accent's glue) or a mathbackground keeps the per-node path.
func (m *MathWriter) spaceRunAt(nodes []*xmltree.Node, index int) (string, int, bool) {
	if nodes[index].Name != "mspace" || m.noRun[nodes[index]] {
		return "", 0, false
	}
	width := 0.0
	end := index
	for end < len(nodes) && nodes[end].Name == "mspace" {
		if _, ok := nodes[end].Attrs["mathbackground"]; ok || negativeSpace(nodes[end]) {
			for _, node := range nodes[index : end+1] {
				m.noRun = with(m.noRun, node)
			}
			return "", 0, false
		}
		width += Length(nodes[end].Attrs["width"])
		end++
	}
	if end-index == 1 && width < 15 {
		return "", 0, false
	}
	if width < 1.2 {
		return "", end - index, true
	}
	return "#h(" + formatPt(width) + "pt)", end - index, true
}

// stackedAlignment: a sequence of positioned mpadded chunks at two or more voffsets
// is an alignment LuaMML did not record as a table (an aligned with \left\{
// continuations in a widetext display, papers3/0528; an equation's split,
// papers4/1035): rows by voffset, cells by the lspace columns non-space chunks start
// in most rows. Space-only chunks join the cell they fall in, so a phantom keeps its
// width inside its cell. Only a real alignment takes this path: at least two segments
// in some row, at least three rows, or the lines of a display (displayLines), so another two-row stack (an
// underbrace's label, a script below its base) converts exactly as before.
func (m *MathWriter) stackedAlignment(nodes []*xmltree.Node) (string, bool) {
	chunks, rowCount, ok := m.stackedChunks(nodes)
	if !ok || rowCount < 2 {
		return "", false
	}
	lines := displayLines(chunks)
	boundaries, ok := columnBoundaries(chunks, rowCount)
	if lines {
		boundaries, ok = lineBoundaries(chunks, boundaries), true
	}
	if !ok {
		return "", false
	}
	if !lines && !alignmentMulti(chunks, boundaries, rowCount) {
		// A row may start left of the column the rows share: the left side of an equation, over its second line.
		if boundaries = lineBoundaries(chunks, boundaries); !alignmentMulti(chunks, boundaries, rowCount) {
			return "", false
		}
	}
	return joinStackedRows(stackedCells(chunks, boundaries, rowCount), boundaries)
}

// displayLines: whether the printed chunks are the lines of a display: every one is a box of its own in display style,
// which no label or script over another is. LuaMML records so an equation its author broke by hand or with split; run
// together its lines were scaled down until they fitted one (papers3/0757 eq. (27)).
func displayLines(chunks []stackChunk) bool {
	return !slices.ContainsFunc(chunks, func(entry stackChunk) bool { return !entry.isSpace && !entry.display })
}

// lineBoundaries: where the columns of display lines start: one more where a line starts left of the lines' common
// column (the left side of a split, printed once), and a single one for lines with no common column.
func lineBoundaries(chunks []stackChunk, boundaries []float64) []float64 {
	if len(boundaries) == 0 {
		return []float64{0}
	}
	for _, entry := range chunks {
		if !entry.isSpace && entry.lspace < boundaries[0] {
			return slices.Insert(boundaries, 0, 0)
		}
	}
	return boundaries
}

// baselineSpread is how far apart, in points, the voffsets of two boxes of one row may be: a bare accented letter is
// recorded 2.5 points above the box beside it (papers2/0433 eq. (22)).
const baselineSpread = 4.0

// stackRowsAt numbers the rows of a stack: a chunk that prints is in the row of its voffset, or in the row of the
// printing chunk before it when it stands to its right on the same baseline.
type stackRowsAt struct {
	byOffset map[float64]int
	count    int
	last     *xmltree.Node
	lastRow  int
}

func (rows *stackRowsAt) add(node *xmltree.Node) int {
	offset := Length(node.Attrs["voffset"])
	at, seen := rows.byOffset[offset]
	if !seen {
		at = rows.count
		if rows.last != nil && Length(node.Attrs["lspace"]) > Length(rows.last.Attrs["lspace"]) &&
			sameRow(rise(rows.last), rise(node), offset-Length(rows.last.Attrs["voffset"])) {
			at = rows.lastRow
		} else {
			rows.count++
		}
		rows.byOffset[offset] = at
	}
	rows.last, rows.lastRow = node, at
	return at
}

// nearest is the row next to a voffset: the row of a space, which prints nothing and makes no row.
func (rows *stackRowsAt) nearest(offset float64) int {
	row, best := 0, math.Inf(1)
	for at, index := range rows.byOffset {
		if gap := math.Abs(at - offset); gap < best || gap == best && index < row {
			row, best = index, gap
		}
	}
	return row
}

// stackChunk: one positioned piece of a stacked display: its row (by voffset
// first appearance, stackRowsAt), its lspace column start, its printed text, or a
// space-only chunk's width.
type stackChunk struct {
	row     int
	lspace  float64
	text    string
	width   float64
	isSpace bool
	display bool // a box of its own in display style
}

func (m *MathWriter) stackedChunks(nodes []*xmltree.Node) ([]stackChunk, int, bool) {
	if len(nodes) < 2 || slices.ContainsFunc(nodes, func(node *xmltree.Node) bool { return !positionedChunk(node) }) {
		return nil, 0, false
	}
	chunks := []stackChunk{}
	spaces := map[int]float64{}
	rows := stackRowsAt{byOffset: map[float64]int{}}
	for _, node := range nodes {
		content := unwrapSingle(node)
		entry := stackChunk{lspace: Length(node.Attrs["lspace"])}
		if content.Name == "mspace" {
			entry.isSpace = true
			entry.width = max(Length(content.Attrs["width"]), 0)
			spaces[len(chunks)] = Length(node.Attrs["voffset"])
			chunks = append(chunks, entry)
			continue
		}
		if entry.text = m.node(content); entry.text == "" {
			continue
		}
		entry.display = content.Name == "mstyle" && content.Attrs["displaystyle"] == "true"
		entry.row = rows.add(node)
		chunks = append(chunks, entry)
	}
	for index, offset := range spaces {
		chunks[index].row = rows.nearest(offset)
	}
	return chunks, rows.count, true
}

// columnBoundaries: the lspace values where a non-space chunk starts in at
// least half the rows (and at least two), ascending.
func columnBoundaries(chunks []stackChunk, rowCount int) ([]float64, bool) {
	threshold := int(math.Max(2, math.Ceil(float64(rowCount)/2)))
	byColumn := map[string]map[int]bool{}
	startAt := map[string]float64{}
	for _, entry := range chunks {
		if entry.isSpace {
			continue
		}
		key := strconv.FormatFloat(entry.lspace, 'f', 3, 64)
		startAt[key] = entry.lspace
		if byColumn[key] == nil {
			byColumn[key] = map[int]bool{}
		}
		byColumn[key][entry.row] = true
	}
	boundaries := []float64{}
	for key, rows := range byColumn {
		if len(rows) >= threshold {
			boundaries = append(boundaries, startAt[key])
		}
	}
	if len(boundaries) == 0 {
		return nil, false
	}
	slices.Sort(boundaries)
	return boundaries, true
}

// columnOf: the column a chunk at lspace starts in (the last boundary at or
// before it).
func columnOf(boundaries []float64, lspace float64) int {
	at := 0
	for index, boundary := range boundaries {
		if boundary <= lspace+0.0005 {
			at = index
		}
	}
	return at
}

// alignmentMulti: a real alignment has at least two segments in some row, or
// at least three rows.
func alignmentMulti(chunks []stackChunk, boundaries []float64, rowCount int) bool {
	if rowCount >= 3 {
		return true
	}
	segments := map[int]map[int]bool{}
	for _, entry := range chunks {
		if entry.isSpace {
			continue
		}
		if segments[entry.row] == nil {
			segments[entry.row] = map[int]bool{}
		}
		segments[entry.row][columnOf(boundaries, entry.lspace)] = true
	}
	for _, cols := range segments {
		if len(cols) >= 2 {
			return true
		}
	}
	return false
}

// stackedCells: per row and column, the cell's chunks in lspace order; runs of
// space chunks sum to one space token inside the cell.
func stackedCells(chunks []stackChunk, boundaries []float64, rowCount int) [][]string {
	cells := make([][]string, rowCount)
	for row := range cells {
		cells[row] = make([]string, len(boundaries))
	}
	for row := range rowCount {
		for col := range boundaries {
			cells[row][col] = stackedCellText(chunks, boundaries, row, col)
		}
	}
	return cells
}

func stackedCellText(chunks []stackChunk, boundaries []float64, row, col int) string {
	here := []stackChunk{}
	for _, entry := range chunks {
		if entry.row == row && columnOf(boundaries, entry.lspace) == col {
			here = append(here, entry)
		}
	}
	slices.SortStableFunc(here, func(a, b stackChunk) int {
		switch {
		case a.lspace < b.lspace:
			return -1
		case a.lspace > b.lspace:
			return 1
		}
		return 0
	})
	tokens := []string{}
	width := 0.0
	flush := func() {
		if width > 0 {
			if token := spaceTokenForWidth(width); token != "" {
				tokens = append(tokens, token)
			}
			width = 0
		}
	}
	for _, entry := range here {
		if entry.isSpace {
			width += entry.width
			continue
		}
		flush()
		tokens = append(tokens, entry.text)
	}
	flush()
	return strings.Join(dropTrailingSpaceTokens(tokens), " ")
}

// joinStackedRows: drop columns no row prints in and rows no column prints in,
// join cells by & and rows by \.
func joinStackedRows(cells [][]string, boundaries []float64) (string, bool) {
	present := []int{}
	for col := range boundaries {
		for row := range cells {
			if cells[row][col] != "" {
				present = append(present, col)
				break
			}
		}
	}
	rows := []string{}
	for _, row := range cells {
		parts := []string{}
		for _, col := range present {
			parts = append(parts, row[col])
		}
		if strings.TrimSpace(strings.Join(parts, " ")) == "" {
			continue
		}
		rows = append(rows, strings.Join(parts, " & "))
	}
	if len(rows) < 2 {
		return "", false
	}
	return JoinLines(rows), true
}

// stackRows: positioned mpadded chunks grouped into rows (stackRowsAt), ordered by lspace within
// the row, first-appearance order of rows; pure-space chunks are filler and drop out.
func (m *MathWriter) stackRows(stack *xmltree.Node) ([][]string, bool) {
	node := unwrapSingle(stack)
	chunks := node.Elements()
	if len(chunks) == 0 {
		return nil, false
	}
	type placed struct {
		lspace float64
		text   string
	}
	rows := [][]placed{}
	numbered := stackRowsAt{byOffset: map[float64]int{}}
	for _, chunk := range chunks {
		if chunk.Name != "mpadded" {
			return nil, false
		}
		content := unwrapSingle(chunk)
		if content.Name == "mspace" {
			continue
		}
		text := m.sized(m.size.part(), func() string { return m.node(content) })
		if text == "" {
			continue
		}
		at := numbered.add(chunk)
		if at == len(rows) {
			rows = append(rows, nil)
		}
		rows[at] = append(rows[at], placed{Length(chunk.Attrs["lspace"]), text})
	}
	result := [][]string{}
	for _, row := range rows {
		if len(row) == 0 {
			continue
		}
		slices.SortStableFunc(row, func(a, b placed) int {
			switch {
			case a.lspace < b.lspace:
				return -1
			case a.lspace > b.lspace:
				return 1
			}
			return 0
		})
		cells := make([]string, len(row))
		for i, cell := range row {
			cells[i] = cell.text
		}
		result = append(result, cells)
	}
	return result, len(result) > 0
}

// unwrapSingle: descend mpadded/mrow wrappers that hold exactly one element, and the mstyle around a formula in a box in a script, which
// states no size for Typst (decision 246: the periods of a small \vdots, papers/0097).
func unwrapSingle(node *xmltree.Node) *xmltree.Node {
	for (node.Name == "mpadded" || node.Name == "mrow" || levelOnly(node)) && len(node.Elements()) == 1 {
		node = node.Elements()[0]
	}
	return node
}

func levelOnly(node *xmltree.Node) bool {
	return node.Name == "mstyle" && len(node.Attrs) == 1 && node.Attrs["scriptlevel"] == "0"
}

// alignmentClasses are the mtable classes LuaMML gives alignment environments: their rows
// are equation rows (cells joined by &, rows by \), not a matrix (papers2/0469 eqnarray,
// an aligned nested in an align).
func isAlignmentClass(class string) bool {
	switch class {
	case "align", "aligned", "alignat", "alignedat", "flalign", "gather", "gathered", "multline", "split", "eqnarray":
		return true
	}
	return strings.HasPrefix(class, "align")
}

// isAlignedColumns: an aligned nested in an align has no class, only the alternating
// right/left column alignment LuaMML gives it (papers4/1144: "right left right").
func isAlignedColumns(columnalign string) bool {
	tokens := strtext.Fields(columnalign)
	if len(tokens) < 2 {
		return false
	}
	for i, token := range tokens {
		want := "right"
		if i%2 == 1 {
			want = "left"
		}
		if token != want && token != map[string]string{"right": "left", "left": "right"}[want] {
			return false
		}
		if i > 0 && token == tokens[i-1] {
			return false
		}
	}
	return true
}

// alignmentRows: one equation's rows: cells by &, rows by \, :equation-label cells dropped.
func (m *MathWriter) alignmentRows(table *xmltree.Node) string {
	rows := []string{}
	for _, row := range table.Elements() {
		rows = append(rows, strings.Join(m.rowCells(row), " & "))
	}
	return JoinLines(rows)
}

// rowCells: the cells of one equation row, its :equation-label cell dropped. Typst sets the columns of an alignment
// right and left in turn. An eqnarray has three, right, centre and left: its third would be set right, each line of it
// away from its sign (papers5/1352 eq. (6.26)), so an empty column stands before it.
func (m *MathWriter) rowCells(row *xmltree.Node) []string { return m.rowCellsBy(row, m.alignedCell) }

// rowCellsBy is rowCells with each cell written by write.
func (m *MathWriter) rowCellsBy(row *xmltree.Node, write func(*xmltree.Node) string) []string {
	cells, centred := []string{}, false
	for _, cell := range row.Elements() {
		if cell.Attrs["intent"] == ":equation-label" {
			continue
		}
		if centred && cell.Attrs["columnalign"] == "left" && len(cells)%2 == 0 {
			cells = append(cells, "")
		}
		centred = cell.Attrs["columnalign"] == "center"
		cells = append(cells, write(cell))
	}
	return cells
}

// braceTable: an underbrace/overbrace LuaMML draws as a two-row table whose one row is the
// lone brace glyph (papers6/0383: munder over mat(content; ⏟), the label outside; papers4/1144:
// the label is the outer table's other row). Returns the Typst name, the content text, and
// the label text when the table itself carries it.
func (m *MathWriter) braceTable(table *xmltree.Node) (string, string, string, bool, bool) {
	if table.Name != "mtable" {
		return "", "", "", false, false
	}
	rows := table.Elements()
	if len(rows) != 2 {
		return "", "", "", false, false
	}
	cells := make([]*xmltree.Node, 2)
	for i, row := range rows {
		rowCells := row.Elements()
		if len(rowCells) != 1 {
			return "", "", "", false, false
		}
		cells[i] = rowCells[0]
	}
	if name, ok := braceName(cells[1]); ok && name == "underbrace" {
		return name, m.sequence(cells[0].Elements()), "", false, true
	}
	if name, ok := braceName(cells[0]); ok && name == "overbrace" {
		return name, m.sequence(cells[1].Elements()), "", false, true
	}
	nested := []struct {
		cell, label *xmltree.Node
		want        string
	}{
		{cells[0], cells[1], "underbrace"},
		{cells[1], cells[0], "overbrace"},
	}
	for _, cand := range nested {
		if inner := soleElement(cand.cell); inner != nil && inner.Name == "mtable" {
			if name, content, _, labelled, ok := m.braceTable(inner); ok && !labelled && name == cand.want {
				return name, content, m.sized(m.size.script(), func() string { return m.sequence(cand.label.Elements()) }), true, true
			}
		}
	}
	return "", "", "", false, false
}

// soleElement: a cell's only element, unwrapped through single-child wrappers; nil unless one.
func soleElement(cell *xmltree.Node) *xmltree.Node {
	elements := cell.Elements()
	if len(elements) != 1 {
		return nil
	}
	return unwrapSingle(elements[0])
}

// braceLimits: an munder/mover over a brace table is underbrace/overbrace with the
// under/over part as its label.
func (m *MathWriter) braceLimits(base, under, over *xmltree.Node) (string, bool) {
	if base.Name != "mtable" {
		return "", false
	}
	name, content, _, labelled, ok := m.braceTable(base)
	if !ok || labelled {
		return "", false
	}
	matches := (name == "underbrace" && under != nil && over == nil) || (name == "overbrace" && over != nil && under == nil)
	if !matches {
		return "", false
	}
	mark := under
	if mark == nil {
		mark = over
	}
	if label := m.script(mark); label != "" {
		return name + "(" + argument(content) + ", " + argument(label) + ")", true
	}
	return name + "(" + argument(content) + ")", true
}

// braceName: a cell holding only the brace glyph, as its Typst function name.
func braceName(cell *xmltree.Node) (string, bool) {
	node := soleElement(cell)
	if node == nil {
		return "", false
	}
	if node.Name != "mo" {
		return "", false
	}
	switch strtext.Strip(node.Content()) {
	case "⏟":
		return "underbrace", true
	case "⏞":
		return "overbrace", true
	}
	return "", false
}

// boldIdentifier: mathvariant="bold" on a plain character (\mathbf{H}): Typst's bold upright
// form. A character already in a bold alphanumeric block keeps symbol's bold form.
func boldIdentifier(text string) string {
	letters := 0
	for _, char := range text {
		if letter(string(char)) {
			letters++
		}
	}
	if letters > 1 {
		var plain strings.Builder
		kinds := []string{}
		for _, char := range text {
			style := decompose(string(char))
			plain.WriteString(style[1])
			if !slices.Contains(kinds, style[0]) {
				kinds = append(kinds, style[0])
			}
		}
		// A word already in one styled alphabet (\bm{\mathcal{WA}} in a bold script block)
		// keeps that style, nested under bold where Typst has no such alphabet.
		if styledKinds(kinds) == 1 {
			for _, kind := range kinds {
				if kind != "" {
					return styledCall(kind, Quote(plain.String()))
				}
			}
		}
		return "bold(" + Quote(plain.String()) + ")"
	}
	if decompose(text)[0] != "" {
		return symbol(text, false)
	}
	name := symbol(text, false)
	if asciiLetter.MatchString(decompose(text)[1]) {
		return "bold(upright(" + name + "))"
	}
	return "bold(" + name + ")"
}

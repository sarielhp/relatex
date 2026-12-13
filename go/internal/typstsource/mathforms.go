package typstsource

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/xmltree"
)

// MathML forms the main writer delegates to: phantom accents, empty-base scripts,
// prime superscripts with subscripts, binom fences, stacked cases rows, brace tables,
// alignment tables and bold math variants (the 2026-12-11 Typst audit fixes).

// phantomAccentAt: LuaMML writes an accent over a scripted base as a mover over phantom
// mspaces, negative mspaces, then the real base as the next sibling (papers5/1185:
// \dot{x}^{[i]} is mover(mspace, ˙), -5.694pt, then msup(x, [i])). The accent belongs on
// that base, its scripts outside: dot(x)^([i]).
func (m *mathWriter) phantomAccentAt(nodes []*xmltree.Node, index int) (string, int, bool) {
	name, negative, ok := phantomAccent(nodes[index])
	if !ok {
		return "", 0, false
	}
	j := index + 1
	for j < len(nodes) && nodes[j].Name == "mspace" {
		negative = negative || negativeSpace(nodes[j])
		j++
	}
	// The LuaMML signature pulls the cursor back over the base with negative mspaces; a
	// space-only base without them is an ordinary space under an accent.
	if j >= len(nodes) || !negative {
		return "", 0, false
	}
	if _, _, ok := phantomAccent(nodes[j]); ok {
		return "", 0, false
	}
	core, sub, sup, scripted := m.scriptParts(nodes[j])
	coreText := m.node(core)
	if coreText == "" {
		return "", 0, false
	}
	accented := strings.Replace(name, accentHole, argument(coreText), 1)
	if !scripted {
		return accented, j - index + 1, true
	}
	if primes, isPrime := primeCount(sup); isPrime {
		accented += strings.Repeat("'", primes)
		if sub != "" {
			accented += "_" + group(sub)
		}
		return accented, j - index + 1, true
	}
	return attach(accented, sub, sup), j - index + 1, true
}

// accentHole marks where the base goes in an accent chain ("dot(macron(\x00))").
const accentHole = "\x00"

// phantomAccent reports the accent of a mover/munder over a base of only mspaces (possibly
// in a row with trailing mspaces that pull the cursor back over the real base), and whether
// that row already carries a negative-width mspace.
func phantomAccent(node *xmltree.Node) (string, bool, bool) {
	switch node.Name {
	case "mpadded", "mstyle":
		if elements := node.Elements(); len(elements) == 1 {
			return phantomAccent(elements[0])
		}
	case "mrow":
		return phantomAccentRow(node.Elements())
	case "mover", "munder":
		return phantomAccentMark(node)
	}
	return "", false, false
}

// phantomAccentRow: a row of a phantom accent and the mspaces that pull the cursor back.
func phantomAccentRow(elements []*xmltree.Node) (string, bool, bool) {
	if len(elements) == 0 {
		return "", false, false
	}
	name, negative, ok := phantomAccent(elements[0])
	if !ok {
		return "", false, false
	}
	for _, rest := range elements[1:] {
		if rest.Name != "mspace" {
			return "", false, false
		}
		negative = negative || negativeSpace(rest)
	}
	return name, negative, true
}

// phantomAccentMark: the mover/munder itself. Its base is mspaces or, for an accent over an accented phantom
// base (\dot{\bar{x}}), another phantom accent, which is set first.
func phantomAccentMark(node *xmltree.Node) (string, bool, bool) {
	children := node.Elements()
	if len(children) != 2 {
		return "", false, false
	}
	inner, negative := accentHole, false
	if !onlySpaces(children[0]) {
		var nested bool
		if inner, negative, nested = phantomAccent(children[0]); !nested {
			return "", false, false
		}
	}
	mark := children[1]
	if mark.Name != "mo" && mark.Name != "mi" {
		return "", false, false
	}
	table := underAccents
	if node.Name == "mover" {
		table = accents
	}
	name, ok := table[strip(mark.Content())]
	if !ok {
		return "", false, false
	}
	return name + "(" + inner + ")", negative, true
}

// negativeSpace: an mspace that moves the cursor left.
func negativeSpace(node *xmltree.Node) bool {
	return node.Name == "mspace" && length(node.Attrs["width"]) < 0
}

// onlySpaces: a subtree of nothing but mspaces (and at least one).
func onlySpaces(node *xmltree.Node) bool {
	if node.Name == "mspace" {
		return true
	}
	if node.Name != "mrow" && node.Name != "mpadded" {
		return false
	}
	elements := node.Elements()
	if len(elements) == 0 {
		return false
	}
	for _, element := range elements {
		if !onlySpaces(element) {
			return false
		}
	}
	return true
}

// groupAt: a node group at a sequence position that prints as one token: \pmb's
// overstruck copies (pmbAt) or an accent over phantom copies (phantomAccentAt).
func (m *mathWriter) groupAt(nodes []*xmltree.Node, index int) (string, int, bool) {
	if text, consumed, ok := m.pmbAt(nodes, index); ok {
		return text, consumed, true
	}
	return m.phantomAccentAt(nodes, index)
}

// drawnAccent: name(base); a drawn rule over a blank base (\overline{\parbox{7pt}{}},
// papers6/0519's \fcoml) still has the base's declared width to draw over, where
// overline("") draws nothing.
func (m *mathWriter) drawnAccent(name string, base *xmltree.Node) string {
	rendered := argument(m.node(base))
	if rendered == `""` && (name == "overline" || name == "underline") {
		if width, height, ok := blankBaseBox(base); ok {
			return name + "(#box(width: " + formatPt(width) + "pt, height: " + formatPt(height) + "pt))"
		}
	}
	return name + "(" + rendered + ")"
}

// blankBaseBox: the box a blank accent base declares (the outermost mpadded with a positive
// width down the single-child chain, and its height: \overline{\parbox{7pt}{}}'s 6.974pt
// by 5.778pt), so the rule stands as high over the baseline as LaTeX draws it.
func blankBaseBox(node *xmltree.Node) (float64, float64, bool) {
	for node != nil {
		if node.Name == "mpadded" {
			if width := length(node.Attrs["width"]); width > 0 {
				return width, max(length(node.Attrs["height"]), 0), true
			}
		}
		elements := node.Elements()
		if len(elements) != 1 {
			return 0, 0, false
		}
		node = elements[0]
	}
	return 0, 0, false
}

// pmbAt: \pmb is LuaMML's overstrike of identical copies pulled back over one another
// (papers6/0519: \pmb{\vee} is three ∨ glyphs at -width mspaces, the middle copy
// voffset): one bold copy is what \pmb prints, where the copies side by side read as
// the symbol thrice. An optional leading negative mspace opens the group; copies are
// separated by a negative mspace (the pull-back, its width the copy's) and a small
// positive one.
func (m *mathWriter) pmbAt(nodes []*xmltree.Node, index int) (string, int, bool) {
	at := index
	if at < len(nodes) && nodes[at].Name == "mspace" && negativeSpace(nodes[at]) {
		at++
	}
	// A copy then its pull-back opens every group; anything else costs no subtree key.
	if at+1 >= len(nodes) || nodes[at].Name == "mspace" || nodes[at+1].Name != "mspace" || !negativeSpace(nodes[at+1]) {
		return "", 0, false
	}
	var core *xmltree.Node
	key := ""
	copies := 0
	for at < len(nodes) {
		if nodes[at].Name == "mspace" {
			break
		}
		candidate := pmbCore(nodes[at])
		if copies == 0 {
			core, key = candidate, coreKey(candidate)
		} else if coreKey(candidate) != key {
			return "", 0, false
		}
		copies++
		at++
		if at >= len(nodes) || nodes[at].Name != "mspace" || !negativeSpace(nodes[at]) {
			break
		}
		// The pull-back takes back the copy's own declared width: a plain negative space
		// between equal symbols (\int\!\int) is spacing, not an overstrike.
		width := copyWidth(nodes[at-1])
		if pull := -length(nodes[at].Attrs["width"]); width <= 0 || math.Abs(pull-width) > 0.05*width+0.05 {
			return "", 0, false
		}
		at++
		if at < len(nodes) && nodes[at].Name == "mspace" && length(nodes[at].Attrs["width"]) > 0 {
			at++
		}
	}
	if copies < 2 {
		return "", 0, false
	}
	rendered := m.node(core)
	if !oneToken(rendered) {
		return "", 0, false
	}
	return "bold(" + rendered + ")", at - index, true
}

// pmbCore: a \pmb copy's core under its mpadded/mstyle/row wrappers (the middle copy
// carries one mpadded layer more than its neighbours).
func pmbCore(node *xmltree.Node) *xmltree.Node {
	for {
		switch node.Name {
		case "mpadded", "mstyle", "mrow":
			elements := node.Elements()
			if len(elements) != 1 {
				return node
			}
			node = elements[0]
		default:
			return node
		}
	}
}

// copyWidth: a copy wrapper's declared width, when it carries one.
func copyWidth(node *xmltree.Node) float64 {
	if node.Name == "mpadded" {
		return length(node.Attrs["width"])
	}
	return 0
}

var geometryAttrs = map[string]bool{
	"depth": true, "height": true, "width": true, "lspace": true,
	"rspace": true, "voffset": true, "displaystyle": true, "scriptlevel": true,
}

// coreKey: a copy's canonical form ignoring declared geometry (heights, widths,
// offsets: what the overstrike copies differ in), for identity across the group.
func coreKey(node *xmltree.Node) string {
	var builder strings.Builder
	writeCoreKey(&builder, node)
	return builder.String()
}

func writeCoreKey(builder *strings.Builder, node *xmltree.Node) {
	builder.WriteString(node.Name)
	builder.WriteByte('(')
	attrs := []string{}
	for name, value := range node.Attrs {
		if !geometryAttrs[name] {
			attrs = append(attrs, name+"="+value)
		}
	}
	slices.Sort(attrs)
	builder.WriteString(strings.Join(attrs, " "))
	builder.WriteByte(')')
	elements := node.Elements()
	if len(elements) == 0 {
		builder.WriteString(strip(node.Content()))
	}
	builder.WriteByte('[')
	for _, child := range elements {
		writeCoreKey(builder, child)
		builder.WriteByte(',')
	}
	builder.WriteByte(']')
}

// oneToken: a rendered math text that is a single atom (no top-level space or
// separator), fit to stand under one bold.
func oneToken(text string) bool {
	if text == "" {
		return false
	}
	depth := 0
	quoted := false
	for _, char := range text {
		switch {
		case quoted:
			if char == '"' {
				quoted = false
			}
		case char == '"':
			quoted = true
		case char == '(' || char == '[':
			depth++
		case char == ')' || char == ']':
			depth--
		case depth == 0 && (char == ' ' || char == ',' || char == ';'):
			return false
		}
	}
	return depth == 0 && !quoted
}

// scriptParts splits a scripted node into its core node and script texts.
func (m *mathWriter) scriptParts(node *xmltree.Node) (*xmltree.Node, string, string, bool) {
	if node.Name != "msub" && node.Name != "msup" && node.Name != "msubsup" {
		return node, "", "", false
	}
	children := node.Elements()
	expected := 1
	if node.Name == "msubsup" {
		expected = 2
	}
	if len(children) == 0 || len(children)-1 != expected {
		return node, "", "", false
	}
	var sub, sup string
	if node.Name != "msup" {
		sub = m.node(children[1])
	}
	if node.Name != "msub" {
		sup = m.node(children[len(children)-1])
	}
	return children[0], sub, sup, true
}

// primeCount: a superscript that is only primes ("prime prime" from one mo, or ′′) as a count.
func primeCount(text string) (int, bool) {
	if text == "" {
		return 0, false
	}
	if count := len(fields(text)); count > 0 && strings.TrimSpace(strings.Repeat("prime ", count)) == strings.TrimSpace(text) {
		for _, field := range fields(text) {
			if field != "prime" {
				return 0, false
			}
		}
		return count, true
	}
	if strings.Trim(text, "′") == "" {
		return len([]rune(text)), true
	}
	return 0, false
}

// mergeEmptyScripts: a script on an empty base right after its base (papers5/1229:
// \textbf{F$_d$} arrives as an mpadded stack whose chunks are the text "F" and a subscript
// chunk msub(<mrow/>, d)) hangs on the token before it instead of a bare "". Only tokens
// from positioned mpadded chunks (a LuaMML stack) merge: after an ordinary atom, an
// empty-base script is a prescript (2x{}^{14}C) and stays on "".
func mergeEmptyScripts(tokens []string, positioned []bool) []string {
	merged := []string{}
	mergedPositioned := []bool{}
	for index, token := range tokens {
		last := len(merged) - 1
		if positioned[index] && last >= 0 && mergedPositioned[last] && attachableToken(merged[last]) {
			if suffix, ok := emptyScriptSuffix(token); ok {
				merged[last] += suffix
				continue
			}
			if isPrimes(token) {
				merged[last] += token
				continue
			}
		}
		merged = append(merged, token)
		mergedPositioned = append(mergedPositioned, positioned[index])
	}
	return merged
}

// positionedChunk: an mpadded the stack writer placed with a voffset.
func positionedChunk(node *xmltree.Node) bool {
	_, ok := node.Attrs["voffset"]
	return node.Name == "mpadded" && ok
}

func emptyScriptSuffix(token string) (string, bool) {
	if strings.HasPrefix(token, `""`) && len(token) > 2 && (token[2] == '_' || token[2] == '^') {
		return token[2:], true
	}
	return "", false
}

func isPrimes(token string) bool {
	return token != "" && strings.Trim(token, "'") == ""
}

var spaceNames = map[string]bool{"thin": true, "med": true, "thick": true, "quad": true, "wide": true}

// binomAt: (mfrac with linethickness 0) is \binom / {k \choose 2} (papers4/0864).
func (m *mathWriter) binomAt(nodes []*xmltree.Node, index int) (string, int, bool) {
	if index+2 >= len(nodes) || nodes[index].Name != "mo" || strip(nodes[index].Content()) != "(" ||
		nodes[index+1].Name != "mfrac" || !isBinom(nodes[index+1]) ||
		nodes[index+2].Name != "mo" || strip(nodes[index+2].Content()) != ")" {
		return "", 0, false
	}
	frac := nodes[index+1]
	return "binom(" + argument(m.child(frac, 0)) + ", " + argument(m.child(frac, 1)) + ")", 3, true
}

func isBinom(frac *xmltree.Node) bool {
	thickness, ok := frac.Attrs["linethickness"]
	return ok && length(thickness) == 0
}

// casesStackAt: a cases whose rows start with & is not an mtable: LuaMML stacks the rows
// as absolutely positioned mpadded chunks after the brace (papers4/1144, 2_method.tex:8).
func (m *mathWriter) casesStackAt(nodes []*xmltree.Node, index int) (string, int, bool) {
	if nodes[index].Name != "mo" || strip(nodes[index].Content()) != "{" {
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

// spaceRunAt: a run of consecutive mspace siblings is one space of the summed width
// (papers/0060 align continuations: 18 and 29 mspaces of 2.491pt printed as repeated
// "med"). A single wide mspace is exact too; a run carrying a negative width (a cursor
// move, a phantom accent's glue) or a mathbackground keeps the per-node path.
func (m *mathWriter) spaceRunAt(nodes []*xmltree.Node, index int) (string, int, bool) {
	if nodes[index].Name != "mspace" {
		return "", 0, false
	}
	width := 0.0
	end := index
	for end < len(nodes) && nodes[end].Name == "mspace" {
		if _, ok := nodes[end].Attrs["mathbackground"]; ok || negativeSpace(nodes[end]) {
			return "", 0, false
		}
		width += length(nodes[end].Attrs["width"])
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
// in some row, or at least three rows, so a two-row stack (an underbrace's label, a
// script below its base) converts exactly as before.
func (m *mathWriter) stackedAlignment(nodes []*xmltree.Node) (string, bool) {
	chunks, rowCount, ok := m.stackedChunks(nodes)
	if !ok || rowCount < 2 {
		return "", false
	}
	boundaries, ok := columnBoundaries(chunks, rowCount)
	if !ok {
		return "", false
	}
	if !alignmentMulti(chunks, boundaries, rowCount) {
		return "", false
	}
	return joinStackedRows(stackedCells(chunks, boundaries, rowCount), boundaries)
}

// stackChunk: one positioned piece of a stacked display: its row (by voffset
// first appearance), its lspace column start, its printed text, or a
// space-only chunk's width.
type stackChunk struct {
	row     int
	lspace  float64
	text    string
	width   float64
	isSpace bool
}

func (m *mathWriter) stackedChunks(nodes []*xmltree.Node) ([]stackChunk, int, bool) {
	if len(nodes) < 2 {
		return nil, 0, false
	}
	for _, node := range nodes {
		if !positionedChunk(node) {
			return nil, 0, false
		}
	}
	chunks := []stackChunk{}
	rowAt := map[string]int{}
	rowCount := 0
	for _, node := range nodes {
		content := unwrapSingle(node)
		entry := stackChunk{lspace: length(node.Attrs["lspace"])}
		if content.Name == "mspace" {
			entry.isSpace = true
			entry.width = length(content.Attrs["width"])
			if entry.width < 0 {
				entry.width = 0
			}
		} else {
			entry.text = m.node(content)
			if entry.text == "" {
				continue
			}
		}
		key := strconv.FormatFloat(length(node.Attrs["voffset"]), 'f', 3, 64)
		at, seen := rowAt[key]
		if !seen {
			at = rowCount
			rowAt[key] = at
			rowCount++
		}
		entry.row = at
		chunks = append(chunks, entry)
	}
	return chunks, rowCount, true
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
	return strings.Join(rows, " \\\n  "), true
}

// stackRows: positioned mpadded chunks grouped by voffset (a row), ordered by lspace within
// the row, first-appearance order of rows; pure-space chunks are filler and drop out.
func (m *mathWriter) stackRows(stack *xmltree.Node) ([][]string, bool) {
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
	rowAt := map[string]int{}
	for _, chunk := range chunks {
		if chunk.Name != "mpadded" {
			return nil, false
		}
		content := unwrapSingle(chunk)
		if content.Name == "mspace" {
			continue
		}
		text := m.node(content)
		if text == "" {
			continue
		}
		key := chunk.Attrs["voffset"]
		at, seen := rowAt[key]
		if !seen {
			at = len(rows)
			rowAt[key] = at
			rows = append(rows, nil)
		}
		rows[at] = append(rows[at], placed{length(chunk.Attrs["lspace"]), text})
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

// unwrapSingle: descend mpadded/mrow wrappers that hold exactly one element.
func unwrapSingle(node *xmltree.Node) *xmltree.Node {
	for (node.Name == "mpadded" || node.Name == "mrow") && len(node.Elements()) == 1 {
		node = node.Elements()[0]
	}
	return node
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
	tokens := fields(columnalign)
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
func (m *mathWriter) alignmentRows(table *xmltree.Node) string {
	rows := []string{}
	for _, row := range table.Elements() {
		cells := []string{}
		for _, cell := range row.Elements() {
			if intent, ok := cell.Attrs["intent"]; ok && intent == ":equation-label" {
				continue
			}
			cells = append(cells, m.sequence(cell.Elements()))
		}
		rows = append(rows, strings.Join(cells, " & "))
	}
	return strings.Join(rows, " \\\n  ")
}

// braceTable: an underbrace/overbrace LuaMML draws as a two-row table whose one row is the
// lone brace glyph (papers6/0383: munder over mat(content; ⏟), the label outside; papers4/1144:
// the label is the outer table's other row). Returns the Typst name, the content text, and
// the label text when the table itself carries it.
func (m *mathWriter) braceTable(table *xmltree.Node) (string, string, string, bool, bool) {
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
				return name, content, m.sequence(cand.label.Elements()), true, true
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
func (m *mathWriter) braceLimits(base, under, over *xmltree.Node) (string, bool) {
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
	if label := m.node(mark); label != "" {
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
	switch strip(node.Content()) {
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
					return styledCall(kind, quote(plain.String()))
				}
			}
		}
		return "bold(" + quote(plain.String()) + ")"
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

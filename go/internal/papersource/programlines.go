package papersource

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/printtree"
)

// The lines of algorithms. An algorithm's lines reach the document as paragraphs, or as one paragraph with forced breaks,
// and their indentation is nowhere in the text. Here each line gets the place TeX set it at (paperdoc.ProgramLine), read
// from the glyph map: the left edge of its first typeset row, and the bars algorithm2e draws beside its blocks. The bars
// come as rules in the text: the bar of a block stands at the end of the line that opens the block or at the start of the
// block's first line, as deep as the block; a tick ends the block's last line.

// algorithmFloats are the float categories whose paragraphs are the lines of an algorithm.
var algorithmFloats = []string{"algorithm", "algocf"}

// algorithmRange is the collector's name of the algorithmic environments (algorithmic, algpseudocode, algcompatible).
const algorithmRange = "algorithmic"

// programNumber is the text of a line number.
var programNumber = regexp.MustCompile(`^[(\[]?[0-9]{1,4}[)\]]?[.:]?$`)

// programGlyph is one glyph of a line, its edges and its baseline in sp from the top left of the page.
type programGlyph struct {
	page                    int
	left, right, base, size int64
	text                    string
	formula, ends           bool
}

// programRow is one typeset row of a line of an algorithm.
type programRow struct {
	page               int
	left, words, right int64
	base, size         int64
	number             string // the line number the row starts with
	numberRight        int64
	opening            string // the letters before the row's first formula
}

// programLine is a line of an algorithm on its way into the document.
type programLine struct {
	node         *paperdoc.Node
	line         *paperdoc.ProgramLine
	row, foot    *programRow      // its first and its last typeset row, nil when the print does not say
	text         string           // the letters before its first formula
	before, ends []*paperdoc.Span // the block rules before its words and behind them
	bare         bool             // without words
}

// recordProgramLines gives the paragraphs of the document's algorithms their lines' places.
func (s *Source) recordProgramLines(document *paperdoc.Document, index *ownerIndex) error {
	entities, err := s.printTree()
	if err != nil {
		return err
	}
	programs := programParagraphs(document, s.programNodes(index, entities))
	if len(programs) == 0 {
		return nil
	}
	rows, err := s.programRows(programs, index)
	if err != nil {
		return err
	}
	for _, program := range programs {
		lines := programLines(program, rows)
		placeLines(lines)
		unplaced := inheritPlaces(lines)
		omitted := drawBars(lines)
		s.declareProgram(lines, unplaced, omitted)
	}
	return nil
}

// declareProgram reports what the lines of an algorithm lost.
func (s *Source) declareProgram(lines []*programLine, unplaced, omitted int) {
	if s.diagnostics == nil || len(lines) == 0 {
		return
	}
	opening := []rune(strings.TrimSpace(lineText(lines[0].node.Content)))
	name := fmt.Sprintf("the algorithm that starts with %q", string(opening[:min(len(opening), 40)]))
	if unplaced > 0 {
		s.diagnostics.Add("algorithm.indentation_unknown", fmt.Sprintf("%s: %d of its %d lines", name, unplaced, len(lines)), nil)
	}
	if omitted > 0 {
		s.diagnostics.Add("algorithm.block_rules_omitted", fmt.Sprintf("%s: %d", name, omitted), nil)
	}
}

// programNodes are the paragraphs set in an algorithm float or in an algorithmic environment, each with its algorithm.
func (s *Source) programNodes(index *ownerIndex, tree []printtree.Entity) map[string]string {
	entities := make(map[int64]printtree.Entity, len(tree))
	for _, entity := range tree {
		entities[entity.ID] = entity
	}
	nodes := map[string]string{}
	for key, block := range s.flowBlocks {
		id := index.nodes[block]
		if id == "" {
			continue
		}
		program := s.ownerHints.program.environments[key.Owner]
		for _, box := range s.ownerHints.program.boxes[key.Owner] {
			if float := enclosingAlgorithm(box, entities); float != 0 {
				program = "float " + strconv.FormatInt(float, 10)
			}
		}
		// The names sort a float before an environment.
		if program != "" && (nodes[id] == "" || program < nodes[id]) {
			nodes[id] = program
		}
	}
	return nodes
}

// enclosingAlgorithm is the algorithm float a box stands in, 0 for none.
func enclosingAlgorithm(id int64, entities map[int64]printtree.Entity) int64 {
	for range len(entities) {
		entity, known := entities[id]
		if !known {
			return 0
		}
		if category, _ := entity.Info["category"].(string); entity.Type == "float" && slices.Contains(algorithmFloats, category) {
			return id
		}
		id = entity.Parent
	}
	return 0
}

// programParagraphs are the paragraphs of each algorithm in reading order. A list inside an algorithm places its own items.
func programParagraphs(document *paperdoc.Document, known map[string]string) [][]*paperdoc.Node {
	programs, places := [][]*paperdoc.Node{}, map[string]int{}
	var walk func(id string, listed bool)
	walk = func(id string, listed bool) {
		node := document.Nodes[id]
		if node == nil {
			return
		}
		switch node.Type {
		case "float_caption", "note", "code":
			return
		case "figure_float", "table_float":
			listed = false
		case "list_item":
			listed = true
		case "paragraph":
			program := known[id]
			if program == "" && opensBlocks(node) {
				program = id
			}
			if program == "" || listed && program != id || node.Align != nil || !lineContent(node) {
				return
			}
			at, seen := places[program]
			if !seen {
				at = len(programs)
				places[program], programs = at, append(programs, nil)
			}
			programs[at] = append(programs[at], node)
			return
		}
		for _, child := range node.Children {
			walk(child, listed)
		}
	}
	walk(document.Root, false)
	return programs
}

// opensBlocks reports a body of forced lines with a bar taller than a line at the start of one: algorithm2e outside a float.
func opensBlocks(node *paperdoc.Node) bool {
	lines := paperdoc.ForcedLines(node.Content)
	return slices.ContainsFunc(lines[1:], func(line []*paperdoc.Span) bool {
		at := slices.IndexFunc(line, func(span *paperdoc.Span) bool { return !paperdoc.BlankSpan(span) })
		return at >= 0 && paperdoc.BlockBar(line[at]) && *line[at].HeightSP+*line[at].DepthSP > 10*65536
	})
}

// lineContent reports a paragraph of words and formulas, with a table behind them or without. A picture, and a table
// alone, is placed as a box of its own.
func lineContent(node *paperdoc.Node) bool {
	first := slices.IndexFunc(node.Content, func(span *paperdoc.Span) bool { return !paperdoc.BlankSpan(span) && span.Type != "rule" })
	return len(node.Content) > 0 && (first < 0 || node.Content[first].Type != "table_grid") &&
		!slices.ContainsFunc(node.Content, func(span *paperdoc.Span) bool { return span.Type == "image" })
}

// programRows are the typeset rows of the algorithms' paragraphs, read from the glyph map.
func (s *Source) programRows(programs [][]*paperdoc.Node, index *ownerIndex) (map[string][]programRow, error) {
	glyphs := map[string][]programGlyph{}
	for _, node := range slices.Concat(programs...) {
		glyphs[node.ID] = []programGlyph{}
	}
	_, err := s.eachGlyphPage(func(page glyphMapPage) (bool, error) {
		collectProgramGlyphs(page, index, glyphs)
		return true, nil
	})
	rows := make(map[string][]programRow, len(glyphs))
	for id, set := range glyphs {
		rows[id] = typesetRows(set)
	}
	return rows, err
}

// collectProgramGlyphs adds a page's glyphs to the paragraphs that hold them, but for those whose place TeX does not know.
func collectProgramGlyphs(page glyphMapPage, index *ownerIndex, glyphs map[string][]programGlyph) {
	g := page.Glyphs
	size := len(g.Text)
	if !wholeGlyphs(page) || len(g.Formula) != size {
		return
	}
	pictures, left, base := pictureColumn(page), int64(0), int64(0)
	for at := range size {
		left, base = left+g.DX[at], base+g.DY[at]
		_, moved := page.Matrices[strconv.Itoa(at+1)]
		if g.Owner[at] <= 0 {
			continue
		}
		node := index.owner(page.Page, 0, g.Owner[at], g.Slot[at], g.Text[at])
		held, wanted := glyphs[node]
		if !wanted {
			continue
		}
		ends := g.Flags[at]&lineEnd != 0 && !insideFormula(page, at)
		if ends && len(held) > 0 {
			held[len(held)-1].ends = true
		}
		if moved || pictures[at] != 0 || g.Flags[at]&unknownPosition != 0 || strings.TrimSpace(g.Text[at]) == "" {
			continue
		}
		glyph := programGlyph{page: page.Page, left: left, right: left, base: base, size: page.Fonts[strconv.FormatInt(g.Font[at], 10)].Size,
			text: g.Text[at], formula: g.Formula[at] != 0, ends: ends}
		if metric := page.Metrics[fmt.Sprintf("%d:%d", g.Font[at], g.Char[at])]; len(metric) > 0 {
			glyph.right += metric[0]
		}
		if len(held) > 0 && glyph.ends {
			held[len(held)-1].ends = false
		}
		glyphs[node] = append(held, glyph)
	}
}

// typesetRows cuts a paragraph's glyphs into its rows: one ends at a line end, on another page, or where the words go on lower.
func typesetRows(glyphs []programGlyph) []programRow {
	rows, start := []programRow{}, 0
	for at, glyph := range glyphs {
		if at+1 == len(glyphs) || glyph.ends || glyph.page != glyphs[at+1].page || goesLower(glyphs[start:at+1], glyphs[at+1]) {
			rows, start = append(rows, rowOf(glyphs[start:at+1])), at+1
		}
	}
	return rows
}

func goesLower(row []programGlyph, next programGlyph) bool {
	return !next.formula && next.base-baseline(row) > next.size*3/4
}

// baseline is that of the row's first word; a row of formulas alone has the baseline most of its glyphs stand on.
func baseline(row []programGlyph) int64 {
	counts, best := map[int64]int{}, row[0].base
	for _, glyph := range row {
		if !glyph.formula {
			return glyph.base
		}
		if counts[glyph.base]++; counts[glyph.base] > counts[best] {
			best = glyph.base
		}
	}
	return best
}

func rowOf(glyphs []programGlyph) programRow {
	row := programRow{page: glyphs[0].page, left: glyphs[0].left, right: glyphs[0].right, base: baseline(glyphs)}
	var opening strings.Builder
	words := true
	for _, glyph := range glyphs {
		row.left, row.right, row.size = min(row.left, glyph.left), max(row.right, glyph.right), max(row.size, glyph.size)
		if words = words && !glyph.formula; words {
			opening.WriteString(glyph.text)
		}
	}
	row.opening, row.words = letters(opening.String()), row.left
	var number strings.Builder
	for at, glyph := range glyphs[:len(glyphs)-1] {
		number.WriteString(glyph.text)
		if glyph.formula || !programNumber.MatchString(number.String()) && !strings.HasPrefix(number.String(), "(") && !strings.HasPrefix(number.String(), "[") {
			break
		}
		if next := glyphs[at+1]; programNumber.MatchString(number.String()) && next.left-glyph.right > glyph.size*3/10 {
			row.number, row.numberRight, row.words = number.String(), glyph.right, next.left
			break
		}
	}
	return row
}

// letters is a text as the glyph map and the document are compared: composed the same way, without blanks.
func letters(text string) string {
	return strings.Join(strings.Fields(strings.Join(compatibleGlyphTexts([]string{text}), "")), "")
}

// lineText is the text of a line up to its first formula.
func lineText(content []*paperdoc.Span) string {
	var text strings.Builder
	for _, span := range content {
		if span.Type == "math" {
			break
		}
		if span.Text != nil {
			text.WriteString(*span.Text)
		}
	}
	return text.String()
}

// programLines are the lines of an algorithm's paragraphs, each with its first typeset row.
func programLines(program []*paperdoc.Node, rows map[string][]programRow) []*programLine {
	lines := []*programLine{}
	for _, node := range program {
		held, printed := paperdoc.ForcedLines(node.Content), rows[node.ID]
		node.ProgramLines = make([]paperdoc.ProgramLine, len(held))
		for at, content := range held {
			line := &programLine{node: node, line: &node.ProgramLines[at], text: letters(lineText(content))}
			line.before, line.ends = paperdoc.EdgeRules(content)
			line.bare = !slices.ContainsFunc(content, func(span *paperdoc.Span) bool { return !paperdoc.BlankSpan(span) && span.Type != "rule" })
			lines = append(lines, line)
			if line.bare {
				continue
			}
			before := printed
			if line.row, printed = firstRow(line.text, before, len(held) == 1); line.row != nil {
				lastRow(lines[:len(lines)-1], node, before[:len(before)-len(printed)-1])
				closeNumberGap(content, letters(line.row.number))
			}
		}
		lastRow(lines, node, printed)
	}
	return lines
}

// closeNumberGap leaves one space behind the number of a line: the wider gap there is the indent of the line, which has its own place.
func closeNumberGap(content []*paperdoc.Span, number string) {
	read := ""
	for _, span := range content {
		if span.Text == nil || span.Type == "math" || number == "" {
			return
		}
		var text strings.Builder
		for at, letter := range *span.Text {
			switch {
			case read == number && letter != ' ' && letter != '\u2002' && letter != '\u2003':
				text.WriteString((*span.Text)[at:])
				closed := text.String()
				span.Text = &closed
				return
			case read != number && letter != ' ':
				read = letters(read + string(letter))
				text.WriteRune(letter)
			case letter == ' ':
				text.WriteRune(letter)
			}
		}
		closed := text.String()
		span.Text = &closed
	}
}

// lastRow gives the paragraph's last placed line the last of the rows it goes on in.
func lastRow(lines []*programLine, node *paperdoc.Node, rows []programRow) {
	for at := len(lines) - 1; at >= 0 && lines[at].node == node; at-- {
		if line := lines[at]; line.row != nil {
			line.foot = line.row
			if len(rows) > 0 {
				line.foot = &rows[len(rows)-1]
			}
			return
		}
	}
}

// firstRow is the first typeset row of a line and the rows behind it. The rows of a paragraph with several lines are told
// apart by the text they open with.
func firstRow(text string, rows []programRow, alone bool) (*programRow, []programRow) {
	for at := range rows {
		opening := rows[at].opening
		if alone || text == opening || text != "" && opening != "" && (strings.HasPrefix(text, opening) || strings.HasPrefix(opening, text)) {
			return &rows[at], rows[at+1:]
		}
	}
	return nil, rows
}

// placeLines writes the indentation of the lines that have a row. An algorithm that goes on in another column or on another
// page starts anew there: its lines are measured from the same place by their numbers, or else from their own leftmost.
func placeLines(lines []*programLine) {
	placed := slices.DeleteFunc(slices.Clone(lines), func(line *programLine) bool { return line.row == nil })
	origin, column := int64(0), int64(0) // the left edge of the algorithm, and the right edge of its numbers, in the first part
	for first, start := true, 0; start < len(placed); first = false {
		end := start + 1
		for end < len(placed) && follows(placed[end-1].row, placed[end].row) {
			end++
		}
		part := placed[start:end]
		left, numbers := leftmost(part)
		switch {
		case first:
			origin, column = left, numbers
		case column != 0 && numbers != 0:
			left = min(left, numbers-column+origin)
		}
		for _, line := range part {
			line.line.IndentSP = line.row.left - left
			if number := line.row.left - left; line.row.number != "" && strings.HasPrefix(line.text, line.row.number) {
				line.line.NumberSP, line.line.NumberLength = &number, int64(utf8.RuneCountInString(line.row.number))
				line.line.IndentSP = line.row.words - left
			}
		}
		start = end
	}
}

// follows reports a row on the same page as the one before and not above it.
func follows(before, row *programRow) bool {
	return before.page == row.page && row.base > before.base-before.size
}

// leftmost is the left edge of the lines, and the right edge of their numbers (0 without numbers).
func leftmost(lines []*programLine) (left, numbers int64) {
	left = lines[0].row.left
	for _, line := range lines {
		left, numbers = min(left, line.row.left), max(numbers, line.row.numberRight)
	}
	return left, numbers
}

// inheritPlaces puts the lines without a row where the line above them stands, and counts those of them that have words.
func inheritPlaces(lines []*programLine) int {
	unplaced := 0
	for at, line := range lines {
		if line.row != nil {
			continue
		}
		if at > 0 {
			line.line.IndentSP = lines[at-1].line.IndentSP
		}
		if !line.bare {
			unplaced++
		}
	}
	return unplaced
}

// programBlock is a block with a bar: its first and last lines and where the bar stands.
type programBlock struct {
	first, last int
	at          int64
}

// drawBars gives the lines the bars of the blocks they stand in and returns how many bars it could not place.
func drawBars(lines []*programLine) int {
	blocks, omitted := programBlocks(lines)
	slices.SortStableFunc(blocks, func(a, b programBlock) int {
		if a.first != b.first {
			return a.first - b.first
		}
		return b.last - a.last
	})
	for index, block := range blocks {
		for _, outer := range blocks[:index] { // no block reaches out of the one around it
			if outer.last >= block.first {
				block.last = min(block.last, outer.last)
			}
		}
		blocks[index] = block
		for at := block.first; at <= block.last; at++ {
			lines[at].line.Bars = append(lines[at].line.Bars, paperdoc.ProgramBar{AtSP: block.at})
		}
	}
	setFeet(lines, blocks)
	return omitted
}

// programBlocks are the blocks of the bars in the lines, in reading order, and how many bars have none. A bar before the
// words of a line belongs to the block that starts there, one behind them to the block that starts on the next line.
func programBlocks(lines []*programLine) (blocks []programBlock, omitted int) {
	add := func(rules []*paperdoc.Span, first int) {
		for _, rule := range rules {
			if !paperdoc.BlockBar(rule) {
				continue
			}
			if block, ok := barBlock(lines, first, *rule.DepthSP); ok {
				blocks = append(blocks, block)
			} else {
				omitted++
			}
		}
	}
	for at, line := range lines {
		add(line.before, at)
		add(line.ends, at+1)
	}
	return blocks, omitted
}

// barBlock is the block of a bar that starts beside the line first and reaches depth below its baseline.
func barBlock(lines []*programLine, first int, depth int64) (programBlock, bool) {
	opener := first - 1
	for opener >= 0 && lines[opener].row == nil {
		opener--
	}
	if opener < 0 || first >= len(lines) || lines[first].row == nil {
		return programBlock{}, false
	}
	indent := lines[first].line.IndentSP
	place := (indent + lines[opener].line.IndentSP) / 2
	if place >= indent {
		place = max(0, indent-lines[first].row.size/2)
	}
	last, foot := first, lines[first].row.base+depth
	above := lines[first].foot
	for at := first + 1; at < len(lines); at++ {
		row := lines[at].row
		if row == nil {
			continue
		}
		// A line stands in the block when its baseline is nearer to the bar's foot than to the line above, and its words
		// do not begin left of the bar.
		if row.page != above.page || row.base < above.base || row.base-foot > (row.base-above.base)/2 || lines[at].line.IndentSP <= place {
			break
		}
		last, above = at, lines[at].foot
	}
	return programBlock{first: first, last: last, at: place}, true
}

// setFeet gives the ticks behind each line to the innermost blocks that end with it.
func setFeet(lines []*programLine, blocks []programBlock) {
	for at, line := range lines {
		ticks := 0
		for _, rule := range line.ends {
			if paperdoc.BlockTick(rule) {
				ticks++
			}
		}
		beside := slices.DeleteFunc(slices.Clone(blocks), func(block programBlock) bool { return at < block.first || at > block.last })
		for bar := len(beside) - 1; bar >= 0 && ticks > 0; bar-- {
			if beside[bar].last == at {
				line.line.Bars[bar].Foot = true
				ticks--
			}
		}
	}
}

// programHints are the algorithm of each paragraph owner set while an algorithmic environment was open, and the boxes each
// owner was set in.
type programHints struct {
	environments map[int64]string
	boxes        map[int64][]int64
}

// readProgramHints reads them from the records in the order TeX made them.
func readProgramHints(records []OwnerStreamRecord) programHints {
	hints := programHints{environments: map[int64]string{}, boxes: map[int64][]int64{}}
	open := []int64{}
	for _, record := range records {
		switch {
		case record.Kind == "range" && record.Name == algorithmRange:
			open = slices.DeleteFunc(open, func(id int64) bool { return id == record.Owner })
			if record.Type == "begin" {
				open = append(open, record.Owner)
			}
		case record.Kind == "flow_candidate":
			if len(open) > 0 {
				hints.environments[record.Owner] = "range " + strconv.FormatInt(open[0], 10)
			}
			hints.boxes[record.Owner] = append(hints.boxes[record.Owner], record.BoxEntity)
		}
	}
	return hints
}

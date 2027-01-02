package mathml

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/text/unicode/norm"
)

// The rows of an array stand in MathML without the distance TeX printed them at (\arraystretch, \\[5pt], a tall fraction in
// a row). ReadArrayRows finds each row among the formula's printed characters and gives its room: how far it reaches above
// and below its line, so that the depth of a row and the height of the next add up to the printed distance.

// ArrayRow is the room of one row of an array, by the row's path in the formula (/math/mtable[1]/mtr[2]), as lengths in the
// size of the row's own letters.
type ArrayRow struct {
	Path, Height, Depth string
	// Close: nothing stands between the row and its neighbours in the formula, no space of an array's column (arraysides.go).
	Close bool
}

// PrintedGlyph is one character TeX printed in a formula: its text, the page and line it stands on (Y downwards), how far it
// reaches above and below that line, and the size of its font, in the unit of MathML's lengths.
type PrintedGlyph struct {
	Text                   string
	Page                   int64
	Y, Height, Depth, Size float64
	// Left and Right are its sides, both 0 where they are not known.
	Left, Right float64
	// SizeSP is Size as TeX states it.
	SizeSP int64
	// Unplaced: the records do not know where on the page it stands (in a box drawn by literals).
	Unplaced bool
}

const (
	// sameLine is the rounding of two places of one line.
	sameLine = 0.05
	// lineStretch, strutHeight and strutDepth are LaTeX's: lines stand 1.2 font sizes apart, and a row reaches at least 0.7 of
	// that distance above its line and 0.3 below.
	lineStretch, strutHeight, strutDepth = 1.2, 0.7, 0.3
	// oneRowHeight is how far a matrix of one row reaches above the line.
	oneRowHeight = 0.85
	// unreadRows is the longest run of rows without a character on their line between two that have one: their places are
	// spread evenly.
	unreadRows = 2
	// delimiters are the signs TeX sets as tall as what is between them; a plain one is written with stretchy="false".
	delimiters = "()[]{}⟨⟩⌈⌉⌊⌋|‖/"
	// longestFormula bounds the characters matched, whose cost is that of their product.
	longestFormula = 4000
)

// shippedParts is the order TeX prints an element's parts in, where MathML writes them in another: from the top down.
var shippedParts = map[string][]int{"msubsup": {0, 2, 1}, "munderover": {2, 0, 1}, "mover": {1, 0}, "mroot": {1, 0}}

// formulaCharacter is a character of the formula with the rows it stands in, innermost last; onLine is whether it stands on
// the innermost row's own line, and not in a script or a fraction.
type formulaCharacter struct {
	text   string
	rows   []*Node
	onLine bool
	// token is the element that writes it.
	token *Node
	// over is the fraction of the row's own line whose numerator's or denominator's line it stands on.
	over fractionPart
	// level is the script level it is set in, and slash whether it is a slash set on the row's line.
	level int
	slash bool
}

// ReadArrayRows gives the room of the rows of a formula's arrays of several rows, in document order. An array with a row
// that is not found on a line of the page has none.
func ReadArrayRows(root *Node, glyphs []PrintedGlyph) []ArrayRow {
	arrays := []*Node{}
	root.eachArray(func(array *Node) { arrays = append(arrays, array) })
	if len(arrays) == 0 {
		return nil
	}
	glyphs = placedGlyphs(glyphs)
	characters := formulaCharacters(root)
	if len(characters) > longestFormula || len(glyphs) > longestFormula {
		return nil
	}
	reader := arrayReader{root: root, characters: characters, glyphs: glyphs, matched: matchCharacters(characters, glyphs),
		rooms: map[*Node]ArrayRow{}, edges: map[*Node][2]float64{}}
	for _, array := range slices.Backward(arrays) { // an inner array before the one it stands in
		reader.read(array)
	}
	found := []ArrayRow{}
	eachPath(root, func(node *Node, path string) {
		if room, ok := reader.rooms[node]; ok {
			room.Path = path
			found = append(found, room)
		}
	})
	return found
}

// placedGlyphs are the glyphs whose places can be compared: those the records know, or all of a formula that stands as a whole in a box whose
// place is not known, a coloured frame (books/0006, 21 formulas in tcolorbox).
func placedGlyphs(glyphs []PrintedGlyph) []PrintedGlyph {
	placed := slices.DeleteFunc(slices.Clone(glyphs), func(glyph PrintedGlyph) bool { return glyph.Unplaced })
	if len(placed) == 0 {
		return glyphs
	}
	return placed
}

// RowPaths are the paths of a formula's table rows, in document order.
func RowPaths(root *Node) []string {
	paths := []string{}
	eachPath(root, func(node *Node, path string) {
		if node.Name == "mtr" {
			paths = append(paths, path)
		}
	})
	return paths
}

// eachPath visits a formula's elements in document order, each with its path (VisitPaths).
func eachPath(root *Node, visit func(node *Node, path string)) {
	VisitPaths(root, func(node *Node) string { return node.Name }, visit)
}

// VisitPaths visits a formula's elements in document order, each with its path (/math/mrow[1]/mi[2]).
func VisitPaths[N interface{ Elements() []N }](root N, name func(N) string, visit func(element N, path string)) {
	var walk func(element N, path string)
	walk = func(element N, path string) {
		visit(element, path)
		counts := map[string]int{}
		for _, child := range element.Elements() {
			tag := name(child)
			counts[tag]++
			walk(child, path+"/"+tag+"["+strconv.Itoa(counts[tag])+"]")
		}
	}
	walk(root, "/"+name(root))
}

// HasArray is whether a formula may have an array of several rows.
func HasArray(source string) bool { return strings.Count(source, "<mtr") > 1 }

// eachArray visits the tables of more than one row, outer ones first.
func (n *Node) eachArray(visit func(*Node)) {
	if n.Name == "mtable" && len(n.Elements()) > 1 {
		visit(n)
	}
	for _, child := range n.Elements() {
		child.eachArray(visit)
	}
}

func formulaCharacters(root *Node) []formulaCharacter {
	characters := []formulaCharacter{}
	var walk func(node *Node, rows []*Node, onLine bool, over fractionPart, level int)
	add := func(text string, as formulaCharacter) {
		for _, letter := range printedText(text) {
			as.text = string(letter)
			characters = append(characters, as)
		}
	}
	walk = func(node *Node, rows []*Node, onLine bool, over fractionPart, level int) {
		if node.Name == "mphantom" || node.Attr("intent") == ":equation-label" {
			return // not printed, or printed at the margin and not in the row's place
		}
		switch node.Name {
		case "mtr":
			rows, onLine, over = append(slices.Clone(rows), node), true, fractionPart{}
		case "msqrt":
			add("√", formulaCharacter{rows: rows, token: node})
		case "mi", "mn", "mo", "mtext":
			var text strings.Builder
			node.writeText(&text)
			slash := onLine && text.String() == slash
			if hangs(node, text.String()) {
				onLine, over = false, fractionPart{}
			}
			add(text.String(), formulaCharacter{rows: rows, onLine: onLine, token: node, over: over, level: level, slash: slash})
			return
		}
		parts := node.Elements()
		order := shippedParts[node.Name]
		for index := range parts {
			at := index
			if len(order) == len(parts) {
				at = order[index]
			}
			if node.Name == "mroot" && at == 0 {
				add("√", formulaCharacter{rows: rows, token: node})
			}
			walk(parts[at], rows, onLine && partOnLine(node, parts[at], at), over.of(node, parts[at], at, onLine), scriptLevel(node, level))
		}
	}
	walk(root, nil, false, fractionPart{}, 0)
	return characters
}

// hangs is whether an operator may stand off the line it is set on: TeX centres delimiters and large operators on the axis, and packages the
// colon of a definition (mathtools' \vcentcolon, books/0007). A large operator in \operatorname is written as a letter (papers6/0519).
func hangs(node *Node, text string) bool {
	if node.Name != "mo" {
		return node.Name == "mi" && strings.ContainsFunc(text, isLargeOperator)
	}
	delimiter := node.Attr("fence") == "true" || node.Attr("stretchy") != "false" && strings.Contains(delimiters, text)
	return delimiter || text == ":" || node.Attr("movablelimits") != "" || strings.ContainsFunc(text, isLargeOperator)
}

// isLargeOperator tells the signs that Unicode calls n-ary, which TeX centres on the axis: ∑, ∫ and ⨋ with their kin (papers3/0528).
func isLargeOperator(sign rune) bool {
	return sign >= '∏' && sign <= '∑' || sign >= '∫' && sign <= '∳' || sign >= '⋀' && sign <= '⋃' || sign >= '⨀' && sign <= '⨜'
}

// partOnLine is whether a part of an element that stands on a line stands on it too.
func partOnLine(node, part *Node, at int) bool {
	switch node.Name {
	case "mfrac", "mroot":
		return false
	case "msub", "msup", "msubsup", "munder", "mover", "munderover":
		return at == 0
	case "mpadded":
		return length(node, "voffset") == 0
	}
	return part.Name != "mtable"
}

// printedText is a text as the letters it prints: without spaces and invisible operators, a letter of a mathematical alphabet as
// the plain one.
func printedText(text string) string {
	return strings.Map(func(letter rune) rune {
		if strings.ContainsRune(" \u00a0\u2009\u200b\u2061\u2062\u2063\u2064\t\n", letter) {
			return -1
		}
		return letter
	}, norm.NFKD.String(text))
}

// matchCharacters gives each character the index of its glyph, -1 for none: the longest common sequence of the two. A ligature is the glyph of
// each of its letters, the fl of \mathsf{refl} (books/0007). A character without a glyph passes none over: behind the ‖ that is printed as ∥
// the formula's full stop was taken for that of its number (books/0010).
func matchCharacters(characters []formulaCharacter, glyphs []PrintedGlyph) []int {
	texts, places := make([]string, 0, len(glyphs)), make([]int, 0, len(glyphs))
	for index, glyph := range glyphs {
		for _, letter := range printedText(glyph.Text) {
			texts, places = append(texts, string(letter)), append(places, index)
		}
	}
	width := len(texts) + 1
	common := make([]int32, (len(characters)+1)*width)
	for i, character := range slices.Backward(characters) {
		for j, text := range slices.Backward(texts) {
			if text == character.text {
				common[i*width+j] = common[(i+1)*width+j+1] + 1
			} else {
				common[i*width+j] = max(common[(i+1)*width+j], common[i*width+j+1])
			}
		}
	}
	matched := make([]int, len(characters))
	for i, j := 0, 0; i < len(characters); i++ {
		matched[i] = -1
		at := j
		for at < len(texts) && texts[at] != characters[i].text && common[i*width+at+1] >= common[(i+1)*width+at] {
			at++
		}
		if at < len(texts) && texts[at] == characters[i].text {
			matched[i], j = places[at], at+1
		}
	}
	return matched
}

// printedRow is a row on the page: its line, how far its characters reach above and below it, and their font's size.
type printedRow struct {
	page                   int64
	y, height, depth, size float64
	// first and last are the glyphs of the row; last is -1 for a row without a character on its line.
	first, last int
	// stretched is whether a bracket in the row was stretched to what it holds.
	stretched bool
}

// arrayReader reads the arrays of one formula from its printed glyphs; matched is the glyph of each character.
type arrayReader struct {
	root       *Node
	characters []formulaCharacter
	glyphs     []PrintedGlyph
	matched    []int
	rooms      map[*Node]ArrayRow
	// rows are those of the array that is read.
	rows []*Node
	// edges are the upper and lower edge on the page of the arrays read so far.
	edges map[*Node][2]float64
}

// read finds the rows of one array and their rooms.
func (r *arrayReader) read(array *Node) {
	rows := r.withoutEmptyEnd(array.Elements())
	r.rows = rows
	printed, before := make([]printedRow, len(rows)), -1
	for index, row := range rows {
		found, ok := r.findRow(row)
		if !ok || found.last >= 0 && before >= 0 && !found.follows(printed[before]) {
			return
		}
		if found.last < 0 {
			found = r.rowWithoutLetters(row, printed[:index], before)
		}
		printed[index] = found
		if found.last < 0 {
			continue
		}
		if index-before-1 > 0 && (before < 0 || index-before-1 > unreadRows) {
			return
		}
		spread(printed[max(before, 0) : index+1])
		before = index
	}
	last := len(rows) - 1
	if before != last {
		return
	}
	for index, row := range rows {
		height, depth := r.boxReach(row, printed[index])
		printed[index].height, printed[index].depth = max(printed[index].height, height), max(printed[index].depth, depth)
		printed[index].stretched = stretches(row)
	}
	heights, depths := rowRooms(printed)
	beside := r.closeSides(array, printed)
	for index, row := range rows {
		r.rooms[row] = ArrayRow{Height: inEms(heights[index], printed[index].size), Depth: inEms(depths[index], printed[index].size), Close: beside}
	}
	below := float64(lineStretch * printed[last].size * float64(len(array.Elements())-len(rows)))
	r.edges[array] = [2]float64{printed[0].y - heights[0], printed[last].y + depths[last] + below}
}

// withoutEmptyEnd are the rows but for the empty ones a last \\ leaves, which have no line to be found by (papers4/1142).
func (r *arrayReader) withoutEmptyEnd(rows []*Node) []*Node {
	for len(rows) > 1 {
		last := rows[len(rows)-1]
		holds := slices.ContainsFunc(r.characters, func(character formulaCharacter) bool { return slices.Contains(character.rows, last) })
		if height, depth := r.boxReach(last, printedRow{size: 1}); holds || height+depth > 0 {
			break
		}
		rows = rows[:len(rows)-1]
	}
	return rows
}

// boxReach is how far the boxes and arrays on a row's line reach above and below it: TeX's own size, blank space included
// (\vdots) and the author's struts.
func (r *arrayReader) boxReach(node *Node, row printedRow) (height, depth float64) {
	if edges, ok := r.edges[node]; ok {
		return row.y - edges[0], edges[1] - row.y
	}
	if node.Name == "mtable" && len(node.Elements()) == 1 { // a line centred on the axis
		return oneRowHeight * row.size, (lineStretch - oneRowHeight) * row.size
	}
	if (node.Name == "mpadded" && length(node, "voffset") == 0 || node.Name == "mspace") && node.Attr("height") != "" {
		return max(0, length(node, "height")), max(0, length(node, "depth"))
	}
	for index, part := range node.Elements() {
		if part.Name == "mtable" || partOnLine(node, part, index) {
			partHeight, partDepth := r.boxReach(part, row)
			height, depth = max(height, partHeight), max(depth, partDepth)
		}
	}
	return height, depth
}

// spread places the rows between the first and the last evenly.
func spread(rows []printedRow) {
	first, last := rows[0], rows[len(rows)-1]
	for index := 1; index < len(rows)-1; index++ {
		rows[index] = printedRow{page: first.page, size: first.size, first: first.last, last: first.last,
			y: first.y + (last.y-first.y)*float64(index)/float64(len(rows)-1)}
	}
}

func inEms(length, size float64) string { return strconv.FormatFloat(length/size, 'f', 4, 64) + "em" }

func (r printedRow) follows(before printedRow) bool {
	return r.page == before.page && r.y > before.y+sameLine && r.first > before.last
}

// findRow finds a row by the characters on its line, which must agree on the line; its ink is all that TeX printed between the
// first and the last of its characters, and its size that of the row (rowsize.go).
func (r *arrayReader) findRow(row *Node) (found printedRow, ok bool) {
	first, last, letters := len(r.glyphs), -1, 0
	for index, character := range r.characters {
		at := r.matched[index]
		if at < 0 || !slices.Contains(character.rows, row) {
			continue
		}
		first, last = min(first, at), max(last, at)
		if !character.onLine || character.rows[len(character.rows)-1] != row {
			continue
		}
		glyph := r.glyphs[at]
		if letters++; letters == 1 {
			found.page, found.y = glyph.Page, glyph.Y
		}
		if glyph.Page != found.page || math.Abs(glyph.Y-found.y) > sameLine {
			return printedRow{}, false
		}
	}
	if letters == 0 {
		return printedRow{last: -1}, true
	}
	found.size = r.rowSize(row)
	return r.inked(found, first, last), found.size > 0
}

// inked is a row with the glyphs from the first to the last, and how far they reach above and below its line.
func (r *arrayReader) inked(row printedRow, first, last int) printedRow {
	row.first, row.last = first, last
	for _, glyph := range r.glyphs[first : last+1] {
		row.height = max(row.height, row.y-glyph.Y+glyph.Height)
		row.depth = max(row.depth, glyph.Y+glyph.Depth-row.y)
	}
	return row
}

// stretchedSize is how high, in em, a bracket is that is more than one of a line: that one has the same size in every font (papers4/0877).
const stretchedSize = 1.3

// stretches is whether a row has a stretched bracket, in an array of its own none: that one has its own rows.
func stretches(node *Node) bool {
	if node.Name == "mo" {
		height, err := strconv.ParseFloat(node.Attr("data-relatex-height"), 64)
		return err == nil && height > stretchedSize
	}
	return node.Name != "mtable" && slices.ContainsFunc(node.Elements(), stretches)
}

// lowerShare is the part of the free space between two rows that the lower one has: half, or more for the one with a stretched bracket. A
// reader's font has other steps of a bracket than TeX's, 3.0 em where 2.55 was printed (books/0010).
func lowerShare(above, below printedRow) float64 {
	switch {
	case above.stretched == below.stretched:
		return 0.5
	case below.stretched:
		return 0.75
	}
	return 0.25
}

// rowRooms are the height and depth of each row: those of LaTeX's strut above the first and below the last at least, and between
// two rows the printed distance, whose free space the two rows share (lowerShare): a reader's font may set either of them larger.
func rowRooms(rows []printedRow) (heights, depths []float64) {
	line, last := math.Inf(1), len(rows)-1
	for index, row := range rows {
		line = min(line, lineStretch*row.size)
		if index > 0 {
			line = min(line, row.y-rows[index-1].y)
		}
	}
	heights, depths = make([]float64, len(rows)), make([]float64, len(rows))
	heights[0], depths[last] = max(rows[0].height, strutHeight*line), max(rows[last].depth, strutDepth*line)
	for index := 1; index < len(rows); index++ {
		above, row := rows[index-1], rows[index]
		distance := row.y - above.y
		free := distance - above.depth - row.height
		heights[index] = min(max(row.height, 0)+float64(max(free, 0)*lowerShare(above, row)), distance)
		depths[index-1] = distance - heights[index]
	}
	return heights, depths
}

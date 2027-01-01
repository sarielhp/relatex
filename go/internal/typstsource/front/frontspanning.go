package front

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
)

// Front matter without a title (frontspanning.go): a class with no profile gives the model no title and no authors,
// only the paragraphs that print them. In a document of two columns LaTeX sets them across the page; in the text they
// would stand in the first column, wrapped to its width (papers6/1236, papers/0216).

const (
	openingWords   = 3 // the words a paragraph is found on the page by
	nameWords      = 2 // the words of a name
	openingOffsets = 4 // how many words at its start may read otherwise there (a mark, a formula)
	rowTolerance   = 4 // two words this near in height, in points, stand on one line
)

// placedBlock: a paragraph found on page 1: its index among the front blocks, the middle height and the sides of its
// first line, and whether a line of it, and its first, crosses the gutter.
type placedBlock struct {
	index          int
	y, left, right float64
	crosses, first bool
	below          [][2]float64 // the sides of its other lines, by the number of its words
}

// consumeSpanningBlocks: the first paragraphs of the document, as far as page 1 sets them across the columns, print in
// the front matter's place above them.
func consumeSpanningBlocks(ctx *core.Ctx) {
	if ctx.Page.Columns != 2 {
		return
	}
	places := placedBlocks(ctx)
	fm(ctx).spanningRows = spanningRows(ctx, places[:spanningCount(ctx.Page, places)])
	for _, id := range spanningBlocks(ctx) {
		ctx.Consume(id)
	}
}

// spanningBlocks: the paragraphs of the rows.
func spanningBlocks(ctx *core.Ctx) []string {
	blocks := []string{}
	for _, row := range fm(ctx).spanningRows {
		blocks = append(blocks, slices.Concat(row...)...)
	}
	return blocks
}

// placedBlocks: the paragraphs that open the document and are found on page 1.
func placedBlocks(ctx *core.Ctx) []placedBlock {
	words, tokens := letteredWords(readableWords(ctx.Doc.FirstWords))
	places := []placedBlock{}
	starts := []int{}
	from := 0
	for index, id := range fm(ctx).frontBlocks {
		node := ctx.Node(id)
		if node.Type != "paragraph" {
			break
		}
		if start := openingOnPage(words, tokens, node, from); start >= 0 {
			places = append(places, placedBlock{index: index})
			starts = append(starts, start)
			from = start + 1
		}
	}
	for at := range places {
		end := min(starts[at]+maxNoticeWords, len(words)) // of the last paragraph, whose end the page does not tell
		if at+1 < len(places) {
			end = starts[at+1]
		}
		own := words[starts[at]:end]
		places[at].crosses = crossesGutter(ctx.Page, own)
		box := wordBox(own[0])
		places[at].y, places[at].left, places[at].right = (box[1]+box[3])/2, box[0], box[2]
		line := []pagesetup.LayoutWord{}
		for _, word := range own {
			if next := wordBox(word); onLine(next, places[at].y) {
				line = append(line, word)
				places[at].left, places[at].right = min(places[at].left, next[0]), max(places[at].right, next[2])
			}
		}
		places[at].first = crossesGutter(ctx.Page, line)
		count := len(strings.Fields(remainingText(markup.BlockSpans(ctx.Node(fm(ctx).frontBlocks[places[at].index])))))
		places[at].below = lineSides(own[len(line):max(len(line), min(count, len(own)))])
	}
	return places
}

// lineSides are the left and right sides of the lines that the words stand on.
func lineSides(words []pagesetup.LayoutWord) [][2]float64 {
	sides := [][2]float64{}
	y := 0.0
	for index, word := range words {
		box := wordBox(word)
		if index == 0 || !onLine(box, y) {
			y = (box[1] + box[3]) / 2
			sides = append(sides, [2]float64{box[0], box[2]})
			continue
		}
		last := &sides[len(sides)-1]
		last[0], last[1] = min(last[0], box[0]), max(last[1], box[2])
	}
	return sides
}

// InMiddle tells whether page 1 has a line of the paragraph, one before the first section, in the middle of the text and not
// from its one side to the other. The document says so of the lines that TeX centred; a class may have moved one there by other
// means. Those set across two columns are a title and its authors, whose first line may fill the page (papers6/0316). Every other line is
// an ordinary one, as was nearly every one of 75 in the stored papers ("Received …", a first sentence). In one column the line is all
// that stands at its height: "and B. Author" is a paragraph of its own behind the mark of A. Author (papers4/1025). The first line of a
// table of authors may be wider than its names, by the space of \and (papers3/0719): its other lines tell.
func InMiddle(ctx *core.Ctx, id string) bool {
	const near = 6 // points
	if fm(ctx).inMiddle == nil {
		fm(ctx).inMiddle = map[string]bool{}
		left, right := ctx.Page.Left, ctx.Page.Width-ctx.Page.Right
		words, _ := readableWords(ctx.Doc.FirstWords)
		for _, place := range placedBlocks(ctx) {
			for _, word := range words {
				if box := wordBox(word); ctx.Page.Columns == 1 && onLine(box, place.y) {
					place.left, place.right = min(place.left, box[0]), max(place.right, box[2])
				}
			}
			fm(ctx).inMiddle[fm(ctx).frontBlocks[place.index]] = slices.ContainsFunc(append(place.below, [2]float64{place.left, place.right}), func(line [2]float64) bool {
				before, behind := line[0]-left, right-line[1]
				return before > near && absFloat(before-behind) <= near
			})
		}
		before := ""
		for _, id := range fm(ctx).frontBlocks {
			if _, placed := fm(ctx).inMiddle[id]; !placed && len(readableText(ctx, id)) == 0 {
				fm(ctx).inMiddle[id] = fm(ctx).inMiddle[before]
			}
			before = id
		}
		for _, across := range spanningBlocks(ctx) {
			fm(ctx).inMiddle[across] = true
		}
	}
	return fm(ctx).inMiddle[id]
}

// readableText is the letters and digits of the paragraph outside its formulas: none for a mark alone, which stands with the one before it.
func readableText(ctx *core.Ctx, id string) string {
	return markup.ComparableText(remainingText(markup.BlockSpans(ctx.Node(id))))
}

// letteredWords leaves out the words that read as nothing (a dash, a star): a search for text passes over them.
func letteredWords(words []pagesetup.LayoutWord, tokens [][]string) ([]pagesetup.LayoutWord, [][]string) {
	lettered, readings := []pagesetup.LayoutWord{}, [][]string{}
	for index, word := range words {
		if tokens[index][0] != "" {
			lettered, readings = append(lettered, word), append(readings, tokens[index])
		}
	}
	return lettered, readings
}

func onLine(box [4]float64, y float64) bool {
	return absFloat(float64((box[1]+box[3])/2)-y) <= rowTolerance
}

// spanningCount: how many of the paragraphs stand above the two columns: those with a line across the gutter, the ones
// beside or above one that opens with such a line (authors in a row, papers6/0316; a venue over the title,
// papers6/0793), and the rest of the last one's column.
func spanningCount(page pagesetup.PageSetup, places []placedBlock) int {
	count, lowest, pending := 0, 0.0, 0.0
	for at, place := range places {
		if at == count {
			pending = place.y
		}
		pending = min(pending, place.y)
		if place.crosses && at == count || place.first && pending <= place.y+rowTolerance {
			for ; count <= at; count++ {
				lowest = max(lowest, places[count].y)
			}
		}
	}
	middle := page.Left + float64(page.TextWidthPt()/2)
	for ; count > 0 && count < len(places); count++ {
		next := places[count]
		if next.y > lowest+rowTolerance && (next.left < middle || places[count-1].left < middle) {
			break
		}
		lowest = max(lowest, next.y)
	}
	return count
}

// spanningRows: the paragraphs in the rows page 1 sets them in, each row's cells side by side. A paragraph on the first
// line of its row opens a cell; one below it goes on with the cell it stands under, or opens the next row. A paragraph
// not found on the page stands with the one before it.
func spanningRows(ctx *core.Ctx, places []placedBlock) [][][]string {
	rows := [][][]string{}
	var first, column placedBlock // the first paragraph of the row and of its last cell
	next := 0
	for at, place := range places {
		ids := []string{fm(ctx).frontBlocks[place.index]}
		if len(rows) == 0 {
			ids = fm(ctx).frontBlocks[:place.index+1]
			next = place.index
		}
		row := len(rows) - 1
		if row >= 0 {
			cell := len(rows[row]) - 1
			rows[row][cell] = append(rows[row][cell], fm(ctx).frontBlocks[next+1:place.index]...)
		}
		next = place.index
		switch {
		case row >= 0 && absFloat(place.y-first.y) <= rowTolerance:
			rows[row] = append(rows[row], ids)
			column = place
		case row >= 0 && (rowGoesOn(places[at+1:], first) || len(rows[row]) > 1 && under(place, column)):
			cell := len(rows[row]) - 1
			rows[row][cell] = append(rows[row][cell], ids...)
		default:
			rows = append(rows, [][]string{append([]string{}, ids...)})
			first, column = place, place
		}
	}
	return rows
}

// rowGoesOn: a later paragraph stands on the first line of the row.
func rowGoesOn(later []placedBlock, first placedBlock) bool {
	for _, place := range later {
		if absFloat(place.y-first.y) <= rowTolerance {
			return true
		}
	}
	return false
}

// under: the paragraph's first line is centred under the cell's.
func under(place, column placedBlock) bool {
	centre, width := float64((place.left+place.right)/2), max(place.right-place.left, column.right-column.left)
	return absFloat(centre-float64((column.left+column.right)/2)) < width/2
}

// openingOnPage: the index of the first words of the paragraph among the page's, at or after from; -1 when they are
// not there. Two words are a name whose mark is a word of its own on the page (papers6/0498).
func openingOnPage(words []pagesetup.LayoutWord, tokens [][]string, node *paperdoc.Node, from int) int {
	text := strings.Fields(remainingText(markup.BlockSpans(node)))
	openings := [][]string{text[:min(openingWords, len(text))], text[:min(nameWords, len(text))]}
	for skip := 1; skip < min(openingOffsets, len(text)); skip++ {
		openings = append(openings, text[skip:min(skip+openingWords, len(text))])
	}
	for _, opening := range openings {
		if markup.ComparableText(strings.Join(opening, "")) == "" {
			continue
		}
		if box, ok := nameBoxAt(words, tokens, strings.Join(opening, " "), from); ok {
			return box.start
		}
	}
	return -1
}

// crossesGutter: words next to each other on a line, with no gap as wide as the gutter between them, reach over the middle by
// more than a gutter on both sides, or on neither. A column's own line may end a little over the middle that the margins
// give, which are a guess on a page with little text.
func crossesGutter(page pagesetup.PageSetup, words []pagesetup.LayoutWord) bool {
	middle := page.Left + float64(page.TextWidthPt()/2)
	from, to := middle-page.Gutter, middle+page.Gutter
	var run [4]float64
	for index, word := range words {
		box := wordBox(word)
		if index > 0 && run[1] < box[3] && box[1] < run[3] && box[0] >= run[0] && box[0]-run[2] < page.Gutter {
			box = [4]float64{run[0], min(run[1], box[1]), max(run[2], box[2]), max(run[3], box[3])}
		}
		run = box
		if run[0] < middle && run[2] > middle && (run[0] < from) == (run[2] > to) {
			return true
		}
	}
	return false
}

// renderSpanning: the rows as Typst source.
func renderSpanning(ctx *core.Ctx, env core.Env) []string {
	parts := []string{}
	for _, row := range fm(ctx).spanningRows {
		cells := []string{}
		for _, ids := range row {
			lines := []string{}
			for _, id := range ids {
				node := ctx.Node(id)
				line := SmallPrint(ctx, env, node, ctx.Renderer().Paragraph(ctx, node, env))
				lines = append(lines, spanningNotice(ctx, node, line))
			}
			if cell := markup.JoinPresent("\n\n", lines...); cell != "" {
				cells = append(cells, cell)
			}
		}
		if len(cells) > 0 {
			parts = append(parts, arrangeEntries(cells, len(cells), nil))
		}
	}
	return parts
}

// spanningNotice: a paragraph set across the columns, at its recorded size where that is above the text's (a title).
func spanningNotice(ctx *core.Ctx, node *paperdoc.Node, text string) string {
	pt, ok := DominantSizePt(markup.BlockSpans(node))
	if !ok || text == "" || pt <= baseTextSize(ctx)+sizeStep {
		return text
	}
	return "#block(width: 100%)[#set text(size: " + PtText(pt) + ")\n" + text + "]"
}

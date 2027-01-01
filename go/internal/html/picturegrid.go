package html

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// Pictures TeX printed beside one another stand so on the page: the figure is a grid, and each of its children has its column and
// row there. Nothing is wrapped or moved in the document, so that the order of reading stays, and a reader without grids shows
// the pictures one under the other.

// gridCSS puts what belongs to no picture (a caption, a description that opens) across the figure. A narrow window shows one picture
// under the other; a row of pictures in a paragraph wraps onto new lines when the window is narrower. The margins of two paragraphs in a grid
// add up, so each has half of the usual one.
const gridCSS = `figure[data-pictures="grid"] { column-gap: .75rem; }
figure[data-pictures="grid"] > * { grid-column: 1 / -1; min-width: 0; }
figure[data-pictures="grid"] > p { margin-block: .5rem; }
figure > p[style*="display:grid"], p[data-pictures="grid"] { gap: .5rem; }
figure > p[style*="display:grid"] > span[data-kind="text"], p[data-pictures="grid"] > span[data-kind="text"], p[data-pictures="row"] > span[data-kind="text"] { position: absolute; }
figure > p[style*="display:grid"] > span[data-kind="rule"], p[data-pictures="grid"] > span[data-kind="rule"] { grid-column: 1 / -1; max-width: 100%; }
figure > div.paragraph[style*="display:flex"] > .table-scroll { min-width: 0 !important; max-width: 100%; margin-inline: 0; }
figure > div[style*="display:flex"] > [data-line-break] { display: none; }
p[data-pictures="row"] { position: relative; display: flex; flex-wrap: wrap; align-items: flex-end; gap: .5rem; }
span[data-join="room"] { display: inline-flex; box-sizing: border-box; max-width: 100%; min-width: 0; }
span[data-join="picture"] { display: block; min-width: 0; white-space: normal; text-align: center; text-indent: 0; }
span[data-join="picture"] > :first-child { display: block; margin-inline: auto; }
@media (max-width: 30rem) { figure[data-pictures="grid"], figure > p[style*="display:grid"], p[data-pictures="grid"] { display: block !important; } figure > p[style*="display:grid"] > span[data-kind="text"], p[data-pictures="grid"] > span[data-kind="text"] { position: static; } }
` + describedGridCSS

// tablesBesideStyle puts the tables of a paragraph beside each other; those of a centred paragraph stand so by authorBoxesCSS.
const tablesBesideStyle = "display:flex;flex-wrap:wrap;justify-content:center;align-items:center"

// mostColumns is the finest grid for rows of different numbers of pictures.
const mostColumns = 60

// printedSlack is how much narrower, in pt, a picture may be recorded in print than in the document (papersource.sameSizeSP).
const printedSlack = 0.04

// gridColumn is a column of a band: its cells, one under the other.
type gridColumn struct {
	place htmlkit.Place
	cells []htmlkit.PictureCell
}

// figureGrid is how a figure shows pictures side by side: its own style and those of its children, and the pictures that share a cell
// of their paragraph's grid with the words after them.
type figureGrid struct {
	style    string
	children map[string]string
	captured map[string]bool
}

// gridOf is the grid of a figure; the zero value for one whose pictures stand one under the other.
func gridOf(float *paperdoc.Node, nodes map[string]*paperdoc.Node) figureGrid {
	bands := pictureBands(htmlkit.PictureCells(float, nodes))
	grid := figureGrid{children: map[string]string{}, captured: map[string]bool{}}
	blocks := htmlkit.BlockPlaces(float)
	if slices.ContainsFunc(bands, func(band []gridColumn) bool { return len(band) > 1 }) || labelsBeside(bands, blocks) {
		grid.style, grid.children = placedGrid(bands, float.Children, nodes, blocks)
	}
	for _, child := range float.Children {
		if node := nodes[child]; node != nil && node.Align == nil && len(htmlkit.TablesBeside(float, node.Content, nodes)) > 0 {
			grid.children[child] = strings.TrimPrefix(grid.children[child]+";"+tablesBesideStyle, ";")
			continue
		}
		cells := htmlkit.ParagraphCells(float, nodes[child], nodes)
		style := paragraphGrid(cells)
		if style == "" {
			continue
		}
		grid.children[child] = strings.TrimPrefix(grid.children[child]+";"+style, ";")
		for _, cell := range cells {
			if cell.Words {
				grid.captured[cell.Children[0]] = true
			}
		}
	}
	grid.describedPlaces(float, nodes)
	return grid
}

// labelsBeside is whether the pictures stand one under the other and several labels beside each other under one of them, as those of the
// parts of a picture that is one file (papers3/0608).
func labelsBeside(bands [][]gridColumn, blocks map[string]htmlkit.Place) bool {
	return len(bands) > 0 && len(blocks) > 1 && sameColumns(bands) && slices.Max(columnSubCounts(bands, blocks)) > 1
}

// singleRowGapSP is the smallest gap between pictures in one paragraph row that warrants preserving as a grid column-gap (5 pt: wider
// than a normal inter-word space, narrower than \quad at 10 pt).
const singleRowGapSP = 5 << 16

// paragraphGrid is the style of a paragraph of nothing but pictures, printed in several rows: the page would break its lines elsewhere,
// and TeX may have gone down a column first. The pictures keep their own styles and follow each other through the grid, across it
// or down; "" when they do not come to their places so. Pictures with words are a grid also in a single row or column (papers5/1327),
// where print has room for the words under them. A single row of pictures with a wide printed gap (e.g. \quad) keeps that gap.
func paragraphGrid(cells []htmlkit.PictureCell) string {
	var columns []gridColumn
	rows := 0
	bands := pictureBands(cells)
	for _, band := range bands {
		if len(band) > len(columns) {
			columns = band
		}
		deepest := 0
		for _, column := range band {
			deepest = max(deepest, len(column.cells))
		}
		rows += deepest
	}
	words := len(cells) > 0 && cells[0].Words
	if !words && rows == 1 && len(bands) == 1 && len(bands[0]) > 1 {
		return singleRowGrid(bands[0])
	}
	if !words && rows < 2 || words && !roomForWords(bands) {
		return ""
	}
	places := cellPlaces(bands)
	across, down := true, true
	for index, cell := range cells {
		at := places[cell.Children[0]]
		across = across && at == [2]int{index / len(columns), index % len(columns)}
		down = down && at == [2]int{index % rows, index / rows}
	}
	widths := trackWidths(bands)
	if len(cells) > 0 && cells[0].Words { // a word wider than its picture is not to run into the next one (papers4/1118)
		widths = strings.ReplaceAll(widths, "minmax(0,", "minmax(min-content,")
	}
	style := "display:grid;justify-content:center;justify-items:center;grid-template-columns:" + widths
	switch {
	case across:
		return style + centredRows(bands)
	case down && !slices.ContainsFunc(cells, func(cell htmlkit.PictureCell) bool { return cell.Rule }):
		return fmt.Sprintf("%s;grid-template-rows:repeat(%d,auto);grid-auto-flow:column", style, rows)
	}
	return ""
}

// centredRows centres the pictures of each row on each other where print does, as minipages beside each other are; "" otherwise.
func centredRows(bands [][]gridColumn) string {
	style := ""
	for _, band := range bands {
		var row []htmlkit.PictureCell
		for _, column := range band {
			row = append(row, column.cells...)
		}
		switch rowAlignItems(row) {
		case "align-items:center":
			style = ";align-items:center"
		case "align-items:flex-start":
			return ""
		}
	}
	return style
}

// singleRowGrid preserves the printed horizontal gap (e.g. \quad) between pictures in a single-row paragraph.
func singleRowGrid(band []gridColumn) string {
	gap := int64(math.MaxInt64)
	for index := 1; index < len(band); index++ {
		gap = min(gap, band[index].place.Left-band[index-1].place.Right)
	}
	if gap < singleRowGapSP {
		return ""
	}
	widths := make([]string, len(band))
	for index, column := range band {
		widths[index] = fmt.Sprintf("minmax(0,%.1fpt)", ptUp(column.place.Right-column.place.Left))
	}
	return fmt.Sprintf("display:grid;justify-content:center;justify-items:center;grid-template-columns:%s;column-gap:%.1fpt",
		strings.Join(widths, " "), ptUp(gap))
}

func ptUp(sp int64) float64 {
	return math.Ceil((geometry.SPToBP(float64(sp))+printedSlack)*10) / 10
}

// roomForWords is whether a line of words fits between the pictures of each column.
func roomForWords(bands [][]gridColumn) bool {
	const line = 6 << 16 // 6 pt
	bottom := int64(math.MinInt64) / 2
	for _, band := range bands {
		deepest := bottom
		for _, column := range band {
			above := bottom
			for _, cell := range column.cells {
				if cell.Place.Top-above < line {
					return false
				}
				above = cell.Place.Bottom
			}
			deepest = max(deepest, above)
		}
		bottom = deepest
	}
	return true
}

// cellPlaces are the row and the column of each picture.
func cellPlaces(bands [][]gridColumn) map[string][2]int {
	places, row := map[string][2]int{}, 0
	for _, band := range bands {
		deepest := 0
		for number, column := range band {
			for index, cell := range column.cells {
				places[cell.Children[0]] = [2]int{row + index, number}
			}
			deepest = max(deepest, len(column.cells))
		}
		row += deepest
	}
	return places
}

// placedGrid is a grid of bands, and the places in it of the children, those of no band in rows of their own.
func placedGrid(bands [][]gridColumn, children []string, nodes map[string]*paperdoc.Node, blockPlaces map[string]htmlkit.Place) (string, map[string]string) {
	trailing := make([][]string, len(bands))
	tracks, bandOf := 1, map[string]int{}
	for index := range bands {
		trailing[index] = splitBandTrailing(&bands[index], nodes)
		tracks = lcm(tracks, len(bands[index]))
		for _, column := range bands[index] {
			for _, cell := range column.cells {
				for _, child := range cell.Children {
					bandOf[child] = index
				}
			}
		}
		for _, child := range trailing[index] {
			bandOf[child] = index
		}
	}
	if tracks > mostColumns {
		return "", map[string]string{}
	}
	layout := computeGridLayout(bands, tracks, blockPlaces)
	styles, row, written := map[string]string{}, 1, map[int]bool{}
	for _, child := range children {
		band, ok := bandOf[child]
		switch {
		case !ok:
			styles[child] = fmt.Sprintf("grid-row:%d", row)
			row++
		case !written[band]:
			written[band] = true
			row += layout.placeBand(bands[band], row, styles, blockPlaces)
			for _, extra := range trailing[band] {
				styles[extra] = fmt.Sprintf("grid-row:%d", row)
				row++
			}
		}
	}
	return "display:grid;grid-template-columns:" + layout.columns, styles
}

// gridLayout describes the CSS columns of a figure grid and how each band maps into them.
type gridLayout struct {
	columns    string
	first      int
	tracks     int
	mathMiddle int // > 0 when a middle track, as wide as the printed gap, holds a display_math cell between two halves
	subCounts  []int
}

func computeGridLayout(bands [][]gridColumn, tracks int, blockPlaces map[string]htmlkit.Place) gridLayout {
	if sameColumns(bands) {
		subs := columnSubCounts(bands, blockPlaces)
		widths := subTrackWidths(bands, subs, blockPlaces)
		return gridLayout{columns: "minmax(0,1fr) " + widths + " minmax(0,1fr)", first: 2, subCounts: subs}
	}
	if leftHalf, room, ok := mathMiddleHalf(bands); ok {
		half := fmt.Sprintf("repeat(%d,minmax(0,1fr))", leftHalf)
		return gridLayout{columns: half + fmt.Sprintf(" minmax(0,%.1fpt) ", geometry.SPToBP(float64(room))) + half, first: 1, tracks: leftHalf * 2, mathMiddle: leftHalf + 1}
	}
	return gridLayout{columns: fmt.Sprintf("repeat(%d,minmax(0,1fr))", tracks), first: 1, tracks: tracks}
}

// mathMiddleHalf returns the track count per side, and the width of the gap with the formula, when one band has a Math cell between two columns and every other band is even.
func mathMiddleHalf(bands [][]gridColumn) (half int, room int64, ok bool) {
	hasMath := false
	half = 1
	for _, band := range bands {
		if len(band) == 3 && len(band[1].cells) == 1 && band[1].cells[0].Math {
			hasMath, room = true, max(room, band[1].place.Right-band[1].place.Left)
			continue
		}
		if len(band)%2 != 0 {
			return 0, 0, false
		}
		half = lcm(half, len(band)/2)
	}
	if !hasMath || half*2+1 > mostColumns {
		return 0, 0, false
	}
	return half, room, true
}

// placeBand gives the children of a band their places; it returns how many rows the band has.
func (g gridLayout) placeBand(band []gridColumn, startRow int, styles map[string]string, blockPlaces map[string]htmlkit.Place) int {
	if g.mathMiddle > 0 {
		return g.placeMathMiddleBand(band, startRow, styles, blockPlaces)
	}
	span := 0
	if len(g.subCounts) == 0 {
		span = g.tracks / len(band)
	}
	col, most := g.first, 0
	for index, column := range band {
		width := span
		if len(g.subCounts) > index {
			width = g.subCounts[index]
		}
		most = max(most, placeColumn(column, col, width, startRow, styles, blockPlaces))
		col += width
	}
	return most
}

func (g gridLayout) placeMathMiddleBand(band []gridColumn, startRow int, styles map[string]string, blockPlaces map[string]htmlkit.Place) int {
	if len(band) == 3 && len(band[1].cells) == 1 && band[1].cells[0].Math {
		half := g.mathMiddle - 1
		most := placeColumn(band[0], 1, half, startRow, styles, blockPlaces)
		// The formula has the room of its pictures, which TeX set in it: it stands behind them, over all columns.
		most = max(most, placeColumn(band[1], 1, g.tracks+1, startRow, styles, blockPlaces))
		return max(most, placeColumn(band[2], g.mathMiddle+1, half, startRow, styles, blockPlaces))
	}
	perHalf := len(band) / 2
	span := (g.mathMiddle - 1) / perHalf
	most := 0
	for index, column := range band {
		col := 1 + index*span
		if index >= perHalf {
			col = g.mathMiddle + 1 + (index-perHalf)*span
		}
		most = max(most, placeColumn(column, col, span, startRow, styles, blockPlaces))
	}
	return most
}

func placeColumn(column gridColumn, startCol, span, startRow int, styles map[string]string, blockPlaces map[string]htmlkit.Place) int {
	at := 0
	for _, cell := range column.cells {
		children := cell.Children
		for i := 0; i < len(children); {
			run := sideBySideRun(children[i:], blockPlaces)
			if len(run) > 1 && span == len(run) {
				for k, child := range run {
					styles[child] = fmt.Sprintf("grid-column:%d / span 1;grid-row:%d;justify-self:center", startCol+k, startRow+at)
				}
				at++
				i += len(run)
				continue
			}
			styles[children[i]] = fmt.Sprintf("grid-column:%d / span %d;grid-row:%d;justify-self:center", startCol, span, startRow+at)
			at++
			i++
		}
	}
	return at
}

// sideBySideRun returns the leading consecutive children whose recorded block places stand side by side on one row.
func sideBySideRun(children []string, blockPlaces map[string]htmlkit.Place) []string {
	if len(children) < 2 || len(blockPlaces) == 0 {
		return nil
	}
	first, ok := blockPlaces[children[0]]
	if !ok {
		return nil
	}
	top, bottom, right := first.Top, first.Bottom, first.Right
	end := 1
	for end < len(children) {
		next, ok := blockPlaces[children[end]]
		if !ok || next.Left < right || min(bottom, next.Bottom) <= max(top, next.Top) {
			break
		}
		top, bottom, right = min(top, next.Top), max(bottom, next.Bottom), next.Right
		end++
	}
	if end < 2 {
		return nil
	}
	return children[:end]
}

// splitBandTrailing separates whole-band trailing captions from the last cell of a multi-column band so they span the whole figure.
func splitBandTrailing(band *[]gridColumn, nodes map[string]*paperdoc.Node) []string {
	cols := *band
	if len(cols) < 2 {
		return nil
	}
	lastCol := &cols[len(cols)-1]
	if len(lastCol.cells) == 0 {
		return nil
	}
	lastCell := &lastCol.cells[len(lastCol.cells)-1]
	if len(lastCell.Children) < 2 {
		return nil
	}
	if capCount, lastCap := bandCaptionCount(cols, nodes); capCount == 1 && lastCap != "" && lastCell.Children[len(lastCell.Children)-1] == lastCap {
		lastCell.Children = lastCell.Children[:len(lastCell.Children)-1]
		return []string{lastCap}
	}
	return splitMathBandTrailing(cols, lastCell)
}

func bandCaptionCount(cols []gridColumn, nodes map[string]*paperdoc.Node) (int, string) {
	count, last := 0, ""
	for _, col := range cols {
		for _, cell := range col.cells {
			for _, child := range cell.Children {
				if node := nodes[child]; node != nil && node.Type == "float_caption" {
					count++
					last = child
				}
			}
		}
	}
	return count, last
}

// splitMathBandTrailing pulls trailing caption paragraphs off the last cell when a band is joined by display_math and no earlier cell has captions.
func splitMathBandTrailing(cols []gridColumn, lastCell *htmlkit.PictureCell) []string {
	hasMath := false
	for _, col := range cols[:len(cols)-1] {
		for _, cell := range col.cells {
			if cell.Math {
				hasMath = true
			} else if len(cell.Children) > 1 {
				return nil
			}
		}
	}
	if !hasMath {
		return nil
	}
	extra := slices.Clone(lastCell.Children[1:])
	lastCell.Children = lastCell.Children[:1]
	return extra
}

func columnSubCounts(bands [][]gridColumn, blockPlaces map[string]htmlkit.Place) []int {
	subs := make([]int, len(bands[0]))
	for index := range subs {
		best := 1
		for _, band := range bands {
			best = max(best, columnMaxSideBySide(band[index], blockPlaces))
		}
		subs[index] = best
	}
	return subs
}

func columnMaxSideBySide(column gridColumn, blockPlaces map[string]htmlkit.Place) int {
	best := 1
	for _, cell := range column.cells {
		for i := range cell.Children {
			best = max(best, len(sideBySideRun(cell.Children[i:], blockPlaces)))
		}
	}
	return best
}

// subTrackWidths are the columns of a grid whose bands have the same ones: a column with words beside each other is divided evenly among them,
// each part at least as wide as the words in it.
func subTrackWidths(bands [][]gridColumn, subs []int, blockPlaces map[string]htmlkit.Place) string {
	var parts []string
	for index, sub := range subs {
		widest := int64(0)
		isMath := false
		for _, band := range bands {
			if index < len(band) {
				widest = max(widest, columnRoom(band, index), widestLabel(band[index], sub, blockPlaces)*int64(sub))
				isMath = isMath || (len(band[index].cells) == 1 && band[index].cells[0].Math)
			}
		}
		low := "0"
		if isMath {
			low = "min-content"
		}
		each := ptUp(widest / int64(sub))
		for range sub {
			parts = append(parts, fmt.Sprintf("minmax(%s,%.1fpt)", low, each))
		}
	}
	return strings.Join(parts, " ")
}

// widestLabel is the width of the widest of the words of a column that stand beside each other in its parts, 0 for a column of one part.
func widestLabel(column gridColumn, parts int, blockPlaces map[string]htmlkit.Place) int64 {
	widest := int64(0)
	for _, cell := range column.cells {
		for index := range cell.Children {
			if run := sideBySideRun(cell.Children[index:], blockPlaces); parts > 1 && len(run) == parts {
				for _, child := range run {
					widest = max(widest, blockPlaces[child].Right-blockPlaces[child].Left)
				}
			}
		}
	}
	return widest
}

// pictureBands are the cells by the bands they were printed in, from the top down, and in a band by its columns from the left. A
// picture as high as two beside it makes one band with them.
func pictureBands(cells []htmlkit.PictureCell) [][]gridColumn {
	byTop := slices.Clone(cells)
	slices.SortStableFunc(byTop, func(a, b htmlkit.PictureCell) int { return cmp.Compare(a.Place.Top, b.Place.Top) })
	var bands [][]htmlkit.PictureCell
	bottom := int64(math.MinInt64)
	for _, cell := range byTop {
		if len(bands) == 0 || cell.Place.Top+(cell.Place.Bottom-cell.Place.Top)/10 >= bottom {
			bands = append(bands, nil)
		}
		bands[len(bands)-1] = append(bands[len(bands)-1], cell)
		bottom = max(bottom, cell.Place.Bottom)
	}
	result := make([][]gridColumn, len(bands))
	for index, band := range bands {
		result[index] = bandColumns(band)
	}
	return result
}

// bandColumns are the columns of a band. Pictures whose empty margins overlap stand beside each other (papers6/1423).
func bandColumns(band []htmlkit.PictureCell) []gridColumn {
	var columns []gridColumn
	for _, cell := range band {
		at := slices.IndexFunc(columns, func(column gridColumn) bool {
			return cell.Place.Left < column.place.Right-(column.place.Right-column.place.Left)/4 && column.place.Left < cell.Place.Right-(cell.Place.Right-cell.Place.Left)/4
		})
		if at < 0 {
			columns = append(columns, gridColumn{place: cell.Place})
			at = len(columns) - 1
		}
		column := &columns[at]
		column.cells = append(column.cells, cell)
		column.place.Left, column.place.Right = min(column.place.Left, cell.Place.Left), max(column.place.Right, cell.Place.Right)
	}
	slices.SortStableFunc(columns, func(a, b gridColumn) int { return cmp.Compare(a.place.Left, b.place.Left) })
	return columns
}

func sameColumns(bands [][]gridColumn) bool {
	return !slices.ContainsFunc(bands, func(band []gridColumn) bool { return len(band) != len(bands[0]) })
}

// trackWidths are the columns as wide as their widest picture and the room beside it, which a narrower page shares out. They are
// rounded up, from a bit more than was printed: a column narrower than its picture in any band would squeeze it.
func trackWidths(bands [][]gridColumn) string {
	most := 0
	for _, band := range bands {
		most = max(most, len(band))
	}
	widths := make([]string, most)
	for index := range widths {
		widest := int64(0)
		for _, band := range bands {
			if index < len(band) {
				widest = max(widest, columnRoom(band, index))
			}
		}
		widths[index] = fmt.Sprintf("minmax(0,%.1fpt)", math.Ceil((geometry.SPToBP(float64(widest))+printedSlack)*10)/10)
	}
	return strings.Join(widths, " ")
}

// columnRoom is the width of a column up to the middle of the gaps beside it, the same on both sides of its pictures.
func columnRoom(band []gridColumn, index int) int64 {
	place := band[index].place
	gap := int64(0)
	if index > 0 {
		gap = max(gap, place.Left-band[index-1].place.Right)
	}
	if index+1 < len(band) {
		gap = max(gap, band[index+1].place.Left-place.Right)
	}
	return place.Right - place.Left + gap
}

func lcm(a, b int) int {
	divisor, rest := a, b
	for rest != 0 {
		divisor, rest = rest, divisor%rest
	}
	return a / divisor * b
}

// placedInGrid gives the element a rendered block opens with its place in the figure's grid.
func placedInGrid(markup, style string) string {
	if parts := strings.Split(style, detailsStyles); len(parts) > 1 {
		markup, style = placedDescriptions(markup, parts[1:]), parts[0]
	}
	end := strings.IndexByte(markup, '>')
	if style == "" || !strings.HasPrefix(markup, "<") || end < 0 {
		return markup
	}
	if at := strings.Index(markup[:end], ` style="`); at >= 0 {
		at += len(` style="`)
		return markup[:at] + style + ";" + markup[at:]
	}
	return markup[:end] + ` style="` + style + `"` + markup[end:]
}

// cellEdge closes the cell of the picture before a span and opens that of the span, where it is a picture with words after it
// or a picture in a row with unequal room before the next picture. The cell is a joined run to all that reads the page: it is
// no text of its own, and the words and their order stay.
func (p *Paper) cellEdge(content []*paperdoc.Span, index int, open *bool) string {
	if len(p.pictureRoom) > 0 {
		return p.roomEdge(content, index, open)
	}
	edge := ""
	starts := index < len(content) && content[index].Type == "image" && content[index].ID != nil && p.captured[*content[index].ID]
	if *open && (starts || index == len(content)) {
		edge, *open = "</span>", false
	}
	if starts {
		edge, *open = edge+`<span data-join="picture">`, true
	}
	return edge
}

func (p *Paper) roomEdge(content []*paperdoc.Span, index int, open *bool) string {
	edge := ""
	if *open {
		edge, *open = "</span>", false
	}
	if index < len(content) && content[index].Type == "image" && content[index].ID != nil {
		if style := p.pictureRoom[*content[index].ID]; style != "" {
			edge, *open = edge+`<span data-join="room" style="`+style+`">`, true
		}
	}
	return edge
}

// pictureParagraph lays out a paragraph of pictures outside a float with the printed room between them
// as a share of the printed column width, or as a grid when printed in several rows.
func (p *Paper) pictureParagraph(node *paperdoc.Node, spans []*paperdoc.Span) (string, string, bool) {
	cells := htmlkit.ParagraphCells(node, node, p.doc.Nodes)
	if len(cells) < 2 || cells[0].Words {
		return "", "", false
	}
	bands := pictureBands(cells)
	if len(bands) == 1 && len(bands[0]) == len(cells) {
		colWidth := derefInt64(node.Semantics.WidthSP)
		if colWidth <= 0 {
			if widths := p.columnWidths(); len(widths) > 0 {
				colWidth = widths[0]
			}
		}
		style, room, ok := pictureRowStyle(node, cells, colWidth)
		if !ok {
			return "", "", false
		}
		outer := p.pictureRoom
		p.pictureRoom = room
		content := p.spans(spans)
		p.pictureRoom = outer
		return content, ` data-pictures="row" style="` + style + `"`, true
	}
	style := paragraphGrid(cells)
	if style == "" {
		return "", "", false
	}
	if align := rowJustify(node); align != "center" {
		target := "start"
		if align == "flex-end" {
			target = "end"
		}
		style = strings.Replace(style, "justify-content:center", "justify-content:"+target, 1)
	}
	return p.spans(spans), ` data-pictures="grid" style="` + style + `"`, true
}

func pictureRowStyle(node *paperdoc.Node, cells []htmlkit.PictureCell, colWidth int64) (string, map[string]string, bool) {
	const edgeTol, minRoom, overlapTol = 3 * 65536, 6 * 65536, 2 * 65536
	if colWidth <= 0 {
		return "", nil, false
	}
	gaps, sum := make([]int64, len(cells)-1), int64(0)
	for i := 1; i < len(cells); i++ {
		raw := cells[i].Place.Left - cells[i-1].Place.Right
		if raw < -overlapTol {
			return "", nil, false
		}
		gaps[i-1] = max(int64(0), raw)
		sum += gaps[i-1]
	}
	minGap, maxGap, lastRight := slices.Min(gaps), slices.Max(gaps), cells[len(cells)-1].Place.Right
	bothEdges := cells[0].Place.Left <= edgeTol && colWidth-lastRight <= edgeTol && lastRight <= colWidth+edgeTol
	if !bothEdges && maxGap < minRoom {
		return "", nil, false
	}
	var parts []string
	if align := rowAlignItems(cells); align != "" {
		parts = append(parts, align)
	}
	equal := len(gaps) == 1 || maxGap-minGap <= max(int64(4*65536), maxGap/10)
	if equal && bothEdges {
		return strings.Join(append(parts, "justify-content:space-between"), ";"), nil, true
	}
	if justify := rowJustify(node); justify != "" {
		parts = append(parts, "justify-content:"+justify)
	}
	if equal {
		pct := min(float64(sum)/float64(len(gaps))/float64(colWidth)*100, 95.0)
		return strings.Join(append(parts, fmt.Sprintf("column-gap:%.1f%%", pct)), ";"), nil, true
	}
	return strings.Join(append(parts, "column-gap:0"), ";"), unequalRoom(cells, gaps, colWidth, bothEdges, minGap, maxGap), true
}

func unequalRoom(cells []htmlkit.PictureCell, gaps []int64, colWidth int64, bothEdges bool, minGap, maxGap int64) map[string]string {
	room := map[string]string{}
	for i, g := range gaps {
		if bothEdges && g == maxGap && maxGap > minGap*2 {
			room[cells[i].Children[0]] = "margin-inline-end:auto"
		} else if g > 0 {
			room[cells[i].Children[0]] = fmt.Sprintf("padding-inline-end:%.1f%%", min(float64(g)/float64(colWidth)*100, 95.0))
		}
	}
	return room
}

func rowJustify(node *paperdoc.Node) string {
	if node.Align == nil {
		return ""
	}
	if *node.Align == "center" {
		return "center"
	}
	if *node.Align == "right" {
		return "flex-end"
	}
	return ""
}

func rowAlignItems(cells []htmlkit.PictureCell) string {
	const tol = 4 * 65536
	nearAll := func(at func(htmlkit.Place) int64) bool {
		first := at(cells[0].Place)
		return !slices.ContainsFunc(cells[1:], func(c htmlkit.PictureCell) bool {
			d := at(c.Place) - first
			return d > tol || d < -tol
		})
	}
	if nearAll(func(p htmlkit.Place) int64 { return p.Bottom }) {
		return ""
	}
	if nearAll(func(p htmlkit.Place) int64 { return p.Top }) {
		return "align-items:flex-start"
	}
	if nearAll(func(p htmlkit.Place) int64 { return (p.Top + p.Bottom) / 2 }) {
		return "align-items:center"
	}
	return ""
}

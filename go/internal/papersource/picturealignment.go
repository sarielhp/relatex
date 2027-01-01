package papersource

import (
	"math"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

// A paragraph of pictures has no glyph and hence no line in the glyph map: its place is that of the boxes of its pictures.

// picturesOnly are the pictures of a paragraph that holds nothing else; nil for any other node.
func picturesOnly(node *paperdoc.Node) []*paperdoc.Span {
	if node.Type != "paragraph" || len(node.Children) > 0 {
		return nil
	}
	var images []*paperdoc.Span
	for _, span := range node.Content {
		switch {
		case span.Type == "image" && !unsized(span):
			images = append(images, span)
		case !blankSpan(span):
			return nil
		}
	}
	return images
}

// framedPicture is the picture of a paragraph that holds it in the four rules of a frame (\fbox) and nothing else.
func framedPicture(node *paperdoc.Node) []*paperdoc.Span {
	bare := *node
	bare.Content = slices.DeleteFunc(slices.Clone(node.Content), func(span *paperdoc.Span) bool { return span.Type == "rule" })
	images := picturesOnly(&bare)
	rules := len(node.Content) - len(bare.Content)
	if len(images) != 1 || rules != 4 {
		return nil
	}
	return images
}

// blankSpan is whether a span is only space.
func blankSpan(span *paperdoc.Span) bool {
	return span.Type == "text" && (span.Text == nil || strings.TrimSpace(*span.Text) == "")
}

// alignPictures centres the paragraphs of pictures TeX printed in the middle of a column, and records
// the column-relative places of multi-picture paragraphs outside floats so HTML keeps the printed room between them.
func (s *Source) alignPictures(document *paperdoc.Document, pages []picturePage, pageNumbers []int, columns []reading.Extent) map[*paperdoc.Node][]printedRun {
	pictures := map[*paperdoc.Node][]*paperdoc.Span{}
	for _, node := range document.Nodes {
		if images := picturesOnly(node); len(images) > 0 {
			pictures[node] = images
		} else if images := framedPicture(node); images != nil {
			pictures[node] = images
		}
	}
	if len(pictures) == 0 {
		return nil
	}
	inFloat := floatDescendants(document)
	drawn := drawnPictureBoxes(document, s.pictures)
	places := resolvePictureRuns(pictures, floatOrder(document, pictures), pages, pageNumbers, drawn)
	for node, runs := range places {
		if len(runs) == 0 {
			continue
		}
		if node.Align == nil && !slices.ContainsFunc(runs, func(run printedRun) bool {
			own := pictureColumns(run, document, s.pageLabels, columns)
			return !centredRun(run, own) && !(inFloat[node.ID] && aboutTheMiddle(run, own))
		}) {
			align := reading.Centred
			node.Align = &align
		}
		if len(pictures[node]) >= 2 && !inFloat[node.ID] && node.Semantics == nil {
			recordParagraphPlaces(node, pictures[node], runs, document, s.pageLabels, columns)
		}
	}
	return places
}

// fullWidth is the least room at the side of a single centred picture; multiPictureRoom is the least for a row of pictures far
// apart (A \hfill B touches both edges and is not centred).
const (
	fullWidth        = -3.0
	multiPictureRoom = 3.0
	columnEdgeTolSP  = 3 * 65536
)

// farApart is the part of a row that a gap takes where the author spread its pictures (\hfill): two that fill the line with a space between
// them stand in the middle (papers2/0451).
const farApart = 0.1

type pictureRow struct {
	extent reading.Extent
	gap    float64
}

// fullLine is the part of its column that pictures beside each other, or the table of a float, take when they fill it: they stand in the middle of
// a page that is wider, though a space or two are left at one side in print, or they are a little wider than the column (papers4/1026).
const fullLine = 0.9

// beyondLine is how far, in parts of the column, they may reach over its right edge (\includegraphics[width=1.1\columnwidth], papers4/1117).
const beyondLine = 0.12

func (r pictureRow) fills(columns []reading.Extent) bool {
	return !r.spread() && fillsColumn(r.extent, columns)
}

func fillsColumn(box reading.Extent, columns []reading.Extent) bool {
	return slices.ContainsFunc(columns, func(column reading.Extent) bool {
		width := column.Right - column.Left
		return box.Left >= column.Left-multiPictureRoom && box.Right <= column.Right+float64(beyondLine*width) && box.Right-box.Left >= fullLine*width
	})
}

func (r pictureRow) spread() bool { return r.gap > farApart*(r.extent.Right-r.extent.Left) }

// nearMiddle is how far the middle of a drawing may stand from that of its column, in parts of the column, when its box stands in the middle: the
// lines and labels of a picture environment can reach out of the box at one side (papers4/1095).
const nearMiddle = 0.08

// aboutTheMiddle is whether a float's one picture stands about the middle of a column with room at both sides.
func aboutTheMiddle(run printedRun, columns []reading.Extent) bool {
	boxes := run.absBoxes()
	if len(boxes) != 1 {
		return false
	}
	box := reading.Extent{Left: bigPoints(boxes[0][0]), Right: bigPoints(boxes[0][2])}
	return slices.ContainsFunc(columns, func(column reading.Extent) bool {
		room := float64(nearMiddle * (column.Right - column.Left))
		return box.Left > column.Left+room && box.Right < column.Right-room && math.Abs(middle(box)-middle(column)) <= room
	})
}

// centredRun is whether each row of a run of pictures is centred in a column.
func centredRun(run printedRun, columns []reading.Extent) bool {
	var rows []pictureRow
	bottom := int64(0)
	for _, box := range run.absBoxes() {
		extent := reading.Extent{Left: bigPoints(box[0]), Right: bigPoints(box[2])}
		if len(rows) > 0 && box[1] < bottom {
			last := &rows[len(rows)-1]
			last.gap = max(last.gap, extent.Left-last.extent.Right)
			last.extent = reading.Hull([]reading.Extent{last.extent, extent})
		} else {
			rows = append(rows, pictureRow{extent: extent})
		}
		bottom = max(bottom, box[3])
	}
	return len(rows) > 0 && !slices.ContainsFunc(rows, func(row pictureRow) bool {
		room := fullWidth
		if row.spread() {
			room = multiPictureRoom
		}
		return !row.fills(columns) && reading.Alignment([]reading.Extent{row.extent}, columns, room) != reading.Centred
	})
}

func recordParagraphPlaces(node *paperdoc.Node, images []*paperdoc.Span, runs []printedRun, document *paperdoc.Document, pageLabels map[int64]string, columns []reading.Extent) {
	firstBoxes, colWidth, ok := columnRelativeBoxes(runs[0], document, pageLabels, columns)
	if !ok {
		return
	}
	for _, run := range runs[1:] {
		boxes, width, matched := columnRelativeBoxes(run, document, pageLabels, columns)
		if !matched || !near(width, colWidth) || !samePlaces(boxes, firstBoxes) {
			return
		}
	}
	kind := "float"
	node.Semantics = &paperdoc.Semantics{
		Kind: &kind, WidthSP: &colWidth,
		Extra: map[string]any{paperdoc.PlacesKey: recordedPlaces(images, firstBoxes)},
	}
}

func columnRelativeBoxes(run printedRun, document *paperdoc.Document, pageLabels map[int64]string, columns []reading.Extent) ([][4]int64, int64, bool) {
	abs := run.absBoxes()
	if len(abs) == 0 {
		return nil, 0, false
	}
	col, found := containingColumn(abs, pictureColumns(run, document, pageLabels, columns))
	originX, colWidth := run.left, int64(0)
	if found {
		colLeft := geometry.BPToSP(col.Left)
		colWidth = geometry.BPToSP(col.Right - col.Left)
		if run.left >= colLeft-columnEdgeTolSP {
			originX = colLeft
		}
	} else if g := document.PageGeometry; g != nil {
		if g.ColumnWidthSP != nil && *g.ColumnWidthSP > 0 {
			colWidth = *g.ColumnWidthSP
		} else if g.TextWidthSP != nil && *g.TextWidthSP > 0 {
			colWidth = *g.TextWidthSP
		}
	}
	if colWidth <= 0 {
		return nil, 0, false
	}
	shifted := make([][4]int64, len(abs))
	for i, b := range abs {
		x, y := max(int64(0), b[0]-originX), max(int64(0), b[1]-run.top)
		shifted[i] = [4]int64{x, y, x + max(int64(0), b[2]-b[0]), y + max(int64(0), b[3]-b[1])}
	}
	return shifted, colWidth, true
}

func containingColumn(abs [][4]int64, columns []reading.Extent) (reading.Extent, bool) {
	left, right := abs[0][0], abs[0][2]
	for _, b := range abs[1:] {
		left, right = min(left, b[0]), max(right, b[2])
	}
	hull, best, found := reading.Extent{Left: bigPoints(left), Right: bigPoints(right)}, reading.Extent{}, false
	for _, col := range columns {
		if hull.Left >= col.Left-multiPictureRoom && hull.Right <= col.Right+multiPictureRoom && (!found || col.Right-col.Left < best.Right-best.Left) {
			best, found = col, true
		}
	}
	return best, found
}

func pictureColumns(run printedRun, document *paperdoc.Document, pageLabels map[int64]string, columns []reading.Extent) []reading.Extent {
	if _, found := containingColumn(run.absBoxes(), columns); found {
		return columns
	}
	if geo := columnsOfPage(run.pageNum, document.PageGeometry, pageLabels); len(geo) > 0 {
		return geo
	}
	return columns
}

func columnsOfPage(page int, g *paperdoc.PageGeometry, printed map[int64]string) []reading.Extent {
	if g == nil || g.TextWidthSP == nil || g.OddSideMarginSP == nil {
		return nil
	}
	tc, pageNum := &textColumns{geometry: g, printed: printed}, int64(max(page, 1))
	edge := texInch + *g.OddSideMarginSP
	if g.TwoSide != nil && *g.TwoSide && g.EvenSideMarginSP != nil && tc.even(pageNum) {
		edge = texInch + *g.EvenSideMarginSP
	}
	if g.HOffsetSP != nil {
		edge += *g.HOffsetSP
	}
	width, two := tc.shape(pageNum)
	full := reading.Extent{Left: bigPoints(edge), Right: bigPoints(edge + width)}
	if !two || g.ColumnSepSP == nil {
		return []reading.Extent{full}
	}
	step := (width + *g.ColumnSepSP) / 2
	colW := step - *g.ColumnSepSP
	return []reading.Extent{{Left: bigPoints(edge), Right: bigPoints(edge + colW)}, {Left: bigPoints(edge + step), Right: bigPoints(edge + step + colW)}, full}
}

func floatDescendants(document *paperdoc.Document) map[string]bool {
	inside := map[string]bool{}
	var mark func(string)
	mark = func(id string) {
		if node := document.Nodes[id]; node != nil && !inside[id] {
			inside[id] = true
			for _, child := range node.Children {
				mark(child)
			}
		}
	}
	for id, node := range document.Nodes {
		if node != nil && (node.Type == "figure_float" || node.Type == "table_float" || node.Type == "float_caption") {
			mark(id)
		}
	}
	return inside
}

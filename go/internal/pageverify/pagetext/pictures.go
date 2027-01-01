package pagetext

import (
	"cmp"
	"fmt"
	"math"
	"slices"
)

// The printed pictures are on the page, and two that follow each other stand as in print: side by side or one
// under the other (pictures.rb). A picture is known by the shape of its box and its place in the order, since the
// page draws it at its own size.

const (
	// A mark smaller than this in print (bp) or on the page (px) is no picture.
	smallPicture = 12.0
	// How far the logarithm of the ratio of the sides may differ: boxes are rounded.
	shapeDiffers = 0.12
	// A picture as small as a table's cell (\diagbox) is no drawing of its own: 60 bp in scaled points.
	cellSize = 60 * 65782.0
	// The least width of a picture on the page, in px for each printed bp.
	smallestShare = 0.4
	// A picture stands on the page in its printed size, four pixels for three points.
	bpPerPX = 0.75
	// How much higher or wider than its graphic, in bp, a picture with labels at its other sides may be: 134 and 132 bp in books/0006.
	labelSlack = 3.0
	// How far outside the paper, in bp, a picture may reach.
	offPaper = 20.0
)

// Drawings gives each page the boxes, in bp, of the graphics and the drawn pictures, whose lines are their own.
type Drawings map[int][][4]float64

func drawingsOf(page *recordPage) [][4]float64 {
	var boxes []box
	for _, own := range page.Pictures {
		if own[2]-own[0] > cellSize && own[3]-own[1] > cellSize {
			boxes = append(boxes, own)
		}
	}
	// TikZ moves the graphics of its nodes by transforms the records do not see: on a page with a drawing, the
	// drawing alone has a sure place.
	if len(boxes) == 0 {
		boxes = page.Images
	}
	found := make([][4]float64, 0, len(boxes))
	width, height := page.Width/spPerBP, page.Height/spPerBP
	for _, own := range inBP(boxes) {
		// The box of a graphic of which the source shows a part (bb=) is that of the whole: it has no sure shape or place.
		if width > 0 && (own[0] < -offPaper || own[1] < -offPaper || own[2] > width+offPaper || own[3] > height+offPaper) {
			continue
		}
		found = append(found, own)
	}
	return found
}

type picture struct {
	page                     int
	left, top, right, bottom float64
	float                    string // the figure a picture of the page stands in
}

// ShownPicture is a picture of the page (drawn_text.js).
type ShownPicture struct {
	Left   float64 `json:"left"`
	Top    float64 `json:"top"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
	Float  string  `json:"float"`
}

func (p picture) large() bool {
	return p.right-p.left > smallPicture && p.bottom-p.top > smallPicture
}

// with is the box around both pictures, the other alone when this is none.
func (p picture) with(other picture) picture {
	if p == (picture{}) {
		return other
	}
	return picture{p.page, min(p.left, other.left), min(p.top, other.top), max(p.right, other.right), max(p.bottom, other.bottom), ""}
}

func (p picture) spot() *Spot { return &Spot{p.page, p.left, p.top, p.right, p.bottom} }

func inside(one, other picture) bool {
	return one.left >= other.left-1 && one.right <= other.right+1 && one.top >= other.top-1 && one.bottom <= other.bottom+1
}

// printedPictures are the large graphics in the order of the pages; a drawing made of graphics one inside another
// is one picture.
func printedPictures(drawings Drawings) []picture {
	var pages []int
	for page := range drawings {
		pages = append(pages, page)
	}
	slices.Sort(pages)
	var found []picture
	for _, page := range pages {
		var kept []picture
		for _, own := range drawings[page] {
			one := picture{page, own[0], own[1], own[2], own[3], ""}
			if !one.large() || slices.ContainsFunc(kept, func(other picture) bool { return inside(one, other) }) {
				continue
			}
			kept = append(slices.DeleteFunc(kept, func(other picture) bool { return inside(other, one) }), one)
		}
		found = append(found, kept...)
	}
	return found
}

// sameShape tells that a picture of the page may be the printed one: its sides have the same ratio, and it is not the small mark at the end
// of a proof, as square as the figure (books/0004). The page draws a picture larger than print, one pixel or more for each bp.
func sameShape(printed, shown picture) bool {
	shape := func(p picture) float64 { return math.Log((p.right - p.left) / (p.bottom - p.top)) }
	return math.Abs(shape(printed)-shape(shown)) < shapeDiffers && shown.right-shown.left > smallestShare*(printed.right-printed.left)
}

// matching is the longest matching of the two sequences in order, as pairs of printed and shown.
func matching(printed, shown []picture) [][2]int {
	table := make([][]int, len(printed)+1)
	for row := range table {
		table[row] = make([]int, len(shown)+1)
	}
	for row := range slices.Backward(printed) {
		for column := len(shown) - 1; column >= 0; column-- {
			table[row][column] = max(table[row+1][column], table[row][column+1])
			if sameShape(printed[row], shown[column]) {
				table[row][column] = table[row+1][column+1] + 1
			}
		}
	}
	var found [][2]int
	row, column := 0, 0
	for row < len(printed) && column < len(shown) {
		switch {
		case sameShape(printed[row], shown[column]) && table[row][column] == table[row+1][column+1]+1:
			found = append(found, [2]int{row, column})
			row, column = row+1, column+1
		case table[row+1][column] >= table[row][column+1]:
			row++
		default:
			column++
		}
	}
	return found
}

// withLabels adds the pairs of a graphic with labels around it (the pdf_t of xfig, books/0006): print knows the box of the graphic, the page
// shows the picture whole, as high as the graphic or as wide and longer on the other side. Both are the only ones left between two pairs.
func withLabels(printed, shown []picture, pairs [][2]int) [][2]int {
	ends := append(slices.Clone(pairs), [2]int{len(printed), len(shown)})
	var found [][2]int
	row, column := 0, 0
	for _, next := range ends {
		if next[0] == row+1 && next[1] == column+1 && labelled(printed[row], shown[column]) {
			found = append(found, [2]int{row, column})
		}
		if next[0] < len(printed) {
			found = append(found, next)
		}
		row, column = next[0]+1, next[1]+1
	}
	return found
}

func labelled(graphic, whole picture) bool {
	across := float64((whole.right-whole.left)*bpPerPX) - (graphic.right - graphic.left)
	down := float64((whole.bottom-whole.top)*bpPerPX) - (graphic.bottom - graphic.top)
	return min(across, down) > -labelSlack && min(across, down) < labelSlack
}

// sideBySide tells it by the centres: a picture trimmed or clipped has a box that laps over its neighbour.
func sideBySide(one, other picture) bool {
	shared := min(one.bottom, other.bottom) - max(one.top, other.top)
	apart := math.Abs((one.left+one.right)-(other.left+other.right)) / 2
	return shared > min(one.bottom-one.top, other.bottom-other.top)/2 && apart > min(one.right-one.left, other.right-other.left)/2
}

// pictureFindings: words are the printed words, by which a page set in two columns is known.
func pictureFindings(drawings Drawings, onPage []ShownPicture, words []PrintedWord) []finding {
	printed := printedPictures(drawings)
	var shown []picture
	for _, own := range onPage {
		one := picture{0, own.Left, own.Top, own.Left + own.Width, own.Top + own.Height, own.Float}
		if one.large() {
			shown = append(shown, one)
		}
	}
	pairs := withLabels(printed, shown, matching(printed, shown))
	kept := map[int]bool{}
	for _, pair := range pairs {
		kept[pair[0]] = true
	}
	var found []finding
	for at, one := range printed {
		if !kept[at] {
			found = append(found, finding{kind: "picture", text: fmt.Sprintf("a picture of %.0f by %.0f bp is not on the page in its turn",
				one.right-one.left, one.bottom-one.top), page: one.page, printed: one.spot()})
		}
	}
	return append(found, rowFindings(printed, shown, pairs, newColumns(words))...)
}

// ofTwoFigures is whether two pictures of the page belong to figures with captions of their own: TeX sets such figures beside each other at
// the foot of two columns (papers4/1117) or as minipages, the page one under the other.
func ofTwoFigures(one, other picture) bool {
	return one.float != "" && other.float != "" && one.float != other.float
}

// rowFindings gives one finding for each printed page whose pictures stand otherwise.
func rowFindings(printed, shown []picture, pairs [][2]int, set columns) []finding {
	wrong, parted := map[int]int{}, map[int]int{}
	inPrint, onPage := map[int]picture{}, map[int]picture{}
	for index := 0; index+1 < len(pairs); index++ {
		first, second := printed[pairs[index][0]], printed[pairs[index+1][0]]
		beside := sideBySide(first, second)
		if beside && ofTwoFigures(shown[pairs[index][1]], shown[pairs[index+1][1]]) {
			continue
		}
		if first.page != second.page || set.apart(first, second) || beside == sideBySide(shown[pairs[index][1]], shown[pairs[index+1][1]]) {
			continue
		}
		for place, side := range map[int]map[int]picture{0: inPrint, 1: onPage} {
			of := [2][]picture{printed, shown}[place]
			side[first.page] = side[first.page].with(of[pairs[index][place]]).with(of[pairs[index+1][place]])
		}
		wrong[first.page]++
		if beside {
			parted[first.page]++
		}
	}
	var found []finding
	for page, count := range wrong {
		found = append(found, finding{kind: "picture", text: fmt.Sprintf("pictures of page %d: %d pairs side by side in print stand otherwise "+
			"on the page, %d stand side by side that print does not", page, parted[page], count-parted[page]), page: page, printed: inPrint[page].spot(), shown: onPage[page].spot()})
	}
	slices.SortFunc(found, func(a, b finding) int { return cmp.Compare(a.page, b.page) })
	return found
}

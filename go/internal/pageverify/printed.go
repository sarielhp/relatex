package pageverify

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"slices"
	"strconv"
)

// The printed side of the comparison (printed.rb): each formula with the glyphs the glyph records give to it,
// in the order in which TeX shipped them, the lines the ordinary PDF draws in it and the numbers printed
// beside it. Places are in bp from the top left of the page; a formula printed turned is read as if it stood
// upright.

// PrintedGlyph is one printed glyph of a formula; Place is its place among the page's glyphs.
type PrintedGlyph struct {
	Text, Font                           string
	Size, Left, Right, Top, Bottom, Line float64
	Page, Place                          int
	// Drawn: a drawing stands before it.
	Drawn bool
	// Squeezed is how its line shows that TeX shrank its spaces.
	Squeezed squeeze
}

// PrintedNumber is a number printed in brackets beside a formula.
type PrintedNumber struct {
	Text string
	Line float64
}

// PrintedFormula is what is printed of one formula; the Row of a line is its page.
type PrintedFormula struct {
	Glyphs  []PrintedGlyph
	Lines   []Line
	Numbers []PrintedNumber
	// Picture: signs of the formula follow a picture, which may be a part of it.
	Picture bool
}

const (
	spPerBP = 65781.76
	// How far beside or above the signs of a formula a line of it may be: the padding of a frame.
	framePadding = 5.0
	closeLine    = 2.0
	// longerLine is how much longer than the formula a line of it may be: a longer one is the table's or the text's.
	longerLine = 10.0
	// higherLine is how much higher: a higher one is a picture's.
	higherLine = 25.0
	// The next line of a paragraph starts below and to the left.
	paragraphNext = 9.0
	paragraphBack = 60.0
)

// glyphPage is one page of the glyph records.
type glyphPage struct {
	Page  int `json:"page"`
	Fonts map[string]struct {
		Name string  `json:"name"`
		Size float64 `json:"size"`
	} `json:"fonts"`
	Metrics  map[string][3]float64 `json:"metrics"`
	Matrices matrices              `json:"matrices"`
	// Images are the boxes of the graphics, in scaled points.
	Images [][4]float64 `json:"images"`
	// Drawings are those of the pictures without a letter; the fifth and the sixth number tell the images before one and before its end.
	Drawings [][6]float64 `json:"drawings"`
	Glyphs   glyphColumns `json:"glyphs"`
}

// glyphColumns are the glyphs of a page, a list for each thing known of them; a place is told from the one before.
type glyphColumns struct {
	Text    []string `json:"text"`
	Font    []int    `json:"font"`
	Char    []int    `json:"char"`
	DX      []int64  `json:"dx"`
	DY      []int64  `json:"dy"`
	Formula []int    `json:"formula"`
	Picture []int    `json:"picture"`
}

// matrices are the matrices of the turned or scaled glyphs, by their place counted from 1. An empty one may
// be written as a list.
type matrices map[string][4]float64

// UnmarshalJSON reads an object, or an empty list.
func (m *matrices) UnmarshalJSON(data []byte) error {
	if len(data) > 0 && data[0] == '[' {
		return nil
	}
	return json.Unmarshal(data, (*map[string][4]float64)(m))
}

// glyph is a glyph of a page with what decides to which formula and line it belongs.
type glyph struct {
	PrintedGlyph
	formula int
	// matrix is set when the glyph is printed turned or mirrored.
	matrix *[4]float64
}

// ReadPrint reads the glyph records (one JSON object for each page) and gives each formula its glyphs, the
// thin rules of the ordinary PDF that are its, and the numbers printed beside it, by the formula's number. again are the pages
// and numbers of formulas a page break prints once more (pagetext.PageBreaks).
func ReadPrint(records io.Reader, rules []PageRule, again map[[2]int]bool) (map[int]*PrintedFormula, error) {
	byPage := map[int][]PageRule{}
	for _, rule := range rules {
		byPage[rule.Page] = append(byPage[rule.Page], rule)
	}
	found := map[int]*PrintedFormula{}
	var rows []printedRow
	decoder := json.NewDecoder(records)
	for {
		var page glyphPage
		err := decoder.Decode(&page)
		if errors.Is(err, io.EOF) {
			markSqueezed(found, rows)
			return found, nil
		}
		if err != nil {
			return nil, fmt.Errorf("read the glyph records: %w", err)
		}
		glyphs, err := glyphsOf(page)
		if err != nil {
			return nil, err
		}
		rows = append(rows, linesOfPrint(glyphs)...)
		afterDrawings(glyphs, page.Drawings)
		glyphs = slices.DeleteFunc(glyphs, func(one glyph) bool { return again[[2]int{page.Page, one.formula}] })
		readPage(found, glyphs, outsideGraphics(byPage[page.Page], page.graphics(glyphs)))
		for _, number := range pictured(page.Glyphs.Picture, page.Glyphs.Formula) {
			if own := found[number]; own != nil {
				own.Picture = true
			}
		}
	}
}

// formulaGlyphs are the glyphs of each formula of a page, the formulas in the order they appear.
type formulaGlyphs struct {
	order []int
	own   map[int][]glyph
}

func readPage(found map[int]*PrintedFormula, glyphs []glyph, rules []PageRule) {
	var loose []glyph
	formulas := formulaGlyphs{own: map[int][]glyph{}}
	for _, one := range glyphs {
		if one.formula == 0 {
			loose = append(loose, one)
			continue
		}
		if _, ok := formulas.own[one.formula]; !ok {
			formulas.order = append(formulas.order, one.formula)
		}
		formulas.own[one.formula] = append(formulas.own[one.formula], one)
	}
	for _, number := range formulas.order {
		entry := found[number]
		if entry == nil {
			entry = &PrintedFormula{}
			found[number] = entry
		}
		for _, one := range upright(formulas.own[number]) {
			entry.Glyphs = append(entry.Glyphs, one.PrintedGlyph)
		}
	}
	for _, own := range owned(formulas, rules, loose) {
		found[own.number].Lines = append(found[own.number].Lines, Line{own.rule.Left, own.rule.Top, own.rule.Right, own.rule.Bottom, own.rule.Page})
	}
	besideNumbers(found, formulas, numbersOf(loose))
}

// pictured are the formulas that go on after a picture, which may be a part of them: a diagram and the comma
// after it.
func pictured(pictures, formulas []int) []int {
	var found []int
	for index := 1; index < min(len(formulas), len(pictures)); index++ {
		if pictures[index] == 0 && pictures[index-1] > 0 {
			found = append(found, formulas[index])
		}
	}
	return found
}

// glyphsOf are the glyphs of a page but for those in a picture.
func glyphsOf(page glyphPage) ([]glyph, error) {
	columns := page.Glyphs
	count := len(columns.Text)
	if len(columns.Font) != count || len(columns.Char) != count || len(columns.DX) != count || len(columns.DY) != count || len(columns.Formula) != count {
		return nil, fmt.Errorf("the glyph records of page %d have columns of different lengths", page.Page)
	}
	var found []glyph
	var x, y int64
	for index, text := range columns.Text {
		x += columns.DX[index]
		y += columns.DY[index]
		if index < len(columns.Picture) && columns.Picture[index] > 0 {
			continue
		}
		font, ok := page.Fonts[strconv.Itoa(columns.Font[index])]
		box, known := page.Metrics[strconv.Itoa(columns.Font[index])+":"+strconv.Itoa(columns.Char[index])]
		if !ok || !known {
			return nil, fmt.Errorf("page %d names no font or metrics for glyph %d", page.Page, index+1)
		}
		width, height, depth := box[0]/spPerBP, box[1]/spPerBP, box[2]/spPerBP
		left, line := float64(x)/spPerBP, float64(y)/spPerBP
		across, down, matrix := scale(page.Matrices, index+1)
		left -= float64(movedRight(font.Name, columns.Char[index]) * font.Size / spPerBP * across)
		sign := painted(text, font.Name, columns.Char[index])
		if matrix != nil && *matrix == mirrorMatrix {
			sign, left, matrix = mirrored(sign), left-width, nil
		}
		own := glyph{
			PrintedGlyph: PrintedGlyph{Text: sign, Font: font.Name, Size: font.Size / spPerBP * down, Left: left, Right: left + float64(width*across),
				Top: line - float64(height*down), Bottom: line + float64(depth*down), Line: line, Page: page.Page, Place: index},
			formula: columns.Formula[index], matrix: matrix,
		}
		if matrix != nil && page.Matrices.turnedAlone(index+1, columns) {
			if sign, other := turned(own.Text, *matrix); other {
				own = own.asTurned(sign)
			}
		}
		found = append(found, own)
	}
	return found, nil
}

// The places of \phi and \varphi in TeX's math italic fonts.
const (
	straightPhi = 30
	roundPhi    = 39
)

// phi names the two forms of the letter by their place in the font: some fonts (mathptmx, fourier, mlmodern) name the
// straight one as Adobe did, by the character Unicode has for the round one.
func phi(text string, place int) string {
	switch {
	case text != "φ" && text != "ϕ":
		return text
	case place == straightPhi:
		return "ϕ"
	case place == roundPhi:
		return "φ"
	}
	return text
}

// The fonts of mathdesign name some glyphs by other characters than they paint.
var (
	designLetters = regexp.MustCompile(`^md\w+7m$`)
	designSigns   = regexp.MustCompile(`^md\w+7y$`)
	designLarge   = regexp.MustCompile(`^md\w+7v$`)
	// circleFont has whole circles and disks beside the quarters of a drawing (tex/relatex-glyphs.lua, whole_circle).
	circleFont = regexp.MustCompile(`^lcirclew?10`)
	largeFont  = regexp.MustCompile(`^yhcmex`)
)

// painted is what a glyph shows, for those whose font names them otherwise. The names of mathdesign's large signs say nothing.
func painted(text, font string, place int) string {
	switch {
	case designLetters.MatchString(font) && place == 15:
		return "ϵ"
	case designLetters.MatchString(font) && place == 34:
		return "ε"
	case designSigns.MatchString(font) && place == 59:
		return "∅"
	case circleFont.MatchString(font) && place >= 96 && place <= 111:
		return "○"
	case circleFont.MatchString(font) && place >= 112 && place <= 127:
		return "●"
	case designLarge.MatchString(font) && unnamedLarge(text):
		return "\uFFFD"
	case largeFont.MatchString(font) && place >= 128:
		return largeSign(text, place)
	}
	return phi(text, place)
}

// largeSign is what the font of yhmath shows at the places from 128 on, sizes that Computer Modern lacks. It has no names for them and the PDF gives
// the letters Mac Roman has there: a closing parenthesis is é (papers2/0344). The places are the chains of sizes in yhcmex10.tfm.
func largeSign(text string, place int) string {
	for _, chain := range []struct {
		last int
		sign string
	}{{0x89, "("}, {0x93, ")"}, {0x96, "["}, {0x99, "]"}, {0x9c, "⌊"}, {0x9f, "⌋"}, {0xa2, "⌈"}, {0xa5, "⌉"}, {0xa8, "{"}, {0xab, "}"}, {0xb5, "⟨"}, {0xbf, "⟩"},
		{0xc3, "/"}, {0xc7, "\\"}, {0xd1, "√"}} {
		if place <= chain.last {
			return chain.sign
		}
	}
	return text // the wide accents
}

// unnamedLarge is a character of the upper half of Latin-1, which no large sign is.
func unnamedLarge(text string) bool {
	return len([]rune(text)) == 1 && text >= "\u00a1" && text <= "\u00ff"
}

// scale is how much wider and how much higher a glyph is printed than its font has it, and its matrix when it
// is turned too.
func scale(all matrices, place int) (across, down float64, turned *[4]float64) {
	matrix, ok := all[strconv.Itoa(place)]
	if !ok {
		return 1, 1, nil
	}
	if math.Abs(matrix[1])+math.Abs(matrix[2]) > 1e-9 || matrix[0] <= 0 || matrix[3] <= 0 {
		return 1, 1, &matrix
	}
	return matrix[0], matrix[3], nil
}

// upright is the glyphs of a formula as they stand when the page is turned so that it can be read.
func upright(glyphs []glyph) []glyph {
	matrix := glyphs[0].matrix
	if matrix == nil || slices.ContainsFunc(glyphs, func(one glyph) bool { return one.matrix == nil || *one.matrix != *matrix }) {
		return glyphs
	}
	a, b, c, d := matrix[0], matrix[1], matrix[2], matrix[3]
	area := float64(a*d) - float64(b*c)
	if math.Abs(area) < 1e-9 {
		return glyphs
	}
	found := slices.Clone(glyphs)
	for index := range found {
		own := &found[index]
		across := (float64(d*own.Left) + float64(c*own.Line)) / area
		down := (float64(b*own.Left) + float64(a*own.Line)) / area
		own.Left, own.Right = across, across+(own.Right-own.Left)
		own.Top, own.Bottom, own.Line = down-(own.Line-own.Top), down+(own.Bottom-own.Line), down
	}
	return found
}

// graphics are the boxes of all pictures of the page.
func (p glyphPage) graphics(glyphs []glyph) [][4]float64 {
	boxes := slices.Clone(p.Images)
	for _, drawing := range p.Drawings {
		if box := [4]float64(drawing[:4]); !setsText(glyphs, box) {
			boxes = append(boxes, box)
		}
	}
	return boxes
}

// setsText is whether a glyph stands in a box: a drawing is then the ground of a formula, whose lines are its own.
func setsText(glyphs []glyph, box [4]float64) bool {
	return slices.ContainsFunc(glyphs, func(own glyph) bool {
		across, down := (own.Left+own.Right)/2*spPerBP, (own.Top+own.Bottom)/2*spPerBP
		return across > box[0] && across < box[2] && down > box[1] && down < box[3]
	})
}

// afterDrawings marks the first glyph behind each drawing without a letter, on its height, when the drawing stands between it and the glyph
// before it on its line: no arrow goes on across a drawing (papers3/0786).
func afterDrawings(glyphs []glyph, drawings [][6]float64) {
	for _, box := range drawings {
		left, top, right, bottom := box[0]/spPerBP, box[1]/spPerBP, box[2]/spPerBP, box[3]/spPerBP
		next := nearestGlyph(glyphs, func(one glyph) bool { return one.Left >= right-1 && one.Top <= bottom && one.Bottom >= top }, func(one glyph) float64 { return one.Left })
		if next < 0 {
			continue
		}
		before := nearestGlyph(glyphs, func(one glyph) bool { return one.Line == glyphs[next].Line && one.Left < glyphs[next].Left }, func(one glyph) float64 { return -one.Left })
		glyphs[next].Drawn = glyphs[next].Drawn || before >= 0 && glyphs[before].Right <= left+1
	}
}

// nearestGlyph is the place of the glyph with the least measure among those that fit, or -1.
func nearestGlyph(glyphs []glyph, fits func(glyph) bool, measure func(glyph) float64) int {
	found := -1
	for index, one := range glyphs {
		if fits(one) && (found < 0 || measure(one) < measure(glyphs[found])) {
			found = index
		}
	}
	return found
}

package pagetext

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The printed words of the ordinary PDF (printed_text.rb): MuPDF's structured text, in the order in which TeX
// shipped them, without what the page leaves out on purpose. The glyph records of the build only say what a
// glyph at a place belongs to: a formula (compared by the formulas' own comparison), a picture TeX drew, or page
// furniture.

const (
	spPerBP = 65781.76
	// A glyph's place in the records and in MuPDF's text differ by rounding only.
	grid        = 0.5
	hyphenAdded = 2
	expansion   = 0.4
	// nextLine is how far apart two lines of a paragraph are at most, in the size of their letters.
	nextLine = 1.5
	// A sign of an included figure may stand a little out of the box TeX gave the figure.
	overhang    = 2.0
	brokenAdded = "added"
	brokenOwn   = "own"
)

type kind int

const (
	inText kind = iota
	inFormula
	inPicture
	inFurniture
	// inPageBreak: a copy of a long table's head or foot at a page break (pagebreaks.go), furniture too.
	inPageBreak
)

func (k kind) ofPage() bool { return k == inFurniture || k == inPageBreak }

var (
	// The math fonts' tables write a selector after a sign that is one of the sizes or pieces of a delimiter.
	sizeVariant = regexp.MustCompile(`^[\x{fe00}-\x{fe0f}]$`)
	charLine    = regexp.MustCompile(`<char c="([^"]*)" quad="(?:(\S+) \S+ (\S+) [^"]*)?" x="([^"]+)" y="([^"]+)"`)
	fontLine    = regexp.MustCompile(`<font name="([^"]*)" size="([^"]+)"`)
	pageLine    = regexp.MustCompile(`<page id="page(\d+)"`)
	subset      = regexp.MustCompile(`^[A-Z]{6}\+`)
	hyphenated  = regexp.MustCompile(`\p{L}[-\x{2010}\x{ad}]$`)
	capitalDash = regexp.MustCompile(`\p{Lu}-$`)
	capitalEnd  = regexp.MustCompile(`\p{Lu}$`)
	anyLetter   = regexp.MustCompile(`^\p{L}`)
	capital     = regexp.MustCompile(`^\p{Lu}`)
	small       = regexp.MustCompile(`^\p{Ll}`)
)

// PrintedWord is a printed word: its characters, the page, the place of its first glyph, its font and size.
// Broken is set when the word ended its line with a hyphen, brokenAdded by TeX there or brokenOwn. Decoration:
// the output routine set it in the head or foot.
type PrintedWord struct {
	Text string  `json:"text"`
	Page int     `json:"page"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	// Right is where the last character begins.
	Right      float64 `json:"right"`
	Font       string  `json:"font"`
	Points     float64 `json:"points"`
	Broken     string  `json:"broken"`
	Decoration bool    `json:"decoration"`
	// again: a page break of a long table set it once more.
	again bool
	// Line is the place of its line among the printed ones, counted from 1, Ends that of the line a broken word ends on; 0 when not known.
	Line, Ends int `json:"-"`
}

// Furniture is a glyph owner and slot of a page that the output routine set in the head or foot.
type Furniture struct {
	Page, Owner, Slot int
}

// ReadFurniture reads from the records of the build what the output routine set in the head and foot.
func ReadFurniture(records io.Reader) (map[Furniture]bool, error) {
	found := map[Furniture]bool{}
	lines := bufio.NewReader(records)
	for {
		line, err := lines.ReadString('\n')
		if strings.Contains(line, "excluded_page_decoration") {
			addFurniture(found, line)
		}
		if errors.Is(err, io.EOF) {
			return found, nil
		}
		if err != nil {
			return nil, fmt.Errorf("read the records of the build: %w", err)
		}
	}
}

func addFurniture(found map[Furniture]bool, line string) {
	var row struct {
		Code  string `json:"code"`
		Page  int    `json:"page"`
		Owner *int   `json:"owner"`
		Slot  int    `json:"slot"`
	}
	if json.Unmarshal([]byte(line), &row) == nil && row.Code == "excluded_page_decoration" && row.Owner != nil {
		found[Furniture{row.Page, *row.Owner, row.Slot}] = true
	}
}

type box [4]float64

// told marks a record that may not be the glyph's own.
type told int

const (
	// toldStray: a sign of mathematics over a letter may be a record made elsewhere.
	toldStray told = iota + 1
	// toldSign: a sign with no record that the page's formulas have; it says nothing of the characters after it.
	toldSign
)

type recorded struct {
	kind  kind
	added bool
	// char is the printed character of the record.
	char string
	// told is how the record was found, when it is not simply that of the place.
	told told
}

// Places is what the records say about the glyph at a place.
type Places struct {
	at              map[int]map[[2]int][]recorded
	figures, leader map[int][]box
	drawings        Drawings
	// graphics are the boxes of every graphic and drawn picture, whose lines are their own.
	graphics     Drawings
	formulaSigns map[int]map[string]bool
	// signs of formulas and of pictures that ReadWords took for no word.
	leftOut [2]int
	// over are the glyphs of each page beyond the right edge of the paper (overedge.go).
	over map[int][]edgeGlyph
	// fit counts the printed letters of each page, and those the records have at their place.
	fit map[int][2]int
	// lines are the printed lines (printedrows.go).
	lines []PrintedLine
}

type recordPage struct {
	Page    int     `json:"page"`
	Width   float64 `json:"width"`
	Height  float64 `json:"height"`
	Images  []box   `json:"images"`
	Rasters []box   `json:"rasters"`
	Leaders []box   `json:"leaders"`
	// Pictures are the boxes of the pictures TeX drew.
	Pictures []box                 `json:"pictures"`
	Metrics  map[string][3]float64 `json:"metrics"`
	Glyphs   struct {
		Text    []json.RawMessage `json:"text"`
		Font    []int             `json:"font"`
		Char    []int             `json:"char"`
		DX      []float64         `json:"dx"`
		DY      []float64         `json:"dy"`
		Formula []int             `json:"formula"`
		Picture []int             `json:"picture"`
		Owner   []int             `json:"owner"`
		Slot    []int             `json:"slot"`
		Flags   []int             `json:"flags"`
	} `json:"glyphs"`
}

// ReadPlaces reads the glyph records; breaks are the glyphs page breaks set again, formulas the numbers of those the page shows as formulas.
func ReadPlaces(records io.Reader, furniture, breaks map[Furniture]bool, formulas map[int]bool) (*Places, error) {
	places := &Places{map[int]map[[2]int][]recorded{}, map[int][]box{}, map[int][]box{}, Drawings{}, Drawings{}, map[int]map[string]bool{}, [2]int{}, map[int][]edgeGlyph{}, map[int][2]int{}, nil}
	decoder := json.NewDecoder(records)
	for {
		var page recordPage
		err := decoder.Decode(&page)
		if errors.Is(err, io.EOF) {
			return places, nil
		}
		if err != nil {
			return nil, fmt.Errorf("read the glyph records: %w", err)
		}
		// Every graphic's box, a picture's that TeX drew too: a sign there that no record knows is the graphic's.
		drawn := slices.DeleteFunc(slices.Clone(page.Images), func(own box) bool { return slices.Contains(page.Rasters, own) })
		places.figures[page.Page], places.leader[page.Page] = inBP(drawn), inBP(page.Leaders)
		places.at[page.Page] = page.places(furniture, breaks, formulas)
		places.drawings[page.Page] = drawingsOf(&page)
		places.over[page.Page] = page.overEdge()
		for _, own := range inBP(slices.Concat(page.Images, page.Pictures)) {
			if own[2]-own[0] > smallPicture && own[3]-own[1] > smallPicture {
				places.graphics[page.Page] = append(places.graphics[page.Page], own)
			}
		}
	}
}

func inBP(boxes []box) []box {
	found := make([]box, len(boxes))
	for index, own := range boxes {
		for side := range own {
			found[index][side] = own[side] / spPerBP
		}
	}
	return found
}

func value(column []int, index int) int {
	if index < len(column) {
		return column[index]
	}
	return 0
}

func cell(across, down float64) [2]int {
	return [2]int{int(math.Round(across / grid)), int(math.Round(down / grid))}
}

func (p *recordPage) places(furniture, breaks map[Furniture]bool, formulas map[int]bool) map[[2]int][]recorded {
	columns := p.Glyphs
	found := map[[2]int][]recorded{}
	across, down, before := 0.0, 0.0, inText
	for index := range min(len(columns.Text), len(columns.DX), len(columns.DY)) {
		across, down = across+columns.DX[index], down+columns.DY[index]
		own := recorded{added: value(columns.Flags, index)&hyphenAdded != 0, char: character(columns.Text[index])}
		switch {
		case formulas[value(columns.Formula, index)]:
			own.kind = inFormula
		case value(columns.Picture, index) > 0:
			own.kind = inPicture
		case furniture[Furniture{p.Page, value(columns.Owner, index), value(columns.Slot, index)}]:
			own.kind = inFurniture
		case breaks[Furniture{p.Page, value(columns.Owner, index), value(columns.Slot, index)}]:
			own.kind = inPageBreak
		case own.added && before.ofPage() && value(columns.Owner, index) == 0:
			// The hyphen TeX adds at the end of a line has no owner (papers/1174: "Interna-tional" in the licence line).
			own.kind = before
		}
		before = own.kind
		at := cell(across/spPerBP, down/spPerBP)
		found[at] = append(found[at], own)
	}
	return found
}

// character is the printed character of a record, written as text or as its code.
func character(text json.RawMessage) string {
	var code rune
	if json.Unmarshal(text, &code) == nil {
		return string(code)
	}
	var found string
	_ = json.Unmarshal(text, &found)
	return found
}

// chosen: two records may name one place (a formula of a table's cell, recorded where the cell was measured,
// over a letter of another cell): the one of the printed character speaks, else the last. A sign of mathematics
// over a letter may be a record made elsewhere: it is told as stray.
func chosen(found []recorded, char string) recorded {
	for _, own := range slices.Backward(found) {
		if own.char == char {
			return own
		}
	}
	last := found[len(found)-1]
	if len(char) == 1 && anyASCIILetter(char[0]) && mathSign(last.char) {
		last.told = toldStray
	}
	return last
}

func anyASCIILetter(char byte) bool { return (char|0x20) >= 'a' && (char|0x20) <= 'z' }

// find is what was recorded at a place; false when no glyph was.
func (p *Places) find(page int, across, down float64, char string) (recorded, bool) {
	own, ok := p.beside(page, across, down, char)
	// The dots of leaders may be recorded as text too. A letter with a record of its own is no leader's: the box of an arrow
	// that TeX stretched reaches up to the line of text above it.
	if holds(p.leader[page], across, down, grid) && !(ok && own.char == char && anyLetter.MatchString(char)) {
		return recorded{kind: inPicture}, true
	}
	if ok {
		return own, true
	}
	return p.elsewhere(page, across, down, char)
}

// beside is the record at a place, or in the cells around it.
func (p *Places) beside(page int, across, down float64, char string) (recorded, bool) {
	at := cell(across, down)
	for _, right := range []int{0, -1, 1} {
		for _, below := range []int{0, -1, 1} {
			if found, ok := p.at[page][[2]int{at[0] + right, at[1] + below}]; ok {
				return chosen(found, char), true
			}
		}
	}
	return recorded{}, false
}

// elsewhere is for a glyph with no record at its place: a graphic's sign, or a sign of mathematics that the
// page's formulas have, whose record was made where its cell was measured.
func (p *Places) elsewhere(page int, across, down float64, char string) (recorded, bool) {
	if holds(p.figures[page], across, down, overhang) || holds(p.leader[page], across, down, overhang) {
		return recorded{kind: inPicture}, true
	}
	if mathSign(char) && p.signs(page)[char] {
		return recorded{kind: inFormula, told: toldSign}, true
	}
	return recorded{}, false
}

// holds is whether a place is in one of the boxes, or at most reach beside it.
func holds(boxes []box, across, down, reach float64) bool {
	return slices.ContainsFunc(boxes, func(own box) bool {
		return across >= own[0]-reach && across <= own[2]+reach && down >= own[1]-reach && down <= own[3]+reach
	})
}

// signs are the signs of mathematics that the formulas of a page have.
func (p *Places) signs(page int) map[string]bool {
	if found, ok := p.formulaSigns[page]; ok {
		return found
	}
	found := map[string]bool{}
	for _, records := range p.at[page] {
		for _, own := range records {
			if own.kind == inFormula && mathSign(own.char) {
				found[own.char] = true
			}
		}
	}
	p.formulaSigns[page] = found
	return found
}

// mathSign is a sign of mathematics that text does not have.
func mathSign(char string) bool {
	own, size := utf8.DecodeRuneInString(char)
	return size > 0 && size == len(char) && unicode.Is(unicode.Sm, own) && !strings.ContainsRune("+<=>|~", own)
}

// count notes whether the records have a printed letter where it is; those of a graphic have none.
func (p *Places) count(page int, char string, own recorded) {
	if len(char) != 1 || !anyASCIILetter(char[0]) || own.kind == inPicture {
		return
	}
	if p.fit == nil {
		p.fit = map[int][2]int{}
	}
	seen := p.fit[page]
	seen[0]++
	if own.char == char {
		seen[1]++
	}
	p.fit[page] = seen
}

// Unlike are the pages of which the records are those of another layout: TeX set the PDF once more with other
// lines on them. Nothing is known of the words there.
func (p *Places) Unlike() map[int]bool {
	found := map[int]bool{}
	for page, seen := range p.fit {
		if seen[0] >= fewLetters && float64(seen[1]) < float64(recordsFit*float64(seen[0])) {
			found[page] = true
		}
	}
	return found
}

const (
	// fewLetters say nothing of a page's layout; recordsFit is the share of its letters that the records have.
	fewLetters = 100
	recordsFit = 0.5
)

// LeftOut counts the printed signs that are no word here, by why.
func (p *Places) LeftOut() map[string]int {
	return map[string]int{"signs of formulas, compared as formulas": p.leftOut[0], "signs in pictures": p.leftOut[1]}
}

// Drawings are the boxes of the graphics of each page.
func (p *Places) Drawings() Drawings { return p.drawings }

// Graphics are the boxes of all graphics of each page, those beside a drawn picture too.
func (p *Places) Graphics() Drawings { return p.graphics }

// waiting is a word broken at a line end, by the font of its last letter. In small capitals the hyphen has the size of the
// capitals (dash), as the first letter of the next line has. hand is the font of the hyphen when another letter of the word has it too: the last one
// may be a ligature that a font of its own prints ("Schiff-" with the ff of txfonts, papers4/1063).
type waiting struct {
	font   string
	points float64
	dash   float64
	hand   string
	// own is the font of a hyphen that the author wrote, and page and below its place: the word may go on in that font on the next line
	// ("DA-|ports" with DA in a font of mathematics, papers4/1086).
	own   string
	page  int
	below float64
	word  *PrintedWord
}

// reader makes words of the lines of the structured text; a word broken at a line end is one.
type reader struct {
	places    *Places
	words     []PrintedWord
	word      *PrintedWord
	broken    []waiting
	lineStart bool
	page      int
	font      string
	size      float64
	kind      kind
	hyphen    bool
	// further is whether the character has no width: it is not the first of its glyph.
	further bool
	// lettered is the font and size of the last letter, hands the fonts of the word's letters on this line.
	lettered waiting
	hands    []string
	// last is the last glyph read, and where it ends.
	last edgeGlyph
	// newLine is whether the next sign may begin a line, turned whether the line runs in another direction than from left to right.
	newLine, turned bool
	line            int
}

// ReadWords reads mutool's structured text.
func ReadWords(text io.Reader, places *Places) ([]PrintedWord, error) {
	r := &reader{places: places, lineStart: true, newLine: true}
	lines := bufio.NewReader(text)
	for {
		line, err := lines.ReadString('\n')
		r.take(line)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("read the printed words: %w", err)
		}
	}
	r.close()
	for _, one := range r.broken {
		r.flush(one.word)
	}
	if len(r.words) == 0 {
		return nil, errors.New("the structured text of the PDF has no word")
	}
	return labelsFirst(r.words), nil
}

func (r *reader) take(line string) {
	switch {
	case strings.Contains(line, "<char "):
		if found := charLine.FindStringSubmatch(line); found != nil {
			across, _ := strconv.ParseFloat(found[4], 64)
			down, _ := strconv.ParseFloat(found[5], 64)
			r.further = found[2] != "" && found[2] == found[3]
			ends, _ := strconv.ParseFloat(found[3], 64)
			r.closeAfterSign(across, down)
			r.last = edgeGlyph{char: html.UnescapeString(found[1]), left: across, right: max(across, ends), below: down}
			r.add(phonetic(r.font, html.UnescapeString(strings.ToValidUTF8(found[1], "\uFFFD"))), across, down)
		}
	case strings.Contains(line, "<font "):
		if found := fontLine.FindStringSubmatch(line); found != nil {
			r.font = subset.ReplaceAllString(found[1], "")
			r.size, _ = strconv.ParseFloat(found[2], 64)
		}
	case strings.HasPrefix(line, "<line "):
		r.turned = !strings.Contains(line, `dir="1 0"`)
	case strings.HasPrefix(line, "</line>"):
		r.overTheEdge()
		r.closeLine()
		r.lineStart, r.newLine, r.kind = true, true, inText
	default:
		if found := pageLine.FindStringSubmatch(line); found != nil {
			r.page, _ = strconv.Atoi(found[1])
		}
	}
}

// closeAfterSign ends a word where print has a space after a sign that is no letter: mutool names none behind a ™ (papers4/1116).
func (r *reader) closeAfterSign(across, down float64) {
	if !r.lineStart && r.last.right > r.last.left && math.Abs(down-r.last.below) <= edgeLine && !anyLetter.MatchString(r.last.char) && across-r.last.right > edgeSpace*r.size {
		r.close()
	}
}

func (r *reader) add(char string, across, down float64) {
	switch {
	case sizeVariant.MatchString(char):
		r.dropVariant()
		return
	case strings.Trim(char, " \t\n\v\f\r\x00") == "":
		r.kind = inText
		r.close()
		return
	}
	// A further character of a ligature has no glyph of its own: it goes with the one before.
	// What stands at its place, where that one ends, says nothing of it: the box of a figure over its caption.
	own, ok := r.places.find(r.page, across, down, char)
	if r.further && r.word != nil && r.kind == inText && own.char != char && anyLetter.MatchString(char) {
		own, ok = recorded{char: char}, true
	}
	if ok && (own.char == "○" || own.char == "●") {
		// A circle of LaTeX's circle font, whose places the PDF calls letters.
		char = own.char
	}
	r.places.count(r.page, char, own)
	if !ok {
		own = recorded{kind: r.kind}
	}
	if r.accentOfFormula(char, own) {
		return
	}
	// In the middle of a word of the text a letter is the word's, whatever stray record lies on it.
	if own.told == toldStray && r.word != nil {
		own.kind = inText
	}
	// A sign told from the page's formulas says nothing of the characters after it.
	if own.told != toldSign {
		r.kind = own.kind
	}
	if r.line = 0; !own.kind.ofPage() && !r.turned {
		r.line = r.addToLine()
	}
	if own.kind == inFormula || own.kind == inPicture {
		r.places.leftOut[own.kind-inFormula]++
		r.close()
		return
	}
	if r.word != nil && (r.word.Decoration != own.kind.ofPage() || r.word.again != (own.kind == inPageBreak)) {
		r.close()
	}
	if r.word == nil {
		r.start(char, across, down)
	}
	r.word.Decoration, r.word.again = own.kind.ofPage(), own.kind == inPageBreak
	r.word.Text += char
	if anyLetter.MatchString(char) {
		r.lettered = waiting{font: r.font, points: r.size}
		r.hands = append(r.hands, r.font)
	}
	r.word.Right = across
	r.hyphen = own.added
}

// accentOfFormula: an accent without width in another font than the word it is read after, and recorded there as no
// sign: mutool names it before the space, where its letter in the next formula has it (\widehat{S}, \hbar).
func (r *reader) accentOfFormula(char string, own recorded) bool {
	first, _ := utf8.DecodeRuneInString(char)
	return unicode.Is(unicode.Mn, first) && r.word != nil && r.font != r.lettered.font && own.char != char
}

// dropVariant: a sized delimiter stands in a formula: the sign before the selector is no word's.
func (r *reader) dropVariant() {
	if r.word == nil {
		return
	}
	r.word.Text = chop(r.word.Text)
	if r.word.Text == "" {
		r.word = nil
	}
}

func chop(text string) string {
	_, size := utf8.DecodeLastRuneInString(text)
	return text[:len(text)-size]
}

func (r *reader) start(char string, across, down float64) {
	r.hands = nil
	r.word = r.continued(char, down)
	if r.word != nil {
		r.word.Ends = r.line
	} else {
		r.word = &PrintedWord{Page: r.page, X: across, Y: down, Font: r.font, Points: r.size, Line: r.line}
	}
	r.lineStart = false
}

// continued: a word broken at a line end waits for the next line in its font: what stands between them in another
// (a footnote at the foot of the page, a float, itself perhaps with a broken word) is read by itself. The first
// such line decides: the word goes on in the case it broke in, or not at all (a caption begins otherwise).
func (r *reader) continued(char string, down float64) *PrintedWord {
	if !r.lineStart {
		return nil
	}
	at := r.waitingIn(down)
	if at < 0 {
		return nil
	}
	word := r.broken[at].word
	r.broken = slices.Delete(r.broken, at, at+1)
	if sameCase(word.Text, char) {
		return word
	}
	r.flush(word)
	return nil
}

// waitingIn is the waiting word of the reader's font, -1 for none: font expansion changes a line's size a little.
func (r *reader) waitingIn(down float64) int {
	at := slices.IndexFunc(r.broken, func(one waiting) bool {
		return one.font == r.font && (math.Abs(one.points-r.size) < expansion || math.Abs(one.dash-r.size) < expansion)
	})
	if at >= 0 {
		return at
	}
	return slices.IndexFunc(r.broken, func(one waiting) bool {
		next := one.own == r.font && one.page == r.page && down > one.below && down-one.below <= nextLine*r.size
		return (one.hand == r.font || next) && math.Abs(one.dash-r.size) < expansion
	})
}

func sameCase(text, char string) bool {
	switch {
	case capitalDash.MatchString(text):
		return anyLetter.MatchString(char)
	case capitalEnd.MatchString(text):
		return capital.MatchString(char)
	}
	return small.MatchString(char)
}

// closeLine: a line that ends in a hyphen goes on with the next: the hyphen TeX added at the break is not part
// of the word.
func (r *reader) closeLine() {
	if r.word == nil || !hyphenated.MatchString(r.word.Text) {
		r.close()
		return
	}
	if r.hyphen || strings.HasSuffix(r.word.Text, "\u00ad") {
		r.word.Text = chop(r.word.Text)
	}
	r.word.Broken = brokenOwn
	if r.hyphen {
		r.word.Broken = brokenAdded
	}
	// By the font of its last letter: a word may begin in another (a note's mark before an address) and end in
	// another (the hyphen of an italic word set upright).
	at := slices.IndexFunc(r.broken, func(one waiting) bool {
		return one.font == r.lettered.font && math.Abs(one.points-r.lettered.points) < expansion
	})
	if at >= 0 {
		r.flush(r.broken[at].word)
		r.broken = slices.Delete(r.broken, at, at+1)
	}
	hand, own := "", ""
	if slices.Contains(r.hands, r.font) {
		hand = r.font
	}
	if !r.hyphen {
		own = r.font
	}
	r.broken, r.word = append(r.broken, waiting{font: r.lettered.font, points: r.lettered.points, dash: r.size, hand: hand, own: own, page: r.page, below: r.last.below,
		word: r.word}), nil
}

func (r *reader) close() {
	r.flush(r.word)
	r.word = nil
}

func (r *reader) flush(word *PrintedWord) {
	if word != nil {
		r.words = append(r.words, *word)
	}
}

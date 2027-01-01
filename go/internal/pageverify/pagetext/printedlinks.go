package pagetext

import (
	"cmp"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
)

// The links of the ordinary PDF (printed_links.rb, pdf_links.rb): the destinations and link annotations are read
// from qpdf's JSON, the text under a link from the trace.

const (
	// How far from the destination's point its line may begin: an indent, or a label set out to the left.
	indent   = 40.0
	leftward = 10.0
	// hyperref raises a destination by a line, to about the baseline of the line before.
	belowPoint = 2.0
	below      = 40.0
	// LuaTeX widens every link rectangle by the margin hyperref sets to 1 pt.
	linkMargin = 1.0
	// A word this close after another on its line does not begin it: the space of a line, less than a gutter's.
	wordGap = 14.0
	// lineSpace is less than a gutter after the last letter's own beginning (PrintedWord.Right): only a word of the same line stands so close.
	lineSpace = 10.0
)

type pdfPage struct {
	box      [4]float64
	rotation int
}

type destination struct {
	page   int
	x, y   float64
	placed bool
}

type pdfObjects map[string]struct {
	Value any `json:"value"`
}

type pdfReader struct {
	objects pdfObjects
	pages   map[string]int
	dests   map[string]destination
}

// ReadLinks reads the links of a PDF from qpdf's JSON (--json=2) and mutool's trace; words are the printed words,
// by which what stands at a destination is read.
func ReadLinks(qpdf []byte, trace string, words []PrintedWord) ([]PrintedLink, error) {
	var document struct {
		Pages []struct {
			Object string `json:"object"`
			At     int    `json:"pageposfrom1"`
		} `json:"pages"`
		QPDF []json.RawMessage `json:"qpdf"`
	}
	if err := json.Unmarshal(qpdf, &document); err != nil || len(document.QPDF) < 2 {
		return nil, fmt.Errorf("read qpdf's account of the PDF: %w", err)
	}
	r := &pdfReader{pdfObjects{}, map[string]int{}, map[string]destination{}}
	if err := json.Unmarshal(document.QPDF[1], &r.objects); err != nil {
		return nil, fmt.Errorf("read the objects of the PDF: %w", err)
	}
	for _, page := range document.Pages {
		r.pages[page.Object] = page.At
	}
	r.readDests()
	byPage := map[int][]PrintedWord{}
	for _, word := range words {
		byPage[word.Page] = append(byPage[word.Page], word)
	}
	glyphs := readGlyphs(trace)
	var found []PrintedLink
	for _, page := range document.Pages {
		own := r.page(page.Object)
		for _, annotation := range r.annotations(page.Object) {
			text := under(glyphs[page.At], own.rect(annotation.rect))
			if strings.TrimSpace(text) == "" {
				continue
			}
			link := PrintedLink{Page: page.At, Words: text, Dest: annotation.dest, URI: annotation.uri}
			link.Line, link.Else, link.Around = r.lineAt(annotation.dest, byPage, document.Pages)
			found = append(found, link)
		}
	}
	return found, nil
}

func (r *pdfReader) value(value any) any {
	if reference, ok := value.(string); ok && strings.HasSuffix(reference, " R") {
		if own, found := r.objects["obj:"+reference]; found {
			return own.Value
		}
	}
	return value
}

func (r *pdfReader) dictionary(value any) map[string]any {
	found, _ := r.value(value).(map[string]any)
	return found
}

func (r *pdfReader) list(value any) []any {
	found, _ := r.value(value).([]any)
	return found
}

// text reads a PDF string as qpdf writes it: u: with its characters, b: with its bytes in hex.
func pdfText(value any) string {
	written, _ := value.(string)
	if plain, ok := strings.CutPrefix(written, "u:"); ok {
		return plain
	}
	hexed, ok := strings.CutPrefix(written, "b:")
	if !ok {
		return ""
	}
	data, err := hex.DecodeString(hexed)
	if err != nil {
		return ""
	}
	if len(data) >= 2 && data[0] == 0xfe && data[1] == 0xff {
		var units []uint16
		for at := 2; at+1 < len(data); at += 2 {
			units = append(units, uint16(data[at])<<8|uint16(data[at+1]))
		}
		return string(utf16.Decode(units))
	}
	return strings.ToValidUTF8(string(data), "\uFFFD")
}

func (r *pdfReader) readDests() {
	trailer := r.dictionary(r.objects["trailer"].Value)
	root := r.dictionary(trailer["/Root"])
	names := r.dictionary(root["/Names"])
	if names != nil {
		r.collect(names["/Dests"], 0)
	}
}

// collect reads a name tree: leaves hold names and destinations, inner nodes hold kids.
func (r *pdfReader) collect(node any, depth int) {
	own := r.dictionary(node)
	if own == nil || depth > 64 {
		return
	}
	for _, kid := range r.list(own["/Kids"]) {
		r.collect(kid, depth+1)
	}
	entries := r.list(own["/Names"])
	for at := 0; at+1 < len(entries); at += 2 {
		value := r.value(entries[at+1])
		if dictionary, ok := value.(map[string]any); ok {
			value = r.value(dictionary["/D"])
		}
		r.dests[pdfText(entries[at])] = r.destination(value)
	}
}

func (r *pdfReader) destination(value any) destination {
	parts, ok := value.([]any)
	if !ok || len(parts) == 0 {
		return destination{}
	}
	page, _ := parts[0].(string)
	found := destination{page: r.pages[page]}
	if len(parts) >= 4 && parts[1] == "/XYZ" {
		x, across := parts[2].(float64)
		y, up := parts[3].(float64)
		found.x, found.y, found.placed = x, y, across && up
	}
	return found
}

type annotation struct {
	rect      [4]float64
	dest, uri string
}

func (r *pdfReader) annotations(object string) []annotation {
	page := r.dictionary(object)
	var found []annotation
	for _, reference := range r.list(page["/Annots"]) {
		own := r.dictionary(reference)
		rect := r.list(own["/Rect"])
		if own["/Subtype"] != "/Link" || len(rect) != 4 {
			continue
		}
		one := annotation{}
		for side, value := range rect {
			one.rect[side], _ = r.value(value).(float64)
		}
		action := r.dictionary(own["/A"])
		target := own["/Dest"]
		if target == nil {
			target = action["/D"]
		}
		one.dest = pdfText(target)
		if action["/S"] == "/URI" {
			one.uri = pdfText(r.value(action["/URI"]))
		}
		found = append(found, one)
	}
	return outermost(found)
}

// outermost leaves out a link inside another one to the same place: \hyperref[x]{Problem~\ref{x}} prints two areas and is one
// link for a reader.
func outermost(all []annotation) []annotation {
	var found []annotation
	for at, one := range all {
		if !slices.ContainsFunc(all[:at], one.within) && !slices.ContainsFunc(all[at+1:], func(other annotation) bool {
			return one.within(other) && !other.within(one)
		}) {
			found = append(found, one)
		}
	}
	return found
}

// nestedLink is how far, in bp, the area of an inner link stands out of the outer one's: a bracket is higher than a letter.
const nestedLink = 1.5

func (a annotation) within(other annotation) bool {
	return a.dest == other.dest && a.uri == other.uri &&
		math.Min(a.rect[0], a.rect[2]) >= math.Min(other.rect[0], other.rect[2])-nestedLink &&
		math.Max(a.rect[0], a.rect[2]) <= math.Max(other.rect[0], other.rect[2])+nestedLink &&
		math.Min(a.rect[1], a.rect[3]) >= math.Min(other.rect[1], other.rect[3])-nestedLink &&
		math.Max(a.rect[1], a.rect[3]) <= math.Max(other.rect[1], other.rect[3])+nestedLink
}

// inherited is a value of a page or of a node above it, as PDF allows.
func (r *pdfReader) inherited(object, key string) any {
	node := r.dictionary(object)
	for depth := 0; node != nil && depth < 64; depth++ {
		if value := r.value(node[key]); value != nil {
			return value
		}
		node = r.dictionary(node["/Parent"])
	}
	return nil
}

func (r *pdfReader) page(object string) pdfPage {
	var found pdfPage
	values, ok := r.inherited(object, "/CropBox").([]any)
	if !ok {
		values, _ = r.inherited(object, "/MediaBox").([]any)
	}
	for side := range min(len(values), 4) {
		found.box[side], _ = r.value(values[side]).(float64)
	}
	turned, _ := r.inherited(object, "/Rotate").(float64)
	found.rotation = ((int(turned) % 360) + 360) % 360
	return found
}

// shown is a point of the page's own space on the page as shown, turned clockwise by its rotation.
func (p pdfPage) shown(x, y float64) (across, down float64) {
	switch p.rotation {
	case 90:
		return y - p.box[1], x - p.box[0]
	case 180:
		return p.box[2] - x, y - p.box[1]
	case 270:
		return p.box[3] - y, p.box[2] - x
	}
	return x - p.box[0], p.box[3] - y
}

// rect is left, top, right and bottom of a rectangle on the page as shown.
func (p pdfPage) rect(own [4]float64) [4]float64 {
	x0, y0 := p.shown(own[0], own[1])
	x1, y1 := p.shown(own[2], own[3])
	return [4]float64{math.Min(x0, x1), math.Min(y0, y1), math.Max(x0, x1), math.Max(y0, y1)}
}

// under is the text of the glyphs whose centre lies inside the rectangle, in the direction most of them run; a
// glyph drawn twice at one place is read once.
func under(glyphs []traceGlyph, rect [4]float64) string {
	across := math.Min(linkMargin, (rect[2]-rect[0])/4)
	down := math.Min(linkMargin, (rect[3]-rect[1])/4)
	var inside []traceGlyph
	count := map[int]int{}
	for _, one := range glyphs {
		if one.x >= rect[0]+across && one.x <= rect[2]-across && one.y >= rect[1]+down && one.y <= rect[3]-down {
			inside = append(inside, one)
			count[one.direction]++
		}
	}
	direction := 0
	for _, one := range inside {
		if count[one.direction] > count[direction] {
			direction = one.direction
		}
	}
	var text strings.Builder
	seen := map[string]bool{}
	for _, one := range inside {
		// A glyph drawn twice at its place counts once; the two letters of a ligature «ff» are two.
		key := one.char + " " + strconv.Itoa(int(math.Round(one.x))) + " " + strconv.Itoa(int(math.Round(one.y))) + " " + strconv.Itoa(one.part)
		if one.direction == direction && !seen[key] {
			seen[key] = true
			text.WriteString(one.char)
		}
	}
	return text.String()
}

// follows: the last word of the column to the left may reach this far; its line began elsewhere. A word at the destination or
// after it begins a line, though the left column may end close before it; not one so close behind another that only a space of the line is between
// them.
func follows(word PrintedWord, words []PrintedWord, at float64) bool {
	return slices.ContainsFunc(words, func(other PrintedWord) bool {
		return math.Abs(other.Y-word.Y) < belowPoint && other.X < word.X && word.X-other.Right < wordGap &&
			(word.X < at || other.Right >= at || word.X-other.Right < lineSpace)
	})
}

// lineAt is the first printed line at or below the destination's point: from the word that begins nearest to it, to the right; and
// other readings of what stands there (otherLines, lineAround).
func (r *pdfReader) lineAt(dest string, byPage map[int][]PrintedWord, pages []struct {
	Object string `json:"object"`
	At     int    `json:"pageposfrom1"`
}) (string, []string, string) {
	own, ok := r.dests[dest]
	if !ok || !own.placed || own.page < 1 || own.page > len(pages) {
		return "", nil, ""
	}
	page := r.page(pages[own.page-1].Object)
	top := page.box[3] - page.box[1] - own.y
	if page.rotation == 90 || page.rotation == 270 {
		top = page.box[2] - page.box[0] - own.y
	}
	begins := -1
	words := byPage[own.page]
	for index, word := range words {
		if word.Y >= top+belowPoint && word.Y <= top+below && word.X >= own.x-leftward && word.X <= own.x+indent &&
			(begins < 0 || word.Y < words[begins].Y) && !follows(word, words, own.x) {
			begins = index
		}
	}
	var line []PrintedWord
	if begins >= 0 {
		line = lineFrom(words, words[begins])
	}
	if begins < 0 && equationDest.MatchString(dest) {
		line = numberBelow(words, top)
	}
	others := otherLines(dest, line, words, own.x, top)
	if begins < 0 && atFoot(words, top) {
		others = append(others, headLines(byPage[own.page+1])...)
	}
	return spelled(line), others, lineAround(words, own.x, top)
}

var (
	equationDest   = regexp.MustCompile(`^equation\.`)
	equationNumber = regexp.MustCompile(`^\(\S*\d\S*\)$`)
)

// numberBelow is the first equation number below a point: a display without words has nothing else to tell it by.
func numberBelow(words []PrintedWord, top float64) []PrintedWord {
	var first []PrintedWord
	for _, word := range words {
		if word.Y >= top+belowPoint && equationNumber.MatchString(word.Text) && (first == nil || word.Y < first[0].Y) {
			first = []PrintedWord{word}
		}
	}
	return first
}

// atFoot is whether no text of the page stands below a point, but for the page's number: LaTeX breaks the page between a heading and its
// destination, which then stands at the foot of the page before (books/0007, "6.3 The interval").
func atFoot(words []PrintedWord, top float64) bool {
	return len(words) > 0 && !slices.ContainsFunc(words, func(word PrintedWord) bool {
		return word.Y >= top+belowPoint && !plainNumber.MatchString(word.Text)
	})
}

// The first lines of a page, one of them its running head, are told by so many words: a formula behind them may be read otherwise.
const (
	headRows  = 3
	headWords = 3
)

// headLines is how each of the first lines of a page begins.
func headLines(words []PrintedWord) []string {
	var found []string
	for above := math.Inf(-1); len(found) < headRows; {
		var row []PrintedWord
		next := math.Inf(1)
		for _, word := range words {
			if word.Y > above+belowPoint {
				next = min(next, word.Y)
			}
		}
		if math.IsInf(next, 1) {
			return found
		}
		for _, word := range words {
			if word.Y >= next && word.Y < next+belowPoint {
				row = append(row, word)
			}
		}
		slices.SortStableFunc(row, func(a, b PrintedWord) int { return cmp.Compare(a.X, b.X) })
		found, above = append(found, spelled(row[:min(len(row), headWords)])), next
	}
	return found
}

// lineAround is the line of a column that a destination stands in the middle of, as an entry of the index leads to a word of a paragraph:
// the first line below the point, "" when nothing of it stands to the left of the point.
func lineAround(words []PrintedWord, across, top float64) string {
	next := math.Inf(1)
	for _, word := range words {
		if word.Y >= top+belowPoint && word.Y <= top+below {
			next = min(next, word.Y)
		}
	}
	var line []PrintedWord
	for _, word := range words {
		if math.Abs(word.Y-next) < belowPoint {
			line = append(line, word)
		}
	}
	slices.SortStableFunc(line, func(a, b PrintedWord) int { return cmp.Compare(a.X, b.X) })
	for first, at := 0, 1; at <= len(line); at++ {
		if at < len(line) && line[at].X-line[at-1].Right < wordGap {
			continue
		}
		if line[first].X < across-leftward && across < line[at-1].Right+wordGap {
			return spelled(line[first:at])
		}
		first = at
	}
	return ""
}

// lineFrom is the words of a line from one of them to the right.
func lineFrom(words []PrintedWord, first PrintedWord) []PrintedWord {
	var line []PrintedWord
	for _, word := range words {
		if math.Abs(word.Y-first.Y) < belowPoint && word.X >= first.X {
			line = append(line, word)
		}
	}
	return line
}

func spelled(line []PrintedWord) string {
	text := make([]string, len(line))
	for at, word := range line {
		text[at] = word.Text
	}
	return strings.Join(text, " ")
}

// otherLines are other readings of the place a link leads to: the first column of its line, where the line of the next column stands at
// the same height; and for a figure or a table, whose destination is its upper edge, the caption that begins next below it, or where no
// text stands at the destination its first row.
func otherLines(dest string, line, words []PrintedWord, across, top float64) []string {
	var found []string
	for at := 1; at < len(line); at++ {
		if line[at].X-line[at-1].Right >= wordGap {
			found = append(found, spelled(line[:at]))
			break
		}
	}
	if !float.MatchString(dest) {
		return found
	}
	var row, caption *PrintedWord
	for index := range words {
		word := &words[index]
		if word.Y < top+belowPoint || word.X < across-leftward {
			continue
		}
		if row == nil || word.Y < row.Y-belowPoint || (word.Y < row.Y+belowPoint && word.X < row.X) {
			row = word
		}
		if captionWord.MatchString(word.Text) && (caption == nil || word.Y < caption.Y) && captionNumber.MatchString(spelled(lineFrom(words, *word))) &&
			!follows(*word, words, across) {
			caption = word
		}
	}
	if caption != nil {
		found = append(found, spelled(lineFrom(words, *caption)))
	}
	if len(line) == 0 && row != nil {
		found = append(found, spelled(lineFrom(words, *row)))
	}
	return found
}

package pdftag

import (
	"cmp"
	"maps"
	"math"
	"slices"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/pdffonts"
)

// Spaces and soft hyphens in the text (decision 105, "Spaces and hyphens in the text"). TeX leaves the space between two
// words blank and breaks a word with a hyphen that looks like any other, so a reader of the PDF joined words and read
// "iden- tically". Each text leaf's glyphs are set beside the model's text of it: where the model has white space the
// tagged PDF shows a space without ink or width after the glyph, and a hyphen at a line's end that the model does not
// have becomes a soft hyphen that looks the same. The codes stand in the show operators of the text itself, in its own
// font (pdffonts.AddReading), and move nothing. Glyphs that do not agree with the model take the spaces that the layout,
// MuPDF's structured text, found between them.

// joint is what is written with a glyph.
type joint struct {
	before int  // spaces: one, or the indentation of a listing's line
	after  bool // a space
	soft   bool // the glyph is a hyphen that breaks a word: a soft hyphen in its place
}

// readingText is a leaf's text in the model with its hyphens, and where white space stands.
type readingText struct {
	runes         []rune
	before, after []bool // per rune; a space between two runes is after the first
	begins        []bool // per rune: the first of a piece that follows another with nothing between
	resumes       []bool // per rune: the first of a piece that follows a formula or a picture
	pictured      []bool // per rune: the first of a piece with only a picture between it and the text before
	calls         []noteCall
	references    []noteCall  // the document's references, with the nodes they lead to
	cited         []citedText // the printed citations that lead to an entry
	spaced        bool        // white space alone has followed a formula or a picture
}

// readingTexts joins the text pieces of each leaf. White space at a leaf's beginning or end separates nothing, unless a
// formula or a picture stands there.
func readingTexts(pieces []piece) map[string]*readingText {
	texts := map[string]*readingText{}
	previous := ""
	pictured, parted := false, false // a picture stands after the last text, something else does
	for index, p := range pieces {
		if p.kind != pieceText {
			previous, pictured, parted = "", pictured || p.kind == pieceImage, parted || p.kind != pieceImage
			continue
		}
		if previous != p.leaf {
			texts[previous].trimEnd()
		}
		text := texts[p.leaf]
		if text == nil {
			text = &readingText{}
			texts[p.leaf] = text
			if index == 0 || previous != "" {
				p.text = strings.TrimLeftFunc(p.text, unicode.IsSpace)
			}
		}
		from := len(text.runes)
		text.add([]rune(p.text), previous == p.leaf)
		if len(text.runes) > from {
			text.pictured[from] = text.resumes[from] && pictured && !parted
			pictured, parted = false, false
		}
		text.refer(from, p)
		previous = p.leaf
	}
	texts[previous].trimEnd()
	return texts
}

// refer keeps the call of a note, the reference or the citation that a piece is, added from a place on.
func (r *readingText) refer(from int, p piece) {
	made := noteCall{from, len(r.runes), cmp.Or(p.note, p.leads), p.label, p.text, p.page}
	switch {
	case made.to == from:
	case p.note != "":
		r.calls = append(r.calls, made)
	case p.leads != "" || p.label != "":
		r.references = append(r.references, made)
	case p.cites != 0:
		r.cite(from, p.cites)
	}
}

func (r *readingText) trimEnd() {
	if r != nil && len(r.after) > 0 {
		r.after[len(r.after)-1] = false
	}
}

// add appends a piece; joined is whether it follows the leaf's last piece with nothing between.
func (r *readingText) add(piece []rune, joined bool) {
	from, resumes := len(r.runes), !joined || r.spaced
	space := joined && r.spaced
	joined, r.spaced = !resumes, false
	for start := 0; start < len(piece); {
		if unicode.IsSpace(piece[start]) {
			space = true
			start++
			continue
		}
		end := start
		for end < len(piece) && !unicode.IsSpace(piece[end]) {
			end++
		}
		word := normalized(string(piece[start:end]))
		start = end
		if len(word) == 0 {
			continue
		}
		at := len(r.runes)
		r.runes = append(r.runes, word...)
		r.before, r.after = append(r.before, make([]bool, len(word))...), append(r.after, make([]bool, len(word))...)
		r.begins = append(r.begins, make([]bool, len(word))...)
		r.resumes = append(r.resumes, make([]bool, len(word))...)
		r.pictured = append(r.pictured, make([]bool, len(word))...)
		r.begins[at], r.resumes[at] = at == from && joined, at == from && resumes
		if space && joined && at > 0 {
			r.after[at-1] = true
		} else {
			r.before[at] = space
		}
		joined, space = true, false
	}
	switch last := len(r.runes) - 1; {
	case space && last < from && resumes:
		r.spaced = true
	case space && last >= 0:
		r.after[last] = true
	}
}

// resumesAt reports whether the text goes on after a formula at a place: a space before it stands before the formula.
func (r *readingText) resumesAt(place int) bool { return place >= 0 && r.resumes[place] }

// joints finds what is written with each glyph of the text leaves.
func (t *tagger) joints() map[glyphRef]joint {
	texts := readingTexts(append(t.builder.pieces(), t.builder.notices...))
	found := map[glyphRef]joint{}
	byLeaf := t.textGlyphs()
	for _, leaf := range slices.Sorted(maps.Keys(byLeaf)) {
		if text, role := texts[leaf], t.roleOf(leaf); text != nil && (textRoles[role] || role == "Lbl") {
			t.leafJoints(byLeaf[leaf], text, found)
		}
	}
	for _, lines := range t.builder.listings {
		t.indent(lines, byLeaf, found)
	}
	return found
}

// textGlyphs are the glyphs of each leaf in reading order, a Link's or Reference's with its host's.
func (t *tagger) textGlyphs() map[string][]glyphRef {
	byLeaf := map[string][]glyphRef{}
	for ref, leaf := range t.binding.leafOf {
		host, _ := lead(linkHost(leaf))
		byLeaf[host] = append(byLeaf[host], ref)
	}
	place := func(ref glyphRef) int {
		if _, leads := lead(t.binding.leafOf[ref]); leads {
			return 0
		}
		return 1
	}
	for _, refs := range byLeaf {
		slices.SortFunc(refs, func(a, b glyphRef) int {
			return cmp.Or(cmp.Compare(a.page, b.page), cmp.Compare(place(a), place(b)), cmp.Compare(a.index, b.index))
		})
	}
	return byLeaf
}

// glyphAt is a painted glyph, an unknown one where the layout holds none.
func (t *tagger) glyphAt(ref glyphRef) paintedGlyph {
	if page := t.painted[ref.page]; ref.index < len(page) {
		return page[ref.index]
	}
	return paintedGlyph{unknown: true}
}

// readRunes are the characters of glyphs.
func (t *tagger) readRunes(refs []glyphRef) []readRune {
	var read []readRune
	for _, ref := range refs {
		for _, r := range normalized(t.textAt(ref)) {
			read = append(read, readRune{r: r, ref: ref})
		}
	}
	return read
}

// leafJoints sets one leaf's glyphs beside its text.
func (t *tagger) leafJoints(refs []glyphRef, text *readingText, found map[glyphRef]joint) {
	read := t.readRunes(refs)
	places := besides(read, text.runes)
	put := func(ref glyphRef, change func(mark *joint)) {
		mark := found[ref]
		change(&mark)
		if mark != (joint{}) {
			found[ref] = mark
		}
	}
	circled := false // a space that the circle around the last glyph takes
	for first := 0; first < len(read); {
		last, ref := lastOfGlyph(read, first), read[first].ref
		after := circled || places[last] >= 0 && text.after[places[last]]
		circled = false
		if places[first] >= 0 && text.before[places[first]] && !(text.resumesAt(places[first]) && t.closesFormula(read[first])) {
			put(ref, func(mark *joint) { mark.before = 1 })
		}
		first = last + 1
		if first == len(read) {
			put(ref, func(mark *joint) { mark.after = after })
			break
		}
		if t.encircled(read[first-1], read[first]) {
			circled = after
			continue
		}
		after = after && !t.closesUp(read[first-1], read[first])
		soft, apart := t.pairJoint(text, places[last], places[first], read[last], read[first])
		if after || apart {
			if next := read[first].ref; !text.resumesAt(places[first]) && t.linkEnds(ref, next) {
				put(next, func(mark *joint) { mark.before = 1 })
			} else {
				put(ref, func(mark *joint) { mark.after = true })
			}
		}
		put(ref, func(mark *joint) { mark.soft = soft })
	}
}

// lastOfGlyph is the last of a glyph's characters, which are several for a ligature.
func lastOfGlyph(read []readRune, first int) int {
	last := first
	for last+1 < len(read) && read[last+1].ref == read[first].ref {
		last++
	}
	return last
}

// textAt is a glyph's text: the document's character where the PDF writes that (spelling.go).
func (t *tagger) textAt(ref glyphRef) string {
	if spelled, otherwise := t.spelled[ref]; otherwise {
		return spelled
	}
	return t.glyphAt(ref).text
}

// pairJoint is what stands between two glyphs of a leaf that follow one another, where the model has no white space: a
// hyphen it does not have is soft where a line ends, and glyphs without a place in it take the layout's space or line end.
func (t *tagger) pairJoint(text *readingText, place, next int, c, after readRune) (soft, apart bool) {
	glyph, following := t.glyphAt(c.ref), t.glyphAt(after.ref)
	ends := c.ref.page != after.ref.page || !sameBaseline(glyph, following) && !overprinted(glyph, following)
	switch {
	case place < 0 && next >= 0 && isHyphen(c.r) && ends:
		return true, false
	case place < 0 || next < 0:
		return false, glyph.spaced || ends && !isHyphen(c.r)
	}
	return false, t.printedApart(text, next, c, after)
}

// encircled reports whether a glyph is the circle that \textcircled paints around the one before it: the document has
// both as one character (①), whose text ends with the circle.
func (t *tagger) encircled(c, after readRune) bool {
	glyph, circle := t.glyphAt(c.ref), t.glyphAt(after.ref)
	return after.r == largeCircle && c.ref.page == after.ref.page && !glyph.unknown &&
		math.Abs(circle.baseline[1]-glyph.baseline[1]) < lineShift && circle.baseline[0] <= glyph.baseline[0] &&
		glyph.baseline[0]+glyph.advance <= circle.baseline[0]+circle.advance
}

// printedApart reports whether two glyphs of the model's text stand apart on the page where one of its pieces ends and
// the next begins without white space between them: a title and its page number in a list of contents, two note marks, a
// name and the marks after its ORCID icon. Inside a piece the model is right (an address broken over a line), and closing
// punctuation belongs to what it follows.
// The characters of a listing stand in columns, whose gaps say nothing, unless what follows was placed anew on the line;
// a formula between them is no gap.
func (t *tagger) printedApart(text *readingText, next int, c, after readRune) bool {
	if next < 1 {
		return false
	}
	glyph, following := t.glyphAt(c.ref), t.glyphAt(after.ref)
	if code, _ := lead(linkHost(t.binding.leafOf[c.ref])); t.roleOf(code) == "Code" {
		return !text.resumes[next] && c.ref.page == after.ref.page && placedAnew(glyph, following)
	}
	if !text.begins[next] && !text.pictured[next] || isHyphen(c.r) || strings.ContainsRune(closing, after.r) {
		return false
	}
	if t.typedMark(text, next, c, after) {
		return true
	}
	step := following.baseline[0] - glyph.baseline[0] // a raised note mark stands right behind its word
	wide := float64(2 * glyph.advance)
	if text.pictured[next] {
		wide = float64(1.5 * glyph.advance)
	}
	return glyph.spaced || c.ref.page != after.ref.page || step < 0 || step > wide
}

// typedMark reports whether a note's text begins with a raised mark that its author typed (\thanks{$^1$The School}), and the
// next piece follows it: a mark is a word of its own, as a note's number is, though TeX sets the text close to it.
func (t *tagger) typedMark(text *readingText, next int, c, after readRune) bool {
	return t.noted[t.binding.leafOf[c.ref]] != nil && !slices.Contains(text.begins[:next], true) &&
		t.glyphAt(after.ref).baseline[1]-t.glyphAt(c.ref).baseline[1] > raisedMark
}

// raisedMark is how far (bp) a note's mark stands above the line of its text at least.
const raisedMark = 1

// placedAnew reports whether a glyph of a listing stands on the line of the one before it, but left of it or columns away:
// what the package's own boxes print on either side of the line.
func placedAnew(a, b paintedGlyph) bool {
	step := b.baseline[0] - a.baseline[0]
	return !a.unknown && !b.unknown && (step < 0 || step > float64(5*a.advance)) && math.Abs(b.baseline[1]-a.baseline[1]) < lineShift
}

// closesUp reports whether closing punctuation stands right behind a glyph on the page though the document has a space
// between them, one that a note's mark without width was set over ("Gupta³*~," of papers6/0793).
func (t *tagger) closesUp(c, after readRune) bool {
	glyph, following := t.glyphAt(c.ref), t.glyphAt(after.ref)
	gap := following.baseline[0] - glyph.baseline[0] - float64(glyph.advance)
	return strings.ContainsRune(closing, after.r) && c.ref.page == after.ref.page && sameBaseline(glyph, following) &&
		gap < float64(glyph.advance)/10
}

// closesFormula reports whether closing punctuation stands right behind the formula before it, whatever space the document
// has between them.
func (t *tagger) closesFormula(c readRune) bool {
	return c.ref.index > 0 && t.closesUp(readRune{ref: glyphRef{c.ref.page, c.ref.index - 1}}, c)
}

// overprinted reports whether two glyphs of a line are printed over one another: a letter and the accent TeX painted
// before it, which may begin right of the letter.
func overprinted(a, b paintedGlyph) bool {
	common := min(a.baseline[0]+a.advance, b.baseline[0]+b.advance) - max(a.baseline[0], b.baseline[0])
	return !a.unknown && !b.unknown && math.Abs(b.baseline[1]-a.baseline[1]) < lineShift && common > min(a.advance, b.advance)/2
}

// closing is the punctuation that stands without a space after a word.
const closing = ",.;:!?)]}’”"

// lineShift is how far (bp) the baselines of two glyphs of one line may stand apart: a superscript's, an accent's.
const lineShift = 6

func sameBaseline(a, b paintedGlyph) bool {
	return !a.unknown && !b.unknown && b.baseline[0] > a.baseline[0]-1 &&
		b.baseline[1]-a.baseline[1] < lineShift && a.baseline[1]-b.baseline[1] < lineShift
}

// linkEnds reports whether a is the last glyph of a Link or Reference that b is not in, nor in a Link in it: the space
// after it is not the link's.
func (t *tagger) linkEnds(a, b glyphRef) bool {
	leaf := t.binding.leafOf[a]
	return linkHost(leaf) != leaf && t.binding.leafOf[b] != leaf && !strings.HasPrefix(t.binding.leafOf[b], leaf+"#a")
}

// lookAhead is how many characters besides skips on either side to find where glyphs and text agree again, and agreeing
// how many must then agree.
const (
	lookAhead = 12
	agreeing  = 3
)

// besides is the place in the model's text of each character read, -1 for one without a place there. Both run in the same
// order (the order check compares them), so they are read side by side.
func besides(read []readRune, model []rune) []int {
	places := make([]int, len(read))
	i, j := 0, 0
	for i < len(read) {
		places[i] = -1
		if j < len(model) && alike(read[i].r, model[j]) {
			places[i] = j
			i, j = i+1, j+1
			continue
		}
		skipRead, skipModel, ok := agreeAgain(read[i:], model[j:])
		if !ok {
			skipRead, skipModel = 1, 0
		}
		for range skipRead {
			places[i] = -1
			i++
		}
		j += skipModel
	}
	return places
}

// agreeAgain is the least number of characters to skip in what is read and in the model until they agree.
func agreeAgain(read []readRune, model []rune) (int, int, bool) {
	for sum := 1; sum <= lookAhead; sum++ {
		for skipRead := sum; skipRead >= 0; skipRead-- {
			if skipModel := sum - skipRead; agree(read, model, skipRead, skipModel) {
				return skipRead, skipModel, true
			}
		}
	}
	return 0, 0, false
}

func agree(read []readRune, model []rune, i, j int) bool {
	if i > len(read) || j > len(model) {
		return false
	}
	read, model = read[i:], model[j:]
	if len(read) == 0 || len(model) == 0 {
		return len(read) == len(model)
	}
	for at := 0; at < agreeing && at < len(read) && at < len(model); at++ {
		if !alike(read[at].r, model[at]) {
			return false
		}
	}
	return true
}

// alike reports whether a glyph's character is the model's, small capitals and every hyphen read alike.
func alike(read, want rune) bool {
	return read == want || unicode.ToLower(read) == unicode.ToLower(want) || isHyphen(read) && isHyphen(want)
}

// ReadingReport says what was written for readers between the words.
type ReadingReport struct {
	Spaces      int            `json:"spaces"`
	SoftHyphens int            `json:"soft_hyphens"`
	Missing     map[string]int `json:"missing,omitempty"` // spaces and hyphens not written, by the font that has no room for them
}

// readingFonts gives the fonts of the glyphs with a joint their codes.
func (t *tagger) readingFonts(fixer *pdffonts.Fixer, used map[string]pdffonts.Use) {
	wanted := map[string]map[int]bool{} // the hyphens to be soft, by font
	each := func(visit func(font string, code []byte, mark joint)) {
		for _, page := range t.prepared {
			t.eachJoint(page, visit)
		}
	}
	each(func(font string, code []byte, mark joint) {
		if wanted[font] == nil {
			wanted[font] = map[int]bool{}
		}
		if mark.soft {
			wanted[font][codeNumber(code)] = true
		}
	})
	t.reading = map[string]pdffonts.Reading{}
	failed := map[string]string{}
	for _, font := range slices.Sorted(maps.Keys(wanted)) {
		reading, err := fixer.AddReading(font, used[font].Codes, slices.Sorted(maps.Keys(wanted[font])))
		if err != nil {
			failed[font] = t.file.refDict(font).text("/BaseFont") + ": " + err.Error()
			continue
		}
		t.reading[font] = reading
	}
	each(func(font string, _ []byte, mark joint) {
		if why, ok := failed[font]; ok {
			if t.report.Reading.Missing == nil {
				t.report.Reading.Missing = map[string]int{}
			}
			t.report.Reading.Missing[why]++
			return
		}
		if mark.soft {
			t.report.Reading.SoftHyphens++
		}
		t.report.Reading.Spaces += mark.before
		if mark.after {
			t.report.Reading.Spaces++
		}
	})
}

// eachJoint visits a page's shown glyphs that have a joint.
func (t *tagger) eachJoint(page *prepared, visit func(font string, code []byte, mark joint)) {
	for _, entry := range page.items {
		if entry.kind != kindShow {
			continue
		}
		ordinal := entry.first
		for _, part := range entry.elements {
			for _, code := range part.codes {
				if mark := t.jointAt(page, ordinal); mark != (joint{}) && !t.drawn[entry.font] {
					visit(entry.font, code, mark)
				}
				ordinal++
			}
		}
	}
}

// jointAt is the joint of a content ordinal's glyph.
func (t *tagger) jointAt(page *prepared, ordinal int) joint {
	if page.failure != "" || ordinal >= len(page.mapper.mapping) || page.mapper.mapping[ordinal] < 0 {
		return joint{}
	}
	return t.joined[glyphRef{page.number, page.mapper.mapping[ordinal]}]
}

// addedCodes are the codes AddReading gave the fonts of a page's resources, by the font's name there: the check of the
// written file counts the glyphs of the ordinary PDF.
func (t *tagger) addedCodes(resources pdfDict) map[string]map[int]bool {
	added := map[string]map[int]bool{}
	fonts := t.file.dict(resources["/Font"])
	for name := range fonts {
		reading, ok := t.reading[fonts.text(name)]
		if !ok {
			continue
		}
		added[strings.TrimPrefix(name, "/")] = map[int]bool{codeNumber(reading.Space): true}
	}
	return added
}

func codeNumber(code []byte) int {
	number := 0
	for _, b := range code {
		number = number<<8 | int(b)
	}
	return number
}

// joint is what is written with a glyph shown in a font that has the codes for it.
func (t *pageTags) joint(font string, ordinal int) (joint, pdffonts.Reading) {
	reading, ok := t.reading[font]
	if !ok || t.jointOf == nil || t.drawn[font] {
		return joint{}, reading
	}
	return t.jointOf(ordinal), reading
}

// anyJoint: the operator shows a glyph with something to write.
func (e *emitter) anyJoint(entry item) bool {
	for ordinal := entry.first; ordinal < entry.first+entry.count; ordinal++ {
		if mark, _ := e.tags.joint(entry.font, ordinal); mark != (joint{}) {
			return true
		}
	}
	return false
}

// shownCode is a glyph's code, the soft hyphen's for a hyphen that breaks a word.
func shownCode(reading pdffonts.Reading, mark joint, code []byte) []byte {
	if soft, ok := reading.Soft[codeNumber(code)]; ok && mark.soft {
		return soft
	}
	return code
}

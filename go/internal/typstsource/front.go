package typstsource

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/frontpage"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// Front matter of the source-faithful writer: the title, the authors as LaTeX prints them (names
// with their superscript marks, one numbered affiliation list, and the authors' notes on the
// authors), the blocks they replace, and the abstract's own heading.

type frontMatterData struct {
	title          string
	abstractBlocks []string
	authors        []authorInfo
}

type authorInfo struct {
	name         string
	affiliations []string
	emails       []string
	// marks: the printed affiliation marks this author's name carries, in order, taken from the
	// author blocks where the model prints them (nil when it prints none there).
	marks []markPart
	// its notes, in the order the author blocks call them.
	notes []*paperdoc.Node
}

// altaffilNote: one numbered affiliation note (\altaffiltext, papers/0220) the model set as a
// body paragraph: its printed number and its spans.
type altaffilNote struct {
	owner  string
	number string
	spans  []*paperdoc.Span
}

func (e *exporter) indexFrontmatter() {
	front := decodeFrontmatter(e.document)
	e.abstractBlocks = front.abstractBlocks
	e.frontBlocks = []string{}
	for _, id := range e.node(e.document.Root).Children {
		if e.node(id).Type == "section" {
			break
		}
		e.frontBlocks = append(e.frontBlocks, id)
	}
	e.titleBlocks = e.findTitleBlocks(comparableText(front.title))
	for _, id := range e.titleBlocks {
		e.consumed[id] = true
	}
	for _, id := range e.frontBlocks {
		if abstractHeading.MatchString(strip(plain(e.node(id)))) {
			if len(e.abstractBlocks) > 0 {
				e.consumed[id] = true
				e.abstractHeadingBlock = id
			}
			break
		}
	}
	e.indexAuthors(front.authors)
	e.indexAbstractTitle()
	e.indexFrontNotices()
	e.indexAltaffilNotes()
}

// findTitleBlocks: the title as one front block, or a few consecutive ones (a title broken
// over lines).
func (e *exporter) findTitleBlocks(title string) []string {
	if title == "" {
		return []string{}
	}
	for width := 1; width <= 3; width++ {
		for start := 0; start+width <= len(e.frontBlocks); start++ {
			run := e.frontBlocks[start : start+width]
			var joined strings.Builder
			for _, id := range run {
				joined.WriteString(e.textWithMath(e.node(id).Content))
			}
			if comparableText(joined.String()) == title {
				return slices.Clone(run)
			}
		}
	}
	return []string{}
}

// indexAuthors: the blocks printing the authors (names, affiliations, emails, "and" and
// affiliation marks, nothing else) give way to an author block written from the front matter.
// Past a name block and before the abstract, a paragraph of only front-matter words with real
// evidence (a name, affiliation or address word of the authors) is the authors' too: affiliations
// or an e-mail line. The abstract ends the author blocks; nothing but a paragraph is consumed there.
func (e *exporter) indexAuthors(authors []authorInfo) {
	known, names := authorVocabulary(authors)
	e.authors = authors
	e.authorBlocks = []string{}
	seenName := false
	inFront := true
	for _, id := range e.frontBlocks {
		if slices.Contains(e.abstractBlocks, id) || id == e.abstractHeadingBlock {
			inFront = false
		}
		if slices.Contains(e.titleBlocks, id) || slices.Contains(e.abstractBlocks, id) || id == e.abstractHeadingBlock {
			continue
		}
		node := e.node(id)
		all, shared, evidence := classifyWords(blockWords(node), known, names)
		follows := seenName && inFront && all && evidence && node.Type == "paragraph" && e.shortMath(node)
		if (all && shared) || follows {
			e.authorBlocks = append(e.authorBlocks, id)
			e.consumed[id] = true
			seenName = seenName || shared
		}
	}
	e.perAuthor = e.detectPerAuthor()
	e.indexAuthorMarks()
	e.indexAuthorNotes()
	e.indexEmailLines()
}

// detectPerAuthor: each author's affiliation lines stand between their own name and the next
// author's in the author blocks (IEEEtran's \IEEEauthorblockA, acmart's per-author blocks), so
// each author prints with their own block. A shared affiliation list stands after all the names:
// then an author's lines do not precede the next name, and this is false.
func (e *exporter) detectPerAuthor() bool {
	if len(e.authors) < 2 {
		return false
	}
	var flatBuilder strings.Builder
	for _, item := range e.authorItems() {
		if item.kind == "text" {
			flatBuilder.WriteString(comparableText(item.text))
		}
	}
	flat := flatBuilder.String()
	type span2 struct{ start, end int }
	positions := []span2{}
	from := 0
	for _, author := range e.authors {
		name := comparableText(author.name)
		if name == "" {
			return false
		}
		at := strings.Index(flat[from:], name)
		if at < 0 {
			return false
		}
		start := from + at
		positions = append(positions, span2{start, start + len(name)})
		from = start + len(name)
	}
	for index := 0; index+1 < len(positions); index++ {
		segment := flat[positions[index].end:positions[index+1].start]
		found := false
		for _, affiliation := range e.authors[index].affiliations {
			if text := comparableText(affiliation); text != "" && strings.Contains(segment, text) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// authorVocabulary: the front-matter words (names, affiliations, addresses, the "e-mail" label)
// and the words of the names alone.
func authorVocabulary(authors []authorInfo) (known map[string]bool, names []string) {
	vocabulary := []string{}
	for _, author := range authors {
		vocabulary = append(vocabulary, author.name)
		vocabulary = append(vocabulary, author.affiliations...)
		vocabulary = append(vocabulary, author.emails...)
		names = append(names, wordPattern.FindAllString(downcase(author.name), -1)...)
	}
	known = map[string]bool{"and": true, "e": true, "mail": true, "email": true}
	for _, word := range wordPattern.FindAllString(downcase(strings.Join(vocabulary, " ")), -1) {
		known[word] = true
	}
	return known, names
}

// classifyWords: all words are front-matter words (or one letter or number: a mark), some word is
// a name word (shared), and some word of two or more letters is known beyond the generic
// connectives (evidence).
func classifyWords(words []string, known map[string]bool, names []string) (all, shared, evidence bool) {
	all = len(words) > 0
	generic := map[string]bool{"and": true, "e": true, "mail": true, "email": true}
	for _, word := range words {
		all = all && (known[word] || authorWord.MatchString(word))
		shared = shared || slices.Contains(names, word)
		evidence = evidence || (known[word] && !generic[word] && len([]rune(word)) > 1)
	}
	return all, shared, evidence
}

// shortMath: a front paragraph's math spans are marks (at most three characters): a formula is
// body text, never an author line.
func (e *exporter) shortMath(node *paperdoc.Node) bool {
	for _, span := range blockSpans(node) {
		if span.Type == "math" && len([]rune(strip(e.mathText(span)))) > 3 {
			return false
		}
	}
	return true
}

// indexAuthorNotes: a note no author's block calls after a name (a corresponding-author note
// called at the very end of a long author list) goes to the last author; a note the author
// blocks call but no name precedes (the affiliation sentence of an IEEEtran \thanks) belongs to
// the first author, whose footnote prints it once.
func (e *exporter) indexAuthorNotes() {
	called := map[string]bool{}
	for _, author := range e.authors {
		for _, note := range author.notes {
			called[note.ID] = true
		}
	}
	if len(e.authors) == 0 {
		return
	}
	for _, id := range e.document.NoteOrder {
		if called[id] || !e.inAuthorBlocks(e.node(id)) {
			continue
		}
		target := &e.authors[0]
		if e.calledAfterName(e.node(id)) {
			target = &e.authors[len(e.authors)-1]
		}
		target.notes = append(target.notes, e.node(id))
		called[id] = true
	}
}

// calledAfterName: the note is called after some text (a name) in its author block, not first.
func (e *exporter) calledAfterName(note *paperdoc.Node) bool {
	for _, id := range e.authorBlocks {
		seenText := false
		for _, span := range blockSpans(e.node(id)) {
			if span.Type == "text" && strip(ptrText(span.Text)) != "" {
				seenText = true
			}
			if span.Type == "note_reference" && ptrText(span.Target) == note.ID {
				return seenText
			}
		}
	}
	return false
}

// inAuthorBlocks: the note is called from an author block (a note_reference span there).
func (e *exporter) inAuthorBlocks(note *paperdoc.Node) bool {
	for _, id := range e.authorBlocks {
		for _, span := range blockSpans(e.node(id)) {
			if span.Type == "note_reference" && ptrText(span.Target) == note.ID {
				return true
			}
		}
	}
	return false
}

func blockWords(node *paperdoc.Node) []string {
	texts := []string{}
	for _, item := range blockSpans(node) {
		if item.Type == "text" {
			texts = append(texts, ptrText(item.Text))
		}
	}
	return wordPattern.FindAllString(downcase(strings.Join(texts, " ")), -1)
}

func comparableText(text string) string {
	var builder strings.Builder
	for _, char := range downcase(text) {
		if letterOrNumber(char) {
			builder.WriteRune(char)
		}
	}
	return builder.String()
}

// indexAbstractTitle: whether the abstract prints its title, and as what. The title is what the
// abstract's first block prints where a heading stands (its own block, or its first words as a
// run-in); an abstract whose first block starts with its text (a class that prints no title)
// prints none, and the template's is suppressed.
func (e *exporter) indexAbstractTitle() {
	e.abstractTitle = ""
	e.abstractRunIn = false
	if len(e.abstractBlocks) == 0 {
		return
	}
	e.abstractBodySize, _ = e.dominantAbstractSize()
	if e.abstractHeadingBlock != "" {
		e.abstractTitle = strip(plain(e.node(e.abstractHeadingBlock)))
		return
	}
	first := e.node(e.abstractBlocks[0])
	spans := blockSpans(first)
	var joined strings.Builder
	for _, span := range spans {
		if span.Type != "text" {
			break
		}
		joined.WriteString(ptrText(span.Text))
	}
	runes := []rune(joined.String())
	pos := 0
	for pos < len(runes) && isSpace(runes[pos]) {
		pos++
	}
	matched := abstractRunIn.FindString(string(runes[pos:]))
	if matched == "" {
		return
	}
	e.abstractTitle = strings.TrimRight(matched, " .:—–")
	// The run-in word stays in the first block, with its recorded spans (and the punctuation the
	// model split into the next span): the class prints it in the paragraph's first line, so no
	// heading line of its own is written.
	e.abstractRunIn = true
}

// dominantAbstractSize: the size (pt) the abstract's own text spans mostly carry, the heading
// block excluded (its size is its own).
func (e *exporter) dominantAbstractSize() (float64, bool) {
	spans := []*paperdoc.Span{}
	for _, id := range e.abstractBlocks {
		if id == e.abstractHeadingBlock {
			continue
		}
		spans = append(spans, blockSpans(e.node(id))...)
	}
	return dominantSizePt(spans)
}

// dominantSizePt: the most-carried recorded span size in pt and its share of the text runes;
// no span records a size, or none carries text, gives no size.
func dominantSizePt(spans []*paperdoc.Span) (float64, bool) {
	counts := map[int64]int{}
	total, best := 0, 0
	var bestSize int64
	for _, span := range spans {
		if span.Type != "text" || span.Style == nil || span.Style.SizeSP == nil {
			continue
		}
		runes := size(ptrText(span.Text))
		total += runes
		counts[*span.Style.SizeSP] += runes
		if counts[*span.Style.SizeSP] > best {
			best, bestSize = counts[*span.Style.SizeSP], *span.Style.SizeSP
		}
	}
	if total == 0 {
		return 0, false
	}
	return float64(bestSize) / 65536, true
}

// ptText formats a recorded size as a Typst length ("9pt", "10.9pt").
func ptText(pt float64) string {
	return strconv.FormatFloat(math.Round(pt*100)/100, 'f', -1, 64) + "pt"
}

// frontSmallPrintSize: the recorded size of front small print before the first numbered heading
// (an acmart "ACM Reference Format:" block: its label and citation at 8pt), when one size carries
// at least four fifths of the paragraph's text. The abstract itself is sized by its wrapper.
func (e *exporter) frontSmallPrintSize(node *paperdoc.Node) (float64, bool) {
	if e.document == nil || slices.Contains(e.abstractBlocks, node.ID) {
		return 0, false
	}
	order := e.document.BlockOrder
	if len(order) == 0 {
		order = e.document.MainBlockOrder
	}
	index := slices.Index(order, node.ID)
	if index < 0 || index >= e.firstNumberedHeading(order) {
		return 0, false
	}
	pt, ok := dominantSizePt(blockSpans(node))
	if !ok || !e.belowBodySize(pt) {
		return 0, false
	}
	total, best := 0, 0
	counts := map[int64]int{}
	for _, span := range blockSpans(node) {
		if span.Type != "text" {
			continue
		}
		runes := size(ptrText(span.Text))
		total += runes
		if span.Style != nil && span.Style.SizeSP != nil {
			sp := *span.Style.SizeSP
			counts[sp] += runes
			if counts[sp] > best {
				best = counts[sp]
			}
		}
	}
	if total == 0 || best*5 < total*4 {
		return 0, false
	}
	return pt, true
}

// smallPrint: a block-level front paragraph at a recorded small size, set in a scoped size rule.
// Only block-order paragraphs come here: a footnote or caption paragraph sits in its own
// container, whose size Typst sets.
func (e *exporter) smallPrint(node *paperdoc.Node, text string) string {
	if pt, ok := e.frontSmallPrintSize(node); ok && e.noteDepth == 0 && text != "" && !e.algorithmParagraph(node) {
		return "#block[#set text(size: " + ptText(pt) + ")\n" + text + "]"
	}
	return text
}

// belowBodySize: a recorded size clearly under the document's own base size (the page setup's
// normalsize), the only size a front paragraph needs its own #set for.
func (e *exporter) belowBodySize(pt float64) bool {
	base := e.page.textSize
	if base <= 0 {
		base = documentTextSize(e.document)
	}
	if base <= 0 {
		base = defaultTextSizePt
	}
	return pt < base-0.4
}

// firstNumberedHeading: the block-order index of the first numbered heading, len(order) when none.
func (e *exporter) firstNumberedHeading(order []string) int {
	if e.frontCutoffSet {
		return e.frontCutoff
	}
	e.frontCutoff, e.frontCutoffSet = len(order), true
	for index, id := range order {
		if info := e.headingInfo[id]; info != nil && info.number != nil {
			e.frontCutoff = index
			break
		}
	}
	return e.frontCutoff
}

// frontMatter: the title (with a note it itself calls as its footnotes), the authors, and the
// notes no text calls. A note an author block called is written on its author, not again here.
func (e *exporter) frontMatter() string {
	// The title is written first: a note it calls (Beamer's \title{…\footnote{…}}) is written
	// there. The authors come next: their notes are written on the names, before any uncalled
	// note, so the notes' order follows the text.
	titleLines := []string{}
	for _, id := range e.titleBlocks {
		node := e.node(id)
		titleLines = append(titleLines, strip(e.inline(node.Content, node.ID, 0)))
	}
	title := strings.Join(titleLines, " ")
	authors, hasAuthors := e.authorBlock()
	var notes strings.Builder
	for _, id := range e.document.NoteOrder {
		if !e.footnotesWritten[id] && !e.authorNoteWritten(id) {
			notes.WriteString(e.footnote(e.node(id)))
		}
	}
	parts := []string{}
	if len(e.titleBlocks) > 0 {
		parts = append(parts, "#align(center, text(size: 17pt, strong["+title+notes.String()+"]))")
	} else if notes.Len() > 0 {
		parts = append(parts, notes.String())
	}
	for _, id := range e.frontNotices {
		if notice := e.smallPrint(e.node(id), e.paragraph(e.node(id))); notice != "" {
			parts = append(parts, notice)
		}
	}
	if hasAuthors {
		parts = append(parts, authors)
	}
	if len(e.altaffilNotes) > 0 {
		// The numbered affiliation notes as LaTeX prints them at the foot of the title
		// page, as a small-print block here: they are not notes of the text, and the
		// counts check reads footnote elements only (papers/0220 counts 3 there).
		lines := make([]string, len(e.altaffilNotes))
		for index, note := range e.altaffilNotes {
			lines[index] = escape(note.number) + " " + strip(e.inline(note.spans, note.owner, 0))
		}
		parts = append(parts, strings.Join(lines, ` \ `))
	}
	if len(e.titleBlocks) == 0 && notes.Len() > 0 && !hasAuthors {
		return notes.String()
	}
	return strings.Join(parts, "\n\n")
}

// licenceBlock: the page-1 licence/permission block an acmart class prints at the foot of the
// first column (papers4/0958, papers/0007), read from the recorded page decorations (source
// "acmart-copyright", page 1: the licence words, the venue line and the copyright/ISBN line, in
// that printed order). It is no node of the model, so without this it printed nowhere. Placed at
// the foot of page 1's column (the whole page in one column), at the size its runs record;
// nothing when no such decoration stands, or the model's own text already prints it.
func (e *exporter) licenceBlock() string {
	rows := e.copyrightDecorations()
	if len(rows) == 0 {
		return ""
	}
	texts := make([]string, 0, len(rows))
	kept := rows[:0:0]
	for _, row := range rows {
		// Each row on its own: a venue line the model already prints must not stand twice.
		if text := strip(row.Text); !e.decorationTextPrinted(text) {
			texts = append(texts, text)
			kept = append(kept, row)
		}
	}
	joined := strings.Join(texts, " ")
	if joined == "" {
		return ""
	}
	rows = kept
	body := escape(joined)
	if pt, ok := decorationSizePt(rows); ok {
		body = "#block[#set text(size: " + ptText(pt) + ")\n" + body + "]"
	}
	place := "#place(bottom, float: true"
	if e.page.columns > 1 {
		place += ", scope: \"column\""
	}
	return place + ")[" + body + "]"
}

// copyrightDecorations: the page-1 acmart-copyright decorations, front matter's or the
// standalone page decorations', in printed order, each text once. The typed fields are not
// populated on a document read from its stored record, so the raw record's rows are read too.
func (e *exporter) copyrightDecorations() []frontpage.Decoration {
	rows := []frontpage.Decoration{}
	seen := map[string]bool{}
	add := func(list []frontpage.Decoration) {
		for _, row := range list {
			if row.Page == 1 && row.Source == "acmart-copyright" && strip(row.Text) != "" && !seen[row.Text] {
				seen[row.Text] = true
				rows = append(rows, row)
			}
		}
	}
	if e.document != nil {
		if e.document.Frontmatter != nil {
			add(e.document.Frontmatter.Decorations)
		}
		add(e.document.PageDecorations)
	}
	if raw, ok := e.rawDocument()["page_decorations"]; ok {
		add(frontpage.PreviewDecorationRecords(raw))
	}
	if front, ok := e.rawDocument()["frontmatter"].(map[string]any); ok {
		if decorations, present := front["decorations"]; present {
			add(frontpage.PreviewDecorationRecords(decorations))
		}
	}
	return rows
}

// decorationSizePt: the size (pt) the decorations' runs mostly carry, when they record one.
func decorationSizePt(rows []frontpage.Decoration) (float64, bool) {
	counts := map[int64]int{}
	best, total := 0, 0
	var bestSize int64
	for _, row := range rows {
		for _, run := range row.Runs {
			if run.Style == nil || run.Style.SizeSP <= 0 {
				continue
			}
			runes := size(run.Text)
			total += runes
			sp := run.Style.SizeSP
			counts[sp] += runes
			if counts[sp] > best {
				best, bestSize = counts[sp], sp
			}
		}
	}
	if total == 0 {
		return 0, false
	}
	return float64(bestSize) / 65536, true
}

// decorationTextPrinted: the licence text already stands in the model's own text (a footnote
// or block prints it), so printing it again would duplicate it.
func (e *exporter) decorationTextPrinted(text string) bool {
	needle := comparableText(text)
	if needle == "" {
		return false
	}
	for _, id := range e.sortedIDs() {
		if strings.Contains(comparableText(plain(e.node(id))), needle) {
			return true
		}
	}
	return false
}

// authorNoteWritten: the note a generated author line prints (its footnote is written there).
func (e *exporter) authorNoteWritten(id string) bool {
	for _, author := range e.authors {
		for _, note := range author.notes {
			if note.ID == id {
				return true
			}
		}
	}
	return false
}

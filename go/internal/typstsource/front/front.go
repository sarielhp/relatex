// Package front writes the Typst writer's front matter: the title, authors, affiliations, addresses and notices.
package front

import (
	"regexp"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/frontpage"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

// Front matter of the source-faithful writer: the title, the authors as LaTeX prints them (names
// with their superscript marks, one numbered affiliation list, and the authors' notes on the
// authors), the blocks they replace, and the abstract's own heading.

var (
	abstractHeading = regexp.MustCompile(`(?i)\A(?:abstract|ABSTRACT)[.:]?\z`)
	// abstractRunIn: an abstract's run-in title ("Abstract—…", "Abstract: …") at its first words.
	abstractRunIn = regexp.MustCompile(`(?i)\AAbstract[.:—–]?\s*`)
	authorWord    = regexp.MustCompile(`\A(?:[0-9]+|\p{L})\z`)
)

// frontState is the front matter's state (decision 204): the construct owns it and installs it as ctx.Front; the
// rest of the writer reads it through core.FrontMatter.
type frontState struct {
	abstractBlocks []string
	// abstractHeadingBlock: the block that prints the abstract's title alone (consumed by the
	// template's title); abstractTitle: the title the abstract prints, "" for none.
	abstractHeadingBlock string
	abstractTitle        string
	frontBlocks          []string
	titleBlocks          []string
	authors              []AuthorInfo
	authorBlocks         []string
	perAuthor            bool                              // each author's affiliation lines follow their own name in the author blocks
	emailLines           map[string]bool                   // front or first-section paragraphs that only print an author's address
	emailBlocks          []string                          // of these, the paragraphs that are no author block, in document order
	emailMarks           map[string][]markPart             // the marks that stood before an address, by address
	trailingMarks        map[string][]markPart             // the marks printed after an affiliation, cached (frontaffiltrail.go)
	trailingNotes        map[string]*paperdoc.Node         // the notes called after an affiliation, cached with them
	preTitleNotices      []string                          // short front paragraphs before the title blocks (e.g. AASTeX Draft version, A&A header)
	frontNotices         []string                          // short front paragraphs between the title blocks and the author blocks
	spanningRows         [][][]string                      // the first paragraphs, set across two columns, of a front matter without a title (frontspanning.go)
	inMiddle             map[string]bool                   // the paragraphs before the first section whose first line page 1 has in its middle (InMiddle)
	authorNotices        []string                          // short front paragraphs between the author blocks and the abstract, in two columns
	placedNotes          map[*paperdoc.Span]*paperdoc.Node // notes the model has no call of, by the span of an author block they are called after
	altaffilNotes        []altaffilNote                    // numbered affiliation notes the model set as a body paragraph (papers/0220)
	// abstractRunIn: the abstract's title is its first words, printed run-in with their own spans;
	// abstractBodySize: the abstract's recorded size in pt (0 when no span records one);
	// beforeHeadings: the blocks before the first numbered heading, once computed.
	abstractRunIn    bool
	abstractBodySize float64
	beforeHeadings   map[string]bool
}

func (s *frontState) AbstractBlocks() []string     { return s.abstractBlocks }
func (s *frontState) FrontBlocks() []string        { return s.frontBlocks }
func (s *frontState) AbstractBodySize() float64    { return s.abstractBodySize }
func (s *frontState) AbstractHeadingBlock() string { return s.abstractHeadingBlock }
func (s *frontState) AbstractRunIn() bool          { return s.abstractRunIn }
func (s *frontState) EmailLine(id string) bool     { return s.emailLines[id] }
func (s *frontState) PrintsTitleOrAuthors() bool   { return len(s.titleBlocks) > 0 || len(s.authors) > 0 }

// fm is the front matter's own state, installed as ctx.Front when first used.
func fm(ctx *core.Ctx) *frontState {
	if state, ok := ctx.Front.(*frontState); ok {
		return state
	}
	state := &frontState{}
	ctx.Front = state
	return state
}

// MatterData is the front matter decoded from the document: the title, its abstract blocks and its authors.
type MatterData struct {
	Title          string
	TitleBlocks    []string
	AbstractBlocks []string
	Authors        []AuthorInfo
}

// AuthorInfo is one decoded author: name, affiliations and addresses.
type AuthorInfo struct {
	Name         string
	Affiliations []string
	Emails       []string
	// parts: the marks, inline images and called notes the model prints after this author's name
	// in the author blocks, in their recorded order (an image may stand before the marks, as
	// AASTeX's \orcidlink prints it).
	parts []authorPart
	// notes: the notes this author calls (also in parts), for note ownership and address checks.
	notes []*paperdoc.Node
}

// addAuthorNote: append a note to the author's printed parts and their note index; an
// uncalled note found later prints after the recorded parts.
func addAuthorNote(author *AuthorInfo, note *paperdoc.Node) {
	author.notes = append(author.notes, note)
	author.parts = append(author.parts, authorPart{kind: "note", note: note})
}

// altaffilNote: one numbered affiliation note (\altaffiltext, papers/0220) the model set as a
// body paragraph: its printed number and its spans.
type altaffilNote struct {
	owner  string
	number string
	spans  []*paperdoc.Span
}

// IndexFrontmatter indexes the front matter into the Ctx's front state: the blocks the title and
// authors replace, the abstract's title, the notices and the numbered affiliation notes.
func IndexFrontmatter(ctx *core.Ctx, front MatterData) {
	fm(ctx).abstractBlocks = front.AbstractBlocks
	fm(ctx).frontBlocks = []string{}
	sections := false
	for _, id := range ctx.Node(ctx.Doc.Document.Root).Children {
		if sections = ctx.Node(id).Type == "section"; sections {
			break
		}
		fm(ctx).frontBlocks = append(fm(ctx).frontBlocks, id)
	}
	if fm(ctx).titleBlocks = front.TitleBlocks; len(front.TitleBlocks) == 0 {
		fm(ctx).titleBlocks = findTitleBlocks(ctx, markup.ComparableText(front.Title))
	}
	if !sections {
		fm(ctx).frontBlocks = fm(ctx).frontBlocks[:bodyStart(ctx)]
	}
	for _, id := range fm(ctx).titleBlocks {
		ctx.Consume(id)
	}
	for _, id := range fm(ctx).frontBlocks {
		if abstractHeading.MatchString(strtext.Strip(markup.Plain(ctx.Node(id)))) {
			if len(fm(ctx).abstractBlocks) > 0 {
				ctx.Consume(id)
				fm(ctx).abstractHeadingBlock = id
			}
			break
		}
	}
	indexAuthors(ctx, front.Authors)
	indexAbstractTitle(ctx)
	indexFrontNotices(ctx)
	indexAltaffilNotes(ctx)
}

// LongestTitleLine is the most words a line of the title page has; a longer paragraph is running text.
const LongestTitleLine = 40

// numberedHead: a paragraph that opens as a section's number does ("3 Catastrophes").
var numberedHead = regexp.MustCompile(`^(?:\d+|[IVX]+)\.?\s+\p{L}`)

// bodyStart: where the title page of a document without sections ends (a letter, or headings that are only lines set in
// a large font, papers5/1441): at the first block after its abstract, or else its title, that is no paragraph or
// a long one, with the numbered line that heads it. All its short lines would be lines of the title page otherwise.
// One without title and abstract has no title page.
func bodyStart(ctx *core.Ctx) int {
	blocks, from := fm(ctx).frontBlocks, 0
	for _, known := range [][]string{fm(ctx).titleBlocks, fm(ctx).abstractBlocks} {
		for _, id := range known {
			from = max(from, slices.Index(blocks, id)+1)
		}
	}
	if from == 0 {
		return 0
	}
	for index := from; index < len(blocks); index++ {
		node := ctx.Node(blocks[index])
		if node.Type == "paragraph" && len(strtext.Fields(markup.Plain(node))) <= LongestTitleLine {
			continue
		}
		if index > from && numberedHead.MatchString(strtext.Strip(markup.Plain(ctx.Node(blocks[index-1])))) {
			index--
		}
		return index
	}
	return len(blocks)
}

// findTitleBlocks: the title as one front block, or a few consecutive ones (a title broken
// over lines).
func findTitleBlocks(ctx *core.Ctx, title string) []string {
	if title == "" {
		return []string{}
	}
	for width := 1; width <= 3; width++ {
		for start := 0; start+width <= len(fm(ctx).frontBlocks); start++ {
			run := fm(ctx).frontBlocks[start : start+width]
			var joined strings.Builder
			for _, id := range run {
				joined.WriteString(ctx.TextWithMath(ctx.Node(id).Content))
			}
			if markup.ComparableText(joined.String()) == title {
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
// or an e-mail line. The abstract ends the author blocks; nothing but a paragraph is consumed there. A paragraph
// between title and abstract that prints every author's name is the authors' whatever else it holds: addresses the
// front matter lacks (papers3/0781), IEEEtran's "1st" before each name (papers5/1206); recordedAuthors keeps those.
// Past the abstract, names already printed are another title's, such as a supplement's, and stay there (papers3/0786), as does a table.
func indexAuthors(ctx *core.Ctx, authors []AuthorInfo) {
	known, names := authorVocabulary(authors)
	fm(ctx).authors = authors
	fm(ctx).authorBlocks = []string{}
	seenName := false
	inFront := true
	for _, id := range fm(ctx).frontBlocks {
		if slices.Contains(fm(ctx).abstractBlocks, id) || id == fm(ctx).abstractHeadingBlock {
			inFront = false
		}
		if slices.Contains(fm(ctx).titleBlocks, id) || slices.Contains(fm(ctx).abstractBlocks, id) || id == fm(ctx).abstractHeadingBlock {
			continue
		}
		node := ctx.Node(id)
		all, shared, evidence := classifyWords(blockWords(node), known, names)
		follows := seenName && inFront && all && evidence && node.Type == "paragraph" && shortMath(ctx, node)
		if (all && shared && (inFront || !namesPrinted(ctx, node) && !(seenName && holdsGrid(node)))) || follows || inFront && namesEveryAuthor(ctx, node) {
			fm(ctx).authorBlocks = append(fm(ctx).authorBlocks, id)
			ctx.Consume(id)
			seenName = seenName || shared
		}
	}
	fm(ctx).authorBlocks = withBlocksBetween(ctx, fm(ctx).authorBlocks)
	fm(ctx).perAuthor = detectPerAuthor(ctx)
	indexAuthorMarks(ctx)
	indexAuthorNotes(ctx)
	indexEmailLines(ctx)
}

// namesPrinted: the author blocks so far print every author the block names.
func namesPrinted(ctx *core.Ctx, node *paperdoc.Node) bool {
	var printed strings.Builder
	for _, id := range fm(ctx).authorBlocks {
		printed.WriteString(markup.ComparableText(remainingText(markup.BlockSpans(ctx.Node(id)))))
	}
	text := markup.ComparableText(remainingText(markup.BlockSpans(node)))
	named := false
	for _, author := range fm(ctx).authors {
		name := markup.ComparableText(author.Name)
		if name == "" || !strings.Contains(text, name) {
			continue
		}
		if !strings.Contains(printed.String(), name) {
			return false
		}
		named = true
	}
	return named
}

// namesEveryAuthor: a paragraph after the title that prints the names of all the authors, two or more, in order.
func namesEveryAuthor(ctx *core.Ctx, node *paperdoc.Node) bool {
	title, authors := fm(ctx).titleBlocks, fm(ctx).authors
	if len(title) == 0 || len(authors) < 2 || node.Type != "paragraph" ||
		slices.Index(fm(ctx).frontBlocks, node.ID) < slices.Index(fm(ctx).frontBlocks, title[0]) {
		return false
	}
	text := markup.ComparableText(remainingText(markup.BlockSpans(node)))
	for _, author := range authors {
		name := markup.ComparableText(author.Name)
		_, after, found := strings.Cut(text, name)
		if name == "" || !found {
			return false
		}
		text = after
	}
	return true
}

// detectPerAuthor: each author's affiliation lines stand between their own name and the next
// author's in the author blocks (IEEEtran's \IEEEauthorblockA, acmart's per-author blocks), so
// each author prints with their own block. A shared affiliation list stands after all the names:
// then an author's lines do not precede the next name, and this is false.
func detectPerAuthor(ctx *core.Ctx) bool {
	if len(fm(ctx).authors) < 2 {
		return false
	}
	var flatBuilder strings.Builder
	for _, item := range authorItems(ctx) {
		if item.kind == "text" {
			flatBuilder.WriteString(markup.ComparableText(item.text))
		}
	}
	flat := flatBuilder.String()
	type span2 struct{ start, end int }
	positions := []span2{}
	from := 0
	for _, author := range fm(ctx).authors {
		name := markup.ComparableText(author.Name)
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
		for _, affiliation := range fm(ctx).authors[index].Affiliations {
			if text := markup.ComparableText(affiliation); text != "" && strings.Contains(segment, text) {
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
func authorVocabulary(authors []AuthorInfo) (known map[string]bool, names []string) {
	vocabulary := []string{}
	for _, author := range authors {
		vocabulary = append(vocabulary, author.Name)
		vocabulary = append(vocabulary, author.Affiliations...)
		vocabulary = append(vocabulary, author.Emails...)
		names = append(names, markup.WordPattern.FindAllString(strtext.Downcase(author.Name), -1)...)
	}
	known = map[string]bool{"and": true, "e": true, "mail": true, "email": true}
	for _, word := range markup.WordPattern.FindAllString(strtext.Downcase(strings.Join(vocabulary, " ")), -1) {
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
func shortMath(ctx *core.Ctx, node *paperdoc.Node) bool {
	for _, span := range markup.BlockSpans(node) {
		if span.Type == "math" && !isRoleMark(ctx, span) && len([]rune(strtext.Strip(ctx.MathText(span)))) > 3 {
			return false
		}
	}
	return true
}

// indexAuthorNotes: a note no author's block calls after a name (a corresponding-author note
// called at the very end of a long author list) goes to the last author; a note the author
// blocks call but no name precedes (the affiliation sentence of an IEEEtran \thanks) belongs to
// the first author, whose footnote prints it once. A note no text calls is the author's whose name the page prints
// its symbol after.
func indexAuthorNotes(ctx *core.Ctx) {
	called := map[string]bool{}
	for _, author := range fm(ctx).authors {
		for _, note := range author.notes {
			called[note.ID] = true
		}
	}
	if len(fm(ctx).authors) == 0 {
		return
	}
	for _, id := range ctx.Doc.Document.NoteOrder {
		if called[id] || !inAuthorBlocks(ctx, ctx.Node(id)) || trailsAffiliation(ctx, ctx.Node(id)) {
			continue
		}
		target := &fm(ctx).authors[0]
		if calledAfterName(ctx, ctx.Node(id)) {
			target = &fm(ctx).authors[len(fm(ctx).authors)-1]
		}
		addAuthorNote(target, ctx.Node(id))
		called[id] = true
	}
	indexUncalledNotes(ctx, called)
}

// calledAfterName: the note is called after some text (a name) in its author block, not first.
func calledAfterName(ctx *core.Ctx, note *paperdoc.Node) bool {
	for _, id := range fm(ctx).authorBlocks {
		seenText := false
		for _, span := range markup.BlockSpans(ctx.Node(id)) {
			if span.Type == "text" && strtext.Strip(strtext.PtrText(span.Text)) != "" {
				seenText = true
			}
			if span.Type == "note_reference" && strtext.PtrText(span.Target) == note.ID {
				return seenText
			}
		}
	}
	return false
}

// inAuthorBlocks: the note is called from an author block (a note_reference span there).
func inAuthorBlocks(ctx *core.Ctx, note *paperdoc.Node) bool {
	return calledFrom(ctx, fm(ctx).authorBlocks, note)
}

// calledFrom: the note is called from one of the blocks.
func calledFrom(ctx *core.Ctx, blocks []string, note *paperdoc.Node) bool {
	for _, id := range blocks {
		for _, span := range markup.BlockSpans(ctx.Node(id)) {
			if span.Type == "note_reference" && strtext.PtrText(span.Target) == note.ID {
				return true
			}
		}
	}
	return false
}

func blockWords(node *paperdoc.Node) []string {
	texts := []string{}
	for _, item := range markup.BlockSpans(node) {
		if item.Type == "text" {
			texts = append(texts, strtext.PtrText(item.Text))
		}
	}
	return markup.WordPattern.FindAllString(strtext.Downcase(strings.Join(texts, " ")), -1)
}

// indexAbstractTitle: whether the abstract prints its title, and as what. The title is what the
// abstract's first block prints where a heading stands (its own block, or its first words as a
// run-in); an abstract whose first block starts with its text (a class that prints no title)
// prints none, and the template's is suppressed.
func indexAbstractTitle(ctx *core.Ctx) {
	fm(ctx).abstractTitle = ""
	fm(ctx).abstractRunIn = false
	if len(fm(ctx).abstractBlocks) == 0 {
		return
	}
	fm(ctx).abstractBodySize, _ = dominantAbstractSize(ctx)
	if fm(ctx).abstractHeadingBlock != "" {
		fm(ctx).abstractTitle = strtext.Strip(markup.Plain(ctx.Node(fm(ctx).abstractHeadingBlock)))
		return
	}
	first := ctx.Node(fm(ctx).abstractBlocks[0])
	spans := markup.BlockSpans(first)
	var joined strings.Builder
	for _, span := range spans {
		if span.Type != "text" {
			break
		}
		joined.WriteString(strtext.PtrText(span.Text))
	}
	runes := []rune(joined.String())
	pos := 0
	for pos < len(runes) && strtext.IsSpace(runes[pos]) {
		pos++
	}
	matched := abstractRunIn.FindString(string(runes[pos:]))
	if matched == "" {
		return
	}
	fm(ctx).abstractTitle = strings.TrimRight(matched, " .:—–")
	// The run-in word stays in the first block, with its recorded spans (and the punctuation the
	// model split into the next span): the class prints it in the paragraph's first line, so no
	// heading line of its own is written.
	fm(ctx).abstractRunIn = true
}

// dominantAbstractSize: the size (pt) the abstract's own text spans mostly carry, the heading
// block excluded (its size is its own).
func dominantAbstractSize(ctx *core.Ctx) (float64, bool) {
	spans := []*paperdoc.Span{}
	for _, id := range fm(ctx).abstractBlocks {
		if id == fm(ctx).abstractHeadingBlock {
			continue
		}
		spans = append(spans, markup.BlockSpans(ctx.Node(id))...)
	}
	return DominantSizePt(spans)
}

// beforeHeadings is the blocks before the first numbered heading, all when there is none.
func beforeHeadings(ctx *core.Ctx, order []string) map[string]bool {
	if fm(ctx).beforeHeadings == nil {
		fm(ctx).beforeHeadings = map[string]bool{}
		for _, id := range order {
			if ctx.Headings.Numbered(id) {
				break
			}
			fm(ctx).beforeHeadings[id] = true
		}
	}
	return fm(ctx).beforeHeadings
}

// ofFirstPage reports whether a note no text calls belongs to the front matter: one with a mark, or one LaTeX printed
// on the first page, as it does a \thanks without a mark (papers5/1258).
func ofFirstPage(ctx *core.Ctx, note *paperdoc.Node) bool {
	if core.PrintedMark(note) != "" {
		return true
	}
	return !note.IsMarginpar() && slices.ContainsFunc(note.Children, func(id string) bool {
		pages := ctx.Page.Printed.Of(id)
		return len(pages) > 0 && pages[0] == 1
	})
}

// TrailingNotes writes the notes no text calls that are none of the front matter (Matter): a class's tail note, such
// as aastex's preprint notice, follows the main text, where the model's block order puts it, instead of standing in
// the title as an unmarked footnote.
func TrailingNotes(ctx *core.Ctx, env core.Env) string {
	var out strings.Builder
	for _, id := range ctx.Doc.Document.NoteOrder {
		if ctx.Notes.Written(id) || authorNoteWritten(ctx, id) || ofFirstPage(ctx, ctx.Node(id)) {
			continue
		}
		out.WriteString(ctx.Renderer().Footnote(ctx, ctx.Node(id), env))
	}
	return out.String()
}

// Matter writes the title (with a note it itself calls as its footnotes), the authors, and the
// notes no text calls. A note an author block called is written on its author, not again here.
func Matter(ctx *core.Ctx, env core.Env) string {
	// The title is written first: a note it calls (Beamer's \title{…\footnote{…}}) is written
	// there. The authors come next: their notes are written on the names, before any uncalled
	// note, so the notes' order follows the text.
	titleLines := []string{}
	for _, id := range fm(ctx).titleBlocks {
		node := ctx.Node(id)
		titleLines = append(titleLines, strtext.Strip(ctx.Renderer().Inline(ctx, node.Content, node.ID, 0, env)))
	}
	title := strings.Join(titleLines, " ")
	authors, hasAuthors := authorBlock(ctx, env)
	var notes strings.Builder
	for _, id := range ctx.Doc.Document.NoteOrder {
		if calledFrom(ctx, fm(ctx).authorNotices, ctx.Node(id)) || calledFrom(ctx, spanningBlocks(ctx), ctx.Node(id)) {
			continue // written there, below the authors
		}
		if !ctx.Notes.Written(id) && !authorNoteWritten(ctx, id) && ofFirstPage(ctx, ctx.Node(id)) {
			called := env
			mark := core.PrintedMark(ctx.Node(id))
			called.UncalledNote = mark == "" || !titleCalls(ctx, mark)
			notes.WriteString(ctx.Renderer().Footnote(ctx, ctx.Node(id), called))
		}
	}
	parts := renderFrontNotices(ctx, env, fm(ctx).preTitleNotices)
	if len(fm(ctx).titleBlocks) > 0 {
		// With the room of a display: the paragraphs around it stand as close as lines do.
		parts = append(parts, "#align("+BlockSide(ctx)+", block(above: ltd-room, below: 20pt, text(size: 17pt, strong["+title+notes.String()+"])))")
	} else if notes.Len() > 0 {
		parts = append(parts, notes.String())
	}
	parts = append(parts, renderFrontNotices(ctx, env, fm(ctx).frontNotices)...)
	if hasAuthors {
		parts = append(parts, authors)
	}
	parts = append(parts, renderFrontNotices(ctx, env, fm(ctx).authorNotices)...)
	parts = append(parts, renderSpanning(ctx, env)...)
	if len(fm(ctx).altaffilNotes) > 0 {
		// The numbered affiliation notes as LaTeX prints them at the foot of the title
		// page, as a small-print block here: they are not notes of the text, and the
		// counts check reads footnote elements only (papers/0220 counts 3 there).
		lines := make([]string, len(fm(ctx).altaffilNotes))
		for index, note := range fm(ctx).altaffilNotes {
			lines[index] = strtext.Escape(note.number) + " " + strtext.Strip(ctx.Renderer().Inline(ctx, note.spans, note.owner, 0, env))
		}
		parts = append(parts, strings.Join(lines, ` \ `))
	}
	if len(fm(ctx).titleBlocks) == 0 && notes.Len() > 0 && !hasAuthors && len(fm(ctx).spanningRows) == 0 {
		return notes.String()
	}
	return strings.Join(parts, "\n\n")
}

// LicenceBlock is the page-1 licence/permission block an acmart class prints at the foot of the
// first column (papers4/0958, papers/0007), read from the recorded page decorations (source
// "acmart-copyright", page 1: the licence words, the venue line and the copyright/ISBN line, in
// that printed order). It is no node of the model, so without this it printed nowhere. Placed at
// the foot of page 1's column (the whole page in one column), at the size its runs record;
// nothing when no such decoration stands, or the model's own text already prints it.
func LicenceBlock(ctx *core.Ctx) string {
	rows := copyrightDecorations(ctx)
	if len(rows) == 0 {
		return ""
	}
	texts := make([]string, 0, len(rows))
	kept := rows[:0:0]
	for _, row := range rows {
		// Each row on its own: a venue line the model already prints must not stand twice.
		if text := strtext.Strip(row.Text); !decorationTextPrinted(ctx, text) {
			texts = append(texts, text)
			kept = append(kept, row)
		}
	}
	joined := strings.Join(texts, " ")
	if joined == "" {
		return ""
	}
	rows = kept
	body := strtext.Escape(joined)
	if pt, ok := decorationSizePt(rows); ok {
		body = "#block[#set text(size: " + PtText(pt) + ")\n" + body + "]"
	}
	place := "#place(bottom, float: true"
	if ctx.Page.Columns > 1 {
		place += ", scope: \"column\""
	}
	return place + ")[" + body + "]"
}

// copyrightDecorations: the page-1 acmart-copyright decorations, front matter's or the
// standalone page decorations', in printed order, each text once. The typed fields are not
// populated on a document read from its stored record, so the raw record's rows are read too.
func copyrightDecorations(ctx *core.Ctx) []frontpage.Decoration {
	rows := []frontpage.Decoration{}
	seen := map[string]bool{}
	add := func(list []frontpage.Decoration) {
		for _, row := range list {
			if row.Page == 1 && row.Source == "acmart-copyright" && strtext.Strip(row.Text) != "" && !seen[row.Text] {
				seen[row.Text] = true
				rows = append(rows, row)
			}
		}
	}
	doc := ctx.Doc.Document
	if doc == nil {
		return rows
	}
	if doc.Frontmatter != nil {
		add(doc.Frontmatter.Decorations)
	}
	if raw, ok := doc.FrontmatterRecord(); ok {
		if decorations, present := raw["decorations"]; present {
			add(frontpage.PreviewDecorationRecords(decorations))
		}
	}
	add(doc.PageDecorations)
	if raw, present := doc.Extra["page_decorations"]; present {
		add(frontpage.PreviewDecorationRecords(raw))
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
			runes := strtext.Size(run.Text)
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
func decorationTextPrinted(ctx *core.Ctx, text string) bool {
	needle := markup.ComparableText(text)
	if needle == "" {
		return false
	}
	for _, id := range ctx.SortedIDs() {
		if strings.Contains(markup.ComparableText(markup.Plain(ctx.Node(id))), needle) {
			return true
		}
	}
	return false
}

// authorNoteWritten: the note a generated author line prints (its footnote is written there).
func authorNoteWritten(ctx *core.Ctx, id string) bool {
	for _, author := range fm(ctx).authors {
		for _, note := range author.notes {
			if note.ID == id {
				return true
			}
		}
	}
	return false
}

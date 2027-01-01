package front

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

// The author blocks as recorded (authorrecord.go): what the model's own blocks print, in the PDF's order, against
// which the block rebuilt from the front matter (authorplan.go) is checked, and which print themselves where the
// rebuilt block would lose, add or move something. The front matter keeps names, affiliations and addresses as
// lists: a mark standing where no rule reads it, an affiliation split over two lines, an address printed beside its
// name have no place in them.

// recordedLine: one printed line of the author blocks: its spans and the block they stand in. opens: the line opens
// an entry LaTeX set in a column of its own (a tabular of \and, a column of an author's tabular).
type recordedLine struct {
	owner string
	spans []*paperdoc.Span
	opens bool
}

// recordedGroup: entries standing side by side; a single entry is centred lines.
type recordedGroup [][]recordedLine

// printedWord: a word or a mark symbol as the author blocks and the rebuilt block are compared by it.
var printedWord = regexp.MustCompile(`[\p{L}\p{N}]+|[` + markSymbols + `]`)

// connectives: the words the rebuilt block sets as commas or leaves out: "and" between names, the label of an address.
var connectives = map[string]bool{"and": true, "e": true, "mail": true, "email": true}

// printedText: what an author block prints, for comparing: its words and marks in order, with its notes and images.
type printedText struct{ words []string }

func (printed *printedText) add(text string) {
	for _, word := range printedWord.FindAllString(strtext.Downcase(text), -1) {
		if !connectives[word] {
			printed.words = append(printed.words, word)
		}
	}
}

// reads: the same text in the same order (words fused in one of the two read alike).
func (printed *printedText) reads(other *printedText) bool {
	return strings.Join(printed.words, "") == strings.Join(other.words, "")
}

// holds: every word, mark, note and image of the other is printed at least as often, wherever it stands.
func (printed *printedText) holds(other *printedText) bool {
	counts := map[string]int{}
	for _, word := range printed.words {
		counts[word]++
	}
	for _, word := range other.words {
		if counts[word]--; counts[word] < 0 {
			return false
		}
	}
	return true
}

func (printed *printedText) addMarks(marks []markPart) {
	for _, mark := range marks {
		printed.add(mark.text)
	}
}

func (printed *printedText) addNote(note *paperdoc.Node) {
	if note != nil {
		printed.words = append(printed.words, note.ID)
	}
}

func (printed *printedText) addImage(image *paperdoc.Span) {
	if image != nil && image.WidthSP != nil {
		printed.words = append(printed.words, "image")
	}
}

// printed: what the plan prints.
func (plan authorPlan) printed(ctx *core.Ctx) *printedText {
	printed := &printedText{}
	for _, entry := range plan.entries {
		for _, line := range entry.lines {
			for _, piece := range line.pieces {
				piece.print(ctx, printed)
			}
		}
	}
	return printed
}

func (piece authorPiece) print(ctx *core.Ctx, printed *printedText) {
	switch piece.kind {
	case "affiliation":
		printed.addMarks(piece.label)
		printed.add(piece.text)
		printed.addMarks(trailingAffiliationMarks(ctx)[piece.text])
		printed.addNote(fm(ctx).trailingNotes[piece.text])
	case "email":
		printed.addMarks(fm(ctx).emailMarks[piece.text])
		printed.add(piece.text)
	default:
		printed.add(piece.author.Name)
		for _, part := range piece.author.parts {
			switch part.kind {
			case "mark":
				printed.add(part.mark.text)
			case "note":
				printed.addNote(part.note)
			case "image":
				printed.addImage(part.image)
			}
		}
	}
}

// readsLayoutMarks: a mark of the plan was read raised from the page, where the model has a plain letter beside the
// name (elsarticle's "Zhu" "a"): only the rebuilt block prints it as a mark.
func (plan authorPlan) readsLayoutMarks() bool {
	for _, entry := range plan.entries {
		for _, line := range entry.lines {
			for _, piece := range line.pieces {
				marks := append(slices.Clone(piece.label), authorMarks(piece.author)...)
				if slices.ContainsFunc(marks, func(mark markPart) bool { return mark.scaled }) {
					return true
				}
			}
		}
	}
	return false
}

// withBlocksBetween: the author blocks with the short paragraphs standing between two of them: an address or an
// affiliation the front matter gives in other words (papers5/1289, papers4/0880), which printed after the authors.
func withBlocksBetween(ctx *core.Ctx, blocks []string) []string {
	if len(blocks) < 2 {
		return blocks
	}
	between := []string{}
	first, last := slices.Index(fm(ctx).frontBlocks, blocks[0]), slices.Index(fm(ctx).frontBlocks, blocks[len(blocks)-1])
	for _, id := range fm(ctx).frontBlocks[first : last+1] {
		if slices.Contains(blocks, id) {
			between = append(between, id)
			continue
		}
		if words := noticeWords(ctx, id, false); ctx.Consumed(id) || slices.Contains(fm(ctx).titleBlocks, id) || opensAbstract(ctx, id) || words == 0 || words > maxNoticeWords {
			return blocks
		}
		between = append(between, id)
	}
	for _, id := range between {
		ctx.Consume(id)
	}
	return between
}

// recordedBlocks: the blocks the author block stands for, in document order: the author blocks and the paragraphs
// that only print an author's address, but no such paragraph whose address a note of the author prints (revtex
// records the address twice and prints it in the footnote).
func recordedBlocks(ctx *core.Ctx) []string {
	blocks := []string{}
	for _, id := range append(slices.Clone(fm(ctx).authorBlocks), fm(ctx).emailBlocks...) {
		if !fm(ctx).emailLines[id] || !noteHoldsAddress(ctx, ctx.Node(id)) {
			blocks = append(blocks, id)
		}
	}
	return blocks
}

// noteHoldsAddress: the address the paragraph prints stands in a note of its author.
func noteHoldsAddress(ctx *core.Ctx, node *paperdoc.Node) bool {
	email, _, _ := emailLineOf(ctx, node)
	return slices.ContainsFunc(fm(ctx).authors, func(author AuthorInfo) bool {
		return slices.Contains(author.Emails, email) && emailInNotes(ctx, author, email)
	})
}

// printsRecorded: the plan prints what the recorded blocks do: in their order, or, where its arrangement was read
// off the page, whatever their order (a class may record every name first and set each group of authors over its
// affiliation).
func (plan authorPlan) printsRecorded(ctx *core.Ctx) bool {
	printed, recorded := plan.printed(ctx), recordedText(ctx)
	return !plan.fusesLabel() && (printed.reads(recorded) || plan.fromPage && printed.holds(recorded) && !plan.repeats(ctx, recorded))
}

// repeats: affiliations stand in the plan more often than they are recorded. Of authors side by side only where all of them have the same ones:
// one line under all the names is theirs together (papers6/1386). In lines under each other always (papers2/0464).
func (plan authorPlan) repeats(ctx *core.Ctx, recorded *printedText) bool {
	beside := plan.columns > 1 || len(plan.rows) > 0
	all, first := &printedText{}, ""
	for index, entry := range plan.entries {
		own := &printedText{}
		for _, line := range entry.lines {
			for _, piece := range line.pieces {
				if piece.kind == "affiliation" {
					piece.print(ctx, own)
				}
			}
		}
		text := strings.Join(own.words, " ")
		if index == 0 {
			first = text
		} else if beside && text != first {
			return false
		}
		all.words = append(all.words, own.words...)
	}
	return !recorded.holds(all)
}

// fusedLabel: an affiliation's number run into its first word, as the front matter may give it.
var fusedLabel = regexp.MustCompile(`^\p{N}+\p{L}`)

// fusesLabel: the plan prints an affiliation's raised label as part of its first word (papers4/0880's "1Dipartimento").
func (plan authorPlan) fusesLabel() bool {
	return slices.ContainsFunc(plan.entries, func(entry authorEntry) bool {
		return slices.ContainsFunc(entry.lines, func(line authorLine) bool {
			return slices.ContainsFunc(line.pieces, func(piece authorPiece) bool {
				return piece.kind == "affiliation" && len(piece.label) == 0 && fusedLabel.MatchString(piece.text)
			})
		})
	})
}

// recordedText: what the recorded author blocks print.
func recordedText(ctx *core.Ctx) *printedText {
	printed := &printedText{}
	for _, id := range recordedBlocks(ctx) {
		for _, span := range withPlacedNotes(ctx, markup.BlockSpans(ctx.Node(id))) {
			switch span.Type {
			case "text", "symbol":
				printed.add(strtext.PtrText(span.Text))
			case "math":
				printed.add(ctx.MathText(span))
			case "image":
				printed.addImage(span)
			case "note_reference":
				printed.addNote(ctx.Node(markup.ReqStr(span.Target, "target")))
			}
		}
	}
	return printed
}

// recordedAuthors: the author blocks as recorded, as Typst source: line for line, at the pitch of the names'
// lines where they take several, the entries LaTeX set side by side in the rows of a grid.
func recordedAuthors(ctx *core.Ctx, env core.Env) string {
	groups := recordedGroups(ctx)
	parts := make([]string, len(groups))
	pitch := ""
	if layout, ok := readAuthorLayout(ctx); ok {
		pitch = authorLineLeading(ctx, layout)
	}
	for index, group := range groups {
		entries := make([]string, len(group))
		for at, lines := range group {
			setup := ""
			if len(group) == 1 && len(lines) > 1 {
				setup = pitch
			}
			rendered := make([]string, len(lines))
			for position, line := range lines {
				rendered[position] = recordedLineMarkup(ctx, env, line, setup != "")
			}
			entries[at] = InTitleBlock(ctx, setup+strings.Join(rendered, ` \ `))
		}
		rows, columns := groupArrangement(ctx, group)
		parts[index] = arrangeEntries(entries, columns, rows)
	}
	return strings.Join(parts, "\n\n")
}

// recordedLineMarkup: one line through the writer's inline path, its marks raised as renderMarks raises them (a mark
// raised by the text it stands in is a plain formula in the model), boxed: at no height, for lines set at a recorded pitch. A zero-output symbol after an image keeps it in the line, as in
// authorImage.
func recordedLineMarkup(ctx *core.Ctx, env core.Env, line recordedLine, boxed bool) string {
	var out strings.Builder
	run := []*paperdoc.Span{}
	flush := func() {
		if slices.ContainsFunc(run, func(span *paperdoc.Span) bool { return span.Type == "image" }) {
			run = append(run, &paperdoc.Span{Type: "symbol"})
		}
		if len(run) > 0 {
			out.WriteString(ctx.Renderer().Inline(ctx, run, line.owner, 0, env))
		}
		run = nil
	}
	for _, span := range SpacedFrontSpans(line.spans) {
		if !isRoleMark(ctx, span) && !authorsMark(ctx, span) {
			run = append(run, span)
			continue
		}
		flush()
		mark := markup.Raised("#super[", []string{markup.ScriptFormula(strtext.Strip(ctx.Renderer().Inline(ctx, []*paperdoc.Span{span}, line.owner, 0, env)))})
		if boxed {
			mark = zeroHeight(mark)
		}
		out.WriteString(mark)
	}
	flush()
	return wideSpaces.ReplaceAllStringFunc(strtext.Strip(out.String()), func(spaces string) string {
		return fmt.Sprintf("#h(%dem);", utf8.RuneCountInString(spaces))
	})
}

// wideSpaces are the em spaces of \quad and \qquad between two names: a font may draw the character much narrower than an em.
var wideSpaces = regexp.MustCompile(`\x{2003}+`)

// authorsMark: the formula is a mark read after an author's name.
func authorsMark(ctx *core.Ctx, span *paperdoc.Span) bool {
	return span.Type == "math" && slices.ContainsFunc(fm(ctx).authors, func(author AuthorInfo) bool {
		return slices.ContainsFunc(authorMarks(author), func(mark markPart) bool { return mark.span == span })
	})
}

// groupArrangement: the rows the page sets a group's entries in, read off the first line of each; where the page
// does not show them, as many columns as the entries fit.
func groupArrangement(ctx *core.Ctx, group recordedGroup) (rows [][]int, columns int) {
	if len(group) < 2 {
		return nil, 0
	}
	heads := make([]string, len(group))
	cells := make([][]string, len(group))
	for index, lines := range group {
		heads[index] = headText(lines[0].spans)
		for _, line := range lines {
			cells[index] = append(cells[index], ctx.TextWithMath(line.spans))
		}
	}
	if layout, ok := readWordLayout(ctx, heads); ok && layout.contiguous() {
		return layout.lines, 0
	}
	return nil, gridColumns(ctx, cells)
}

// headText: the text a line opens with, up to its first mark or note.
func headText(spans []*paperdoc.Span) string {
	var text strings.Builder
	for _, span := range spans {
		if span.Type != "text" && strtext.Strip(text.String()) != "" {
			break
		}
		text.WriteString(strtext.PtrText(span.Text))
	}
	return text.String()
}

// recordedGroups: the recorded lines as they stand on the page: the entries of each block of several columns side by
// side; else the authors' own entries, where each opens with an author's name and holds more than it; else every
// line under the other.
func recordedGroups(ctx *core.Ctx) []recordedGroup {
	lines := recordedLines(ctx, false)
	if !slices.ContainsFunc(lines, func(line recordedLine) bool { return line.opens }) {
		if group, ok := namedEntries(ctx); ok {
			return []recordedGroup{group}
		}
	}
	groups := []recordedGroup{}
	columns := false // the last group holds the columns of the line's block
	for index, line := range lines {
		sameBlock := index > 0 && lines[index-1].owner == line.owner
		switch {
		case line.opens && columns && sameBlock:
			last := len(groups) - 1
			groups[last] = append(groups[last], []recordedLine{line})
		case len(groups) == 0 || line.opens || columns && !sameBlock:
			groups = append(groups, recordedGroup{{line}})
			columns = line.opens
		default:
			group := groups[len(groups)-1]
			group[len(group)-1] = append(group[len(group)-1], line)
		}
	}
	return groups
}

// namedEntries: the lines as one entry per author, each from the line that opens with the author's name to the next
// (IEEEtran's \IEEEauthorblockA sets the blocks side by side with no break the model records). Names on lines one under
// the other open one entry (acmart sets authors of one affiliation so, papers5/1289). False when an entry is only name
// lines, or lines stand before the first name: the names are a list then.
func namedEntries(ctx *core.Ctx) (recordedGroup, bool) {
	group := recordedGroup{}
	short := func() bool { // the last entry holds only names
		return !slices.ContainsFunc(group[len(group)-1], func(line recordedLine) bool { return !line.opens })
	}
	for _, line := range recordedLines(ctx, true) {
		switch {
		case line.opens && (len(group) == 0 || !short()):
			group = append(group, []recordedLine{line})
		case len(group) == 0:
			return nil, false
		default:
			group[len(group)-1] = append(group[len(group)-1], line)
		}
	}
	return group, len(group) >= 2 && !short()
}

// recordedLines: the lines of the recorded blocks. named: a line also starts, and opens an entry, at each author's
// name that opens a span.
func recordedLines(ctx *core.Ctx, named bool) []recordedLine {
	lines := []recordedLine{}
	for _, id := range recordedBlocks(ctx) {
		content := withPlacedNotes(ctx, ctx.Node(id).Content)
		grids := 0
		for _, span := range content {
			if span.Type == "table_grid" && span.Grid != nil {
				grids++
			}
		}
		current := recordedLine{owner: id}
		start := func(next recordedLine) {
			lines = appendPrinted(lines, current)
			current = next
		}
		for index, span := range content {
			switch {
			case span.Type == "table_grid" && span.Grid != nil:
				start(recordedLine{owner: id})
				lines = append(lines, gridLines(id, withCellParagraphs(ctx, span.Grid), grids > 1)...)
			case breaksLine(span):
				start(recordedLine{owner: id})
			case named && !onlyOrdinal(current.spans) && opensWithAuthor(ctx, content[index:]):
				start(recordedLine{owner: id, opens: true, spans: []*paperdoc.Span{span}})
			case endsAddress(current.spans) && opensField(span), opensAffiliation(ctx, current.spans, content[index:]):
				start(recordedLine{owner: id, spans: []*paperdoc.Span{span}})
			case span.Type != "rule":
				current.spans = append(current.spans, span)
			}
		}
		lines = appendPrinted(lines, current)
	}
	return lines
}

// endsAddress: the line so far ends with an e-mail address.
func endsAddress(spans []*paperdoc.Span) bool {
	for _, span := range slices.Backward(spans) {
		if text := plainTextOf(span); span.Type != "text" || strtext.Strip(text) != "" {
			return strings.Contains(text, "@")
		}
	}
	return false
}

// opensField: text of its own after an address (the next author's name, papers/0094): LaTeX set it on a line or in
// a block of its own, whose break the model does not hold. Punctuation or "and" goes on with the line.
func opensField(span *paperdoc.Span) bool {
	words := strings.Fields(plainTextOf(span))
	return span.Type == "text" && len(words) > 0 && !connectives[strtext.Downcase(words[0])] &&
		strtext.LetterOrNumber([]rune(words[0])[0])
}

// opensAffiliation: the spans open with the raised label of an affiliation and the line before it holds another one,
// not a list the label goes on with (a comma) nor the name the mark belongs to: A&A sets each affiliation on its own
// line with a break the model does not hold (papers/0136).
func opensAffiliation(ctx *core.Ctx, line, spans []*paperdoc.Span) bool {
	if len(spans) < 2 || !isRoleMark(ctx, spans[0]) && strtext.PtrText(spans[0].Script) != "super" {
		return false
	}
	before := strtext.Strip(remainingText(line))
	if before == "" || !strtext.LetterOrNumber([]rune(before)[len([]rune(before))-1]) {
		return false
	}
	if slices.ContainsFunc(fm(ctx).authors, func(author AuthorInfo) bool { return strings.HasSuffix(before, author.Name) }) {
		return false
	}
	text := markup.ComparableText(plainTextOf(spans[1]))
	return len(text) > 3 && slices.ContainsFunc(fm(ctx).authors, func(author AuthorInfo) bool {
		return slices.ContainsFunc(author.Affiliations, func(affiliation string) bool {
			known := markup.ComparableText(affiliation)
			return known != "" && (strings.HasPrefix(known, text) || strings.HasPrefix(text, known))
		})
	})
}

// appendPrinted: the line added where it prints something.
func appendPrinted(lines []recordedLine, line recordedLine) []recordedLine {
	for _, span := range line.spans {
		if span.Type != "text" || strtext.Strip(strtext.PtrText(span.Text)) != "" {
			return append(lines, line)
		}
	}
	return lines
}

// withCellParagraphs: the grid with a line break before each later paragraph of a cell, which the model keeps apart
// from the cell's text (\par between the names, the address and the e-mails under one \alignauthor, papers3/0593).
func withCellParagraphs(ctx *core.Ctx, grid *paperdoc.Grid) *paperdoc.Grid {
	broken := *grid
	broken.Cells = slices.Clone(grid.Cells)
	for at, cell := range broken.Cells {
		content, done := []*paperdoc.Span{}, 0
		for _, id := range cell.Children {
			node := ctx.Node(id)
			if node == nil || node.Type != "cell_paragraph" || len(node.Range) != 2 || node.Range[0] <= int64(done) || node.Range[0] > int64(len(cell.Content)) {
				continue
			}
			start := int(node.Range[0])
			content = append(append(content, cell.Content[done:start]...), &paperdoc.Span{Type: "line_break"})
			done = start
		}
		if done > 0 {
			parted := *cell
			parted.Content = append(content, cell.Content[done:]...)
			broken.Cells[at] = &parted
		}
	}
	return &broken
}

// gridLines: a tabular's lines: its cells one after the other, each opening an entry, where cells hold several lines
// (papers/0094); its columns, each opening an entry; or its rows where it has one column, a cell spans several, or a column holds only marks (labels beside what they label). entry: the tabular is
// one of several side by side, so its first line opens an entry.
func gridLines(owner string, grid *paperdoc.Grid, entry bool) []recordedLine {
	columns := map[int64][]*paperdoc.Cell{}
	order := []int64{}
	apart := true
	for _, cell := range grid.Cells {
		column := cellNumber(cell.Column)
		if _, seen := columns[column]; !seen {
			order = append(order, column)
		}
		columns[column] = append(columns[column], cell)
		apart = apart && cellNumber(cell.Colspan) <= 1 && cellNumber(cell.Rowspan) <= 1
	}
	for _, column := range order {
		apart = apart && !onlyMarks(columns[column])
	}
	slices.Sort(order)
	if lines, ok := cellEntries(owner, grid); ok && len(order) >= 2 {
		return lines
	}
	if !apart || len(order) < 2 {
		lines := splitLines(owner, rowSpans([]*paperdoc.Span{{Type: "table_grid", Grid: grid}}))
		if len(lines) > 0 {
			lines[0].opens = entry
		}
		return lines
	}
	lines := []recordedLine{}
	for _, column := range order {
		below := []recordedLine{}
		for _, cell := range columns[column] {
			below = append(below, splitLines(owner, rowSpans(cell.Content))...)
		}
		if len(below) > 0 {
			below[0].opens = true
		}
		lines = append(lines, below...)
	}
	return lines
}

// cellEntries: the cells' lines, each cell opening an entry; false where no two cells hold several lines.
func cellEntries(owner string, grid *paperdoc.Grid) ([]recordedLine, bool) {
	lines := []recordedLine{}
	tall := 0
	for _, cell := range grid.Cells {
		inside := splitLines(owner, rowSpans(cell.Content))
		if len(inside) == 0 {
			continue
		}
		if len(inside) > 1 {
			tall++
		}
		inside[0].opens = true
		lines = append(lines, inside...)
	}
	return lines, tall >= 2
}

func cellNumber(value *int64) int64 {
	if value == nil {
		return 0
	}
	return *value
}

// onlyMarks: no cell holds more than a mark's few characters.
func onlyMarks(cells []*paperdoc.Cell) bool {
	for _, cell := range cells {
		var text strings.Builder
		for _, span := range markup.FlattenSpans(cell.Content) {
			text.WriteString(strtext.PtrText(span.Text))
		}
		if len([]rune(strtext.Strip(text.String()))) > 3 {
			return false
		}
	}
	return true
}

// splitLines: spans parted at their line breaks.
func splitLines(owner string, spans []*paperdoc.Span) []recordedLine {
	lines := []recordedLine{}
	current := recordedLine{owner: owner}
	for _, span := range spans {
		switch {
		case breaksLine(span):
			lines = appendPrinted(lines, current)
			current = recordedLine{owner: owner}
		case span.Type != "rule":
			current.spans = append(current.spans, span)
		}
	}
	return appendPrinted(lines, current)
}

// opensWithAuthor: the spans open with an author's whole name, after an ordinal (IEEEtran's template sets "1st" and
// the like before each name).
func opensWithAuthor(ctx *core.Ctx, spans []*paperdoc.Span) bool {
	for len(spans) > 0 && ordinalSpan(spans[0]) {
		spans = spans[1:]
	}
	if len(spans) == 0 || spans[0].Type != "text" {
		return false
	}
	text := strtext.Strip(strtext.PtrText(spans[0].Text))
	for _, author := range fm(ctx).authors {
		if rest, found := strings.CutPrefix(text, author.Name); found && author.Name != "" {
			next := []rune(rest)
			if len(next) == 0 || !strtext.LetterOrNumber(next[0]) {
				return true
			}
		}
	}
	return false
}

// onlyOrdinal: the line so far is an ordinal standing before a name.
func onlyOrdinal(spans []*paperdoc.Span) bool {
	return len(spans) > 0 && !slices.ContainsFunc(spans, func(span *paperdoc.Span) bool { return !ordinalSpan(span) })
}

// ordinalSpan: a number, or raised letters ("1", "st").
func ordinalSpan(span *paperdoc.Span) bool {
	return span.Type == "text" && (strtext.PtrText(span.Script) == "super" || affiliationNumber(span))
}

// breaksLine: the span ends the printed line.
func breaksLine(span *paperdoc.Span) bool { return span.LineBreak || span.Type == "line_break" }

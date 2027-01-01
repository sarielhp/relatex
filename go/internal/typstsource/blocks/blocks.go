// Package blocks formats the source-faithful writer's block structure (displays, equations and their tags).
package blocks

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/code"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/footnotes"
	"github.com/sarielhp/relatex/internal/typstsource/inks"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
	"github.com/sarielhp/relatex/internal/typstsource/theorems"
	"github.com/sarielhp/relatex/internal/typstsource/typstmath"
)

// Block structure of the source-faithful writer (TypstSourceBlocks): displays, theorems,
// proofs, lists, floats and tables.

var (
	alignment = regexp.MustCompile(`<mtable class="(?:align|gather|alignat|flalign|multline|split|eqnarray)`)
)

// ---- displays ----

// keepTogether: a short multi-row display as one unbreakable block, so no
// page foot takes its first rows and leaves the rest at the next page's head
// (papers/0036: the definitions after eq. (3) split so). What the display
// prints is unchanged: the same element, centred in the block's full width
// (a shrink-to-fit block would left-align it). A display taller than the
// limit stays breakable: an unbreakable block taller than its page overflows.
// One set by a helper of the document stands in a block of its own too, which has the
// room of a display above and below: the helper's own block has that of a paragraph
// (papers2/0252, equation (6)).
func keepTogether(element, body string) string {
	if rows := strings.Count(body, "\\\n") + 1; rows > 1 && rows <= markup.MaxKeptRows {
		return "#block(breakable: false, width: 100%, spacing: ltd-room)[" + element + "]"
	}
	if strings.HasPrefix(element, "#ltd-") {
		return "#block(width: 100%, spacing: ltd-room)[" + element + "]"
	}
	return element
}

// keepMerged: a merged alignment as keepTogether sets it, unless LaTeX broke it between its
// rows (core.Ctx.GroupBreaks): then it breaks between its rows in Typst too, by the
// equation's own breakable block (a Typst block equation does not break by default), each
// row keeping its number cell. A display LaTeX set whole on one page stays as it was. A
// display in a float, a table or a note never breaks (GroupBreaks).
func keepMerged(ctx *core.Ctx, env core.Env, group []*paperdoc.Node, element, body string) string {
	if ctx.GroupBreaks(env, group) {
		return "#[#show math.equation: set block(breakable: true)\n" + keepTogether(element, "") + "]"
	}
	return keepTogether(element, body)
}

// maxStickyRunes: a lead-in longer than this (about two lines) is not made
// sticky. Typst moves a whole sticky paragraph to the next page, leaving a
// gap at the foot, where TeX moves only its last line(s).
const maxStickyRunes = 160

// inkMarkup opens a coloured word; it is no part of a paragraph's length.
var inkMarkup = regexp.MustCompile(`#text\(fill: rgb\("#[0-9a-fA-F]{6}"\)\)`)

// StickyLeadIn wraps the paragraph leading into a display sticky, so
// Typst keeps it with the display that follows: as TeX's \predisplaypenalty
// keeps at least the lead-in's last line with a display that would otherwise
// start the next page alone (papers/0036: "where" and "and" are such
// one-line lead-ins). Only a plain body paragraph: a head, a bibliography
// or front-matter line, a proof's run-in head paragraph, or a paragraph in
// a float, caption or note keeps its present form.
func StickyLeadIn(ctx *core.Ctx, env core.Env, output, id, nextID string) string {
	if output == "" || nextID == "" || ctx.Consumed(nextID) {
		return output
	}
	if utf8.RuneCountInString(inkMarkup.ReplaceAllString(output, "")) > maxStickyRunes {
		return output
	}
	node, next := ctx.Node(id), ctx.Node(nextID)
	if node.Type != "paragraph" || next.Type != "display_math" {
		return output
	}
	// A display that breaks across pages (keepMerged; core.Ctx.DisplayBreaks, the same answer) after a
	// sticky block leaves Typst 0.15.1's PDF tags unclosed ("tags weren't properly closed",
	// papers6/1525), so its lead-in keeps its plain form. The trade-off: Typst may then leave the
	// lead-in alone at a page foot, which TeX's \predisplaypenalty avoids; a crash loses the whole
	// document, a lone lead-in line only its placement.
	if ctx.DisplayBreaks(env, next) {
		return output
	}
	if env.FloatDepth > 0 || env.NoteDepth > 0 {
		return output
	}
	if !ctx.ScopeReader().TopLevel() && env.TheoremDepth == 0 {
		// Scoped paragraphs keep their form, except a proof body's own
		// paragraphs after its head paragraph (which runs in after "Proof.").
		parentID, ok := ctx.Parents.ID(id)
		if !ok || ctx.Node(parentID).Type != "proof" {
			return output
		}
		if siblings := ctx.Node(parentID).Children; len(siblings) > 0 && siblings[0] == id {
			return output
		}
	}
	if _, heading := ctx.Headings.Level(id); heading {
		return output
	}
	if len(ctx.Citations.InBlock(id)) > 0 || slices.Contains(ctx.Front.FrontBlocks(), id) || slices.Contains(ctx.Front.AbstractBlocks(), id) {
		return output
	}
	if ctx.Bibliography.StyledBlock(id) {
		return output
	}
	if node.Align != nil || code.AlgorithmParagraph(env, node) {
		return output
	}
	return "#block(sticky: true)[" + output + "]"
}

// NextSibling returns the sibling following id in its parent's sequence, or "".
func NextSibling(ctx *core.Ctx, id string) string {
	return ctx.Parents.Next(id)
}

// Display is a display equation's markup, its labels, tags and drawings, in env.
func Display(ctx *core.Ctx, env core.Env, node *paperdoc.Node) string {
	if group := ctx.AlignmentGroup(node); len(group) > 1 || sideBySide(ctx, group) {
		if output, ok := mergedDisplay(ctx, env, group); ok {
			for _, follower := range group[1:] {
				ctx.Consume(follower.ID)
			}
			return withStrayPictures(ctx, group, output)
		}
	}
	return withStrayPictures(ctx, []*paperdoc.Node{node}, singleDisplay(ctx, env, node))
}

// singleDisplay is the markup of a display no alignment merges.
func singleDisplay(ctx *core.Ctx, env core.Env, node *paperdoc.Node) string {
	spans := node.Content
	index := ctx.DisplayFormula(spans)
	if index < 0 {
		// A display set as a table (an equation in a minipage in a tabular) has no formula to carry its
		// label: the label marks the place, and its references print LaTeX's number through a link.
		return markup.JoinPresent("\n", ctx.Renderer().Inline(ctx, spans, node.ID, 0, env), ctx.AnchorPlacer().Anchors(node.ID))
	}
	math := ctx.Node(markup.ReqStr(spans[index].Node, "node"))
	rows := []*paperdoc.Node{}
	for _, id := range math.Children {
		if child := ctx.Node(id); child.Type == "math_row" {
			rows = append(rows, child)
		}
	}
	tagged := []*paperdoc.Node{}
	for _, row := range rows {
		if strtext.Strip(strtext.PtrText(row.Tag)) != "" {
			tagged = append(tagged, row)
		}
	}
	if len(tagged) > 1 {
		return displayRows(ctx, env, node, math, rows)
	}
	tag := displayTag(ctx, node, math, tagged, spans, index)
	candidates := displayCandidates(ctx, node, rows)
	label := pickLabel(ctx, candidates, tag)
	numbered := equationTag(ctx, env, node, index, tag)
	equation := Equation(ctx, env, displayBody(ctx, math)+footnotes.OfDisplay(ctx, env, spans), numbered, label)
	return markup.JoinPresent("\n", inInk(displayInk(ctx, env, spans[index], node.ID, numbered != nil), equation), ctx.AnchorPlacer().AnchorsOf(candidates, ""))
}

// displayInk is the colour of a display's formula, "" for the text's own; what that leaves out is recorded as lost.
func displayInk(ctx *core.Ctx, env core.Env, span *paperdoc.Span, id string, numbered bool) string {
	ink := inks.Display(ctx, env, span, numbered)
	if ink.Loss != "" {
		ctx.Losses.LoseOnce(id, ink.Loss)
	}
	return ink.Color
}

// inInk is a display in its colour.
func inInk(ink, equation string) string {
	if ink == "" {
		return equation
	}
	return "#[#set text(fill: rgb(" + strtext.TypstString(ink) + "))\n" + equation + "]"
}

// displayCandidates: the labels a display may carry: its own, its tag paragraph's ((16) set
// beside it) and its rows'.
func displayCandidates(ctx *core.Ctx, node *paperdoc.Node, rows []*paperdoc.Node) []string {
	names := slices.Concat(ctx.LabelReader().Of(node.ID), ctx.Tags.LabelsOf(node.ID))
	for _, row := range rows {
		names = append(names, ctx.LabelReader().Of(row.ID)...)
	}
	return names
}

// pickLabel: the element's label among the candidates: the first whose LaTeX number is the
// printed tag (a subequation row's (9a) over its group's (9)), else the first. A claimed label
// is another element's.
func pickLabel(ctx *core.Ctx, candidates []string, tag *string) string {
	free := slices.DeleteFunc(slices.Clone(candidates), func(name string) bool { return ctx.LabelReader().Claimed(name) })
	if len(free) == 0 {
		return ""
	}
	if tag != nil {
		for _, name := range free {
			if strtext.ComparableNumber(ctx.LabelNumber(name)) == strtext.ComparableNumber(*tag) {
				return name
			}
		}
	}
	return free[0]
}

// displayRows: a multi-row display whose rows carry their own numbers is one display:
// Typst numbers whole equations, so each row's tag prints as a final alignment cell and
// the equation itself is unnumbered; the rows' labels are link targets after it.
func displayRows(ctx *core.Ctx, env core.Env, node, math *paperdoc.Node, rows []*paperdoc.Node) string {
	cells, ok := ctx.MathRows(math.ID, ctx.Math.WithPictures(math.ID, markup.ReqStr(math.MathML, "mathml")))
	candidates := displayCandidates(ctx, node, rows)
	// A pending \qedhere mark rides on the last row's line only.
	qedMark := ctx.Qed.Pending()
	ctx.Qed.Set("")
	// Rows the MathML does not give one by one: one equation, its row numbers not written
	// (counted in the report); its labels are link targets after it.
	if !ok || len(cells) != len(rows) {
		ctx.Losses.Collapse()
		ctx.Qed.Set(qedMark)
		return markup.JoinPresent("\n", Equation(ctx, env, displayBody(ctx, math), nil, ""), ctx.AnchorPlacer().AnchorsOf(candidates, ""))
	}
	if output, merged := mergedDisplay(ctx, env, []*paperdoc.Node{node}); merged {
		return output
	}
	ctx.Losses.Collapse()
	return markup.JoinPresent("\n", Equation(ctx, env, displayBody(ctx, math), nil, ""), ctx.AnchorPlacer().AnchorsOf(candidates, ""))
}

// quoteBrackets: a standalone [ in Typst math opens a content block, and a
// row break inside it is the block's, not the equation's: the acceptance
// checker's marker build then finds no top-level linebreak to split the
// merged display at (papers/0060's continuations sit inside a "[ ... ]"
// spanning rows), and the alignment grid breaks at the block boundary. As a
// string the bracket is a plain symbol with the same glyph. A [ glued to what
// precedes it (papers/0060's integral_([u,oo))) is a fence in Typst's parse
// and stays bare, as does a ] closing a ( fence (integral_((0,t])): quoting
// those uncloses delimiters and loses frac arguments. Escapes and quoted
// strings are left alone.
//
// A balanced pair in one cell stays bare (papers6/0496, papers6/1340):
// quoting it exposed the pair's commas as function-argument separators
// (the comma inside frac's second argument split it, a compile error), and
// a quoted bracket loses fence auto-sizing, so E[log frac(...)] printed
// with small brackets. Only a bracket with no partner in its cell is
// quoted; a ] closing a quoted [ in a later cell is quoted with it. A comma
// at a quoted bracket's own level would split the enclosing call's
// arguments (Typst separates arguments at a call's top level only, and \,
// prints the same comma at the same spacing), so it is escaped.
func quoteBrackets(cell string) string {
	return newBracketQuoter().quote(cell)
}

// bracketQuoter carries one merged display's delimiter stack across its
// cells and rows: a quoted [ in one row is closed by a quoted ] in a later
// one, and a comma before that ] is still at the first row's call level.
type bracketQuoter struct {
	stack []bracketFrame
}

// bracketFrame is one open delimiter of the assembled display: '(' a paren,
// '[' a bare bracket fence, 'q' a quoted [. A standalone [ is closed by a
// ], never by a ).
type bracketFrame struct {
	kind       byte
	standalone bool
}

func newBracketQuoter() *bracketQuoter {
	return &bracketQuoter{}
}

func (q *bracketQuoter) quote(cell string) string {
	balanced := balancedBrackets(cell)
	var b strings.Builder
	inString := false
	changed := false
	for i := 0; i < len(cell); i++ {
		c := cell[i]
		if inString {
			inString = copyStringByte(&b, cell, &i)
			continue
		}
		switch c {
		case '"':
			inString = true
			b.WriteByte(c)
		case '\\':
			b.WriteByte(c)
			writeEscaped(&b, cell, &i)
		case '(':
			q.stack = append(q.stack, bracketFrame{kind: '('})
			b.WriteByte(c)
		case '[':
			standalone := standaloneBracket(cell, i)
			if standalone && !balanced[i] {
				b.WriteString(`"["`)
				q.stack = append(q.stack, bracketFrame{kind: 'q'})
				changed = true
			} else {
				b.WriteByte(c)
				q.stack = append(q.stack, bracketFrame{kind: '[', standalone: standalone})
			}
		case ']':
			if q.pop() == 'q' {
				b.WriteString(`"]"`)
				changed = true
			} else {
				b.WriteByte(c)
			}
		case ')':
			q.closeParen()
			b.WriteByte(c)
		case ',':
			if q.top() == 'q' {
				b.WriteString(`\,`)
				changed = true
			} else {
				b.WriteByte(c)
			}
		default:
			b.WriteByte(c)
		}
	}
	if !changed {
		return cell
	}
	return b.String()
}

func (q *bracketQuoter) top() byte {
	if len(q.stack) == 0 {
		return 0
	}
	return q.stack[len(q.stack)-1].kind
}

func (q *bracketQuoter) pop() byte {
	kind := q.top()
	if kind != 0 {
		q.stack = q.stack[:len(q.stack)-1]
	}
	return kind
}

// closeParen: a ) closes a (, a glued [ fence, or a quoted [ of a half-open
// interval [0,u) (papers/0101: the quoted "[" frame must go, or the comma after
// the interval is still at the quoted level and is escaped to \,, which Typst
// then reads as part of the enclosing frac's first argument, leaving it with no
// denominator). At a standalone bare [ it closes nothing here (a later ] does).
func (q *bracketQuoter) closeParen() {
	if len(q.stack) == 0 {
		return
	}
	top := q.stack[len(q.stack)-1]
	if top.kind == '(' || top.kind == 'q' || (top.kind == '[' && !top.standalone) {
		q.stack = q.stack[:len(q.stack)-1]
	}
}

// balancedBrackets: the standalone [ positions of one cell that a ] in the
// same cell closes, under the stack discipline of quote.
func balancedBrackets(cell string) []bool {
	balance := &bracketBalance{balanced: make([]bool, len(cell))}
	inString := false
	for i := 0; i < len(cell); i++ {
		c := cell[i]
		if inString {
			inString = balance.stringByte(c, &i)
			continue
		}
		switch c {
		case '"':
			inString = true
		case '\\':
			i++
		case '(':
			balance.open(bracketFrame{kind: '('}, i)
		case '[':
			balance.open(bracketFrame{kind: '[', standalone: standaloneBracket(cell, i)}, i)
		case ']':
			balance.closeBracket()
		case ')':
			balance.closeParen()
		}
	}
	return balance.balanced
}

// bracketBalance is balancedBrackets' stack: openers with their positions.
type bracketBalance struct {
	stack    []bracketFrame
	at       []int
	balanced []bool
}

// stringByte advances one byte inside a quoted string at i (skipping the
// byte an escape names) and reports whether still in the string.
func (s *bracketBalance) stringByte(c byte, i *int) bool {
	if c == '\\' {
		*i++
		return true
	}
	return c != '"'
}

func (s *bracketBalance) open(frame bracketFrame, at int) {
	s.stack = append(s.stack, frame)
	s.at = append(s.at, at)
}

func (s *bracketBalance) pop() (bracketFrame, int, bool) {
	if len(s.stack) == 0 {
		return bracketFrame{}, 0, false
	}
	top := s.stack[len(s.stack)-1]
	at := s.at[len(s.at)-1]
	s.stack, s.at = s.stack[:len(s.stack)-1], s.at[:len(s.at)-1]
	return top, at, true
}

func (s *bracketBalance) closeBracket() {
	if top, at, ok := s.pop(); ok && top.kind == '[' && top.standalone {
		s.balanced[at] = true
	}
}

func (s *bracketBalance) closeParen() {
	if len(s.stack) == 0 {
		return
	}
	if top := s.stack[len(s.stack)-1]; top.kind == '(' || top.kind == '[' {
		// A ) closing a standalone [ is that bracket's partner (a half-open interval
		// [0,u), papers/0101): the bracket is balanced and stays bare, like a [a,b]
		// pair. Quoting it left the bare ) to close the enclosing call instead.
		if frame, at, ok := s.pop(); ok && frame.kind == '[' && frame.standalone {
			s.balanced[at] = true
		}
	}
}

// writeEscaped writes the byte after a backslash at *i (advancing past it), if any.
func writeEscaped(b *strings.Builder, cell string, i *int) {
	if *i+1 < len(cell) {
		*i++
		b.WriteByte(cell[*i])
	}
}

// copyStringByte copies one byte inside a quoted string at i (handling escapes
// and the closing quote) and reports whether still in the string.
func copyStringByte(b *strings.Builder, cell string, i *int) bool {
	c := cell[*i]
	b.WriteByte(c)
	if c == '\\' {
		writeEscaped(b, cell, i)
		return true
	}
	return c != '"'
}

// standaloneBracket: a [ with space (or a cell edge) on both sides opens a
// content block in Typst's parse, swallowing row breaks; glued, it is a fence.
func standaloneBracket(cell string, i int) bool {
	before := i == 0 || cell[i-1] == ' ' || cell[i-1] == '\t'
	after := i+1 == len(cell) || cell[i+1] == ' ' || cell[i+1] == '\t'
	return before && after
}

// mergedDisplay: one display for a whole alignment: rows separated by \, cells by &,
// each numbered row's tag as a final cell, the equation unnumbered (Typst numbers a
// whole equation once). Every row label is a link target after it, its number known.
// False when a display's MathML does not give its rows one by one, or its row count
// disagrees with its recorded rows: the caller then prints each display as before.
func mergedDisplay(ctx *core.Ctx, env core.Env, group []*paperdoc.Node) (string, bool) {
	if !merges(ctx, group) {
		return "", false
	}
	rows, plain, spread, rowTags, tagTexts := []string{}, []string{}, []string{}, []string{}, []string{}
	candidates := []string{}
	quoter := newBracketQuoter()
	counts := []int{} // the cells of each row
	for _, display := range group {
		cells, mathRows, spans, index, _ := mergedRows(ctx, display)
		displayInk(ctx, env, spans[index], display.ID, true) // its rows keep the text's colour: declared
		cells = rowsWithNotes(ctx, env, display, cells)
		tags := mergedRowTags(ctx, display, spans, index, mathRows)
		written := writtenTags(ctx, env, display, index, tags)
		own := displayCandidates(ctx, display, mathRows)
		candidates = append(candidates, own...)
		recordMergedLabels(ctx, own, mathRows, tags)
		for i, row := range cells {
			tagged, bare := mergedRowText(ctx, row, written[i], quoter)
			rows, plain, counts = append(rows, tagged), append(plain, bare), append(counts, len(row))
			spread = append(spread, joinCells(spreadCells(row), 0))
			rowTags = append(rowTags, written[i])
			if tags[i] != "" {
				tagTexts = append(tagTexts, strings.TrimPrefix(written[i], "#"))
			}
		}
	}
	gathered := gatheredRows(ctx, group, plain, counts)
	options := tagsOptions(ctx, gathered)
	if len(tagTexts) == 0 {
		rows = plain // no number, no column for one
	} else if ctx.Page.TagsLeft {
		centreRows(rows, counts)
	} else {
		rows = numberedRows(plain, rowTags, counts, gathered)
	}
	body := typstmath.JoinLines(rows)
	// <ltd-aligned> marks a merged display for the acceptance checker, whose marker
	// build splits it back into per-row segments by that label alone (an element
	// keeps only its last label, so it cannot also carry <ltd-nonumber>; the
	// preamble suppresses numbering for <ltd-aligned> instead).
	display := "$ " + body + " $ <ltd-aligned>"
	if pairs, flush := spreadPairs(group, counts); pairs > 0 {
		display = spreadDisplay(ctx, spread, plain, rowTags, counts, pairs, flush)
	} else if len(tagTexts) > 0 {
		// The numbers stand at the edge LaTeX sets them (the right, or the left for a leqno
		// document): ltd-aligned-tags pads the tag column to the block's width (the marker
		// build turns it off), the tag cell first when the numbers are on the left.
		display = "#ltd-aligned-tags((" + strings.Join(tagTexts, ", ") + ",), math.equation(block: true, numbering: none, $ " +
			typstmath.JoinLines(plain) + " $)" + options + ", (lead, pad) => [" + display + "])"
	}
	return markup.JoinPresent("\n", keepMerged(ctx, env, group, display, body), ctx.AnchorPlacer().AnchorsOf(candidates, "")), true
}

// mergedRows: one display's printed cells row by row, with its recorded math
// rows and spans for tags and labels. False when the formula or its rows are
// not there one by one.
func mergedRows(ctx *core.Ctx, display *paperdoc.Node) ([][]string, []*paperdoc.Node, []*paperdoc.Span, int, bool) {
	cells, mathRows, index, ok := ctx.MergedRows(display)
	return cells, mathRows, display.Content, index, ok
}

// rowLabelTags: the display formula's equation-label cells, one per row (nil off a formula).
func rowLabelTags(ctx *core.Ctx, spans []*paperdoc.Span, index int) []string {
	if index < 0 || index >= len(spans) {
		return nil
	}
	math := ctx.Node(markup.ReqStr(spans[index].Node, "node"))
	if math == nil {
		return nil
	}
	return ctx.Math.LabelTags(markup.ReqStr(math.MathML, "mathml"))
}

// mergedRowTags: each math row's tag as the model records it; a one-row display
// also takes its recorded and printed tags, first one winning.
func mergedRowTags(ctx *core.Ctx, display *paperdoc.Node, spans []*paperdoc.Span, index int, mathRows []*paperdoc.Node) []string {
	tags := make([]string, len(mathRows))
	// A row whose tag stands only in its :equation-label cell takes it from there.
	labelled := rowLabelTags(ctx, spans, index)
	for i, row := range mathRows {
		if strtext.Strip(strtext.PtrText(row.Tag)) != "" {
			tags[i] = rowTag(row)
		} else if i < len(labelled) && labelled[i] != "" {
			tags[i] = labelled[i]
		}
	}
	if len(mathRows) == 1 {
		list := slices.Clone(ctx.Tags.Of(display.ID))
		for _, tag := range tags {
			if tag != "" {
				list = append(list, tag)
			}
		}
		list = append(list, spanTags(ctx, spans, index)...)
		if len(list) > 0 {
			tags[0] = list[0]
		}
	}
	return tags
}

// recordMergedLabels: a merged display's row labels name their row's number, so
// references print it through the usual anchor path.
func recordMergedLabels(ctx *core.Ctx, own []string, mathRows []*paperdoc.Node, tags []string) {
	if !ctx.LabelReader().Numbering() {
		return
	}
	for _, name := range own {
		if number := ctx.LabelNumber(name); number != "" {
			ctx.Labels.SetNumber(name, number)
		}
	}
	for i, row := range mathRows {
		if tags[i] == "" {
			continue
		}
		bare := strings.TrimSuffix(strings.TrimPrefix(tags[i], "("), ")")
		for _, name := range ctx.LabelReader().Of(row.ID) {
			ctx.Labels.SetNumber(name, bare)
		}
	}
}

// centreRows puts the other half of a left number's pad (mergedRowText) after the last column of every row, so the
// formula stands in the middle of the line, as LaTeX sets it.
func centreRows(rows []string, counts []int) {
	columns := slices.Max(counts)
	for index := range rows {
		rows[index] += strings.Repeat(" &", columns-counts[index]) + " #h(pad / 2)"
	}
}

// mergedRowText: one row's cells joined by &, its written tag (writtenTags, if any) as a cell at the
// edge LaTeX sets it: the final cell, padded to the block's right edge, or, when the
// numbers are on the left (eqnumbers.go), a pair of columns before the formula's, which
// every row has: the columns of a Typst alignment are set right and left in turn, so
// one more, or one in the numbered rows alone, threw the formula's lines apart to the
// two edges (papers/0191 eq. (24)). A tag can carry words (a \tag annotation), which bare in math would be
// unknown variables; as a string it prints the same glyphs the old numbering
// function printed.
func mergedRowText(ctx *core.Ctx, row []string, tag string, quoter *bracketQuoter) (tagged, plain string) {
	for j, cell := range row {
		row[j] = quoter.quote(cell)
	}
	plain = joinCells(row, 0)
	if ctx.Page.TagsLeft {
		if tag != "" {
			if plain == "" {
				return "& " + tag, plain
			}
			tag += " #h(pad / 2) "
		}
		return "& " + tag + "& " + joinCells(row, 2), plain
	}
	return plain, plain
}

func displayBody(ctx *core.Ctx, math *paperdoc.Node) (body string) {
	defer ctx.Lost(math.ID, &body)
	mathml := ctx.Math.WithPictures(math.ID, markup.ReqStr(math.MathML, "mathml"))
	if alignment.MatchString(mathml) {
		if rows, ok := ctx.Math.Rows(mathml); ok {
			joined := make([]string, len(rows))
			for index, row := range rows {
				joined[index] = joinCells(row, 0)
			}
			return typstmath.JoinLines(joined)
		}
	}
	return ctx.Math.Convert(mathml)
}

// Equation is a display equation's markup in env, numbered as LaTeX printed its tag.
func Equation(ctx *core.Ctx, env core.Env, body string, tag *Tag, label string) string {
	if tag == nil {
		if mark := theorems.TakeQedMark(ctx); mark != "" {
			return theorems.QedEquation("#math.equation(block: true, numbering: none, $"+body+"$) <ltd-nonumber>", mark, nil, ctx.Page.TagsLeft)
		}
		// In a theorem body the bare form is at the styling's mercy and can be set
		// inline in the text flow (papers/0089): a display stays a display.
		if env.TheoremDepth > 0 {
			return keepTogether(theorems.WithQedMark(ctx, "#math.equation(block: true, numbering: none, $"+body+"$) <ltd-nonumber>"), body)
		}
		return keepTogether(theorems.WithQedMark(ctx, "$ "+body+" $ <ltd-nonumber>"), body)
	}
	directive := ctx.Counters.Equations().Next(tag.Text)
	lines := []string{}
	if directive.Mode != nil {
		ctx.Scope.SwitchInside()
		lines = append(lines, ctx.Scope.Scoped("#set math.equation(numbering: "+ctx.Counters.Equations().Numbering(*directive.Mode)+")"))
		if directive.Mode.Kind == "sectioned" {
			lines = append(lines, ctx.Counters.ResetBySection("counter(math.equation)"))
		}
	}
	if directive.Update != nil {
		lines = append(lines, "#counter(math.equation).update("+directive.Update.String()+")")
	}
	// A footnote is set with the document's first styles, before the numbering's #set: its
	// equations print and count only with a numbering of their own.
	// The same holds in a block whose numbering #set is hoisted out: where the numbering changes inside
	// it, the hoisted sets of one block collapse into the last, so each equation carries its own
	// (papers6/1404: (i) and (ii) in one lemma).
	override := directive.Override
	if override == nil && (tag.Markup != "" || env.NoteDepth > 0 || ctx.ScopeReader().Switched()) {
		override = &tag.Text
	}
	if label != "" {
		ctx.Labels.MarkEquation(label)
		ctx.Labels.SetNumber(label, strings.TrimSuffix(strings.TrimPrefix(tag.Text, "("), ")"))
		// A numbering function prints the whole tag, parentheses included, where a reference
		// to it is set: (@eq) would print ((5a)).
		if override != nil {
			ctx.Labels.SetNumber(label, *override)
		}
	}
	suffix := ctx.LabelSuffix(label, true, &tag.Text)
	// A \qedhere mark's element already sits in its own block or grid: it is
	// not wrapped again (numberedElement takes the mark).
	qed := ctx.Qed.Pending() != ""
	element := numberedElement(ctx, env, body, tag, override, suffix)
	if !qed {
		element = keepTogether(element, body)
	}
	lines = append(lines, theorems.WithQedMark(ctx, element))
	return strings.Join(lines, "\n")
}

// numberedElement: a numbered equation as markup. A \qedhere mark waiting is
// printed beside the equation, left of its tag.
func numberedElement(ctx *core.Ctx, env core.Env, body string, tag *Tag, override *string, suffix string) string {
	shown := tag
	if override != nil && *override != tag.Text {
		shown = &Tag{Text: *override}
	}
	switch {
	case ctx.Qed.Pending() != "":
		return theorems.QedEquation("#math.equation(block: true, numbering: _ => "+shown.numbering()+", $"+body+"$)"+suffix, theorems.TakeQedMark(ctx), &shown.Text, ctx.Page.TagsLeft)
	case override != nil:
		return "#math.equation(block: true, numbering: _ => " + shown.numbering() + ", $" + body + "$)" + suffix
	case env.TheoremDepth > 0:
		return "#math.equation(block: true, $" + body + "$)" + suffix
	}
	return "$ " + body + " $" + suffix
}

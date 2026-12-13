package typstsource

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// Block structure of the source-faithful writer (TypstSourceBlocks): displays, theorems,
// proofs, lists, floats and tables.

var (
	alignment     = regexp.MustCompile(`<mtable class="(?:align|gather|alignat|flalign|multline|split|eqnarray)`)
	boldHead      = regexp.MustCompile(`\A[ \t\n\v\f\r]*(\p{L}+\.?)[ \t\n\v\f\r]+([\p{L}\p{N}][\p{L}\p{N}.]*?)[ \t\n\v\f\r]*\z`)
	itemLabel     = regexp.MustCompile(`\A[ \t\n\v\f\r]*(\(?)([0-9ivxlcIVXLC]+|[a-zA-Z])([.)])?[ \t\n\v\f\r]+`)
	bullet        = regexp.MustCompile(`\A[ \t\n\v\f\r]*[•·∙◦▪–\-*][ \t\n\v\f\r]+`)
	captionHead   = regexp.MustCompile(`\A[ \t\n\v\f\r]*(\p{L}+\.?)[ \t\n\v\f\r]+([\p{L}\p{N}][\p{L}\p{N}.]*?)[ \t\n\v\f\r]*([:.])[ \t\n\v\f\r]*`)
	proofHead     = regexp.MustCompile(`\A[ \t\n\v\f\r]*(Proof(?: of(?:[ \x00][^.:]*(?:\.[0-9][^.:]*)*)?)?)([.:])[ \t\n\v\f\r]*`)
	proofEnd      = regexp.MustCompile(`[ \t\n\v\f\r]*(?:□|∎|QED|\\\[QED\\\])([ \t\n\v\f\r\]]*)\z`)
	nonIdentifier = regexp.MustCompile(`[^a-z0-9]`)
)

// alnumLabel: a parenthesised letter-and-number label "(A1)" opening an unordered item.
var alnumLabel = regexp.MustCompile(`\A[ \t\n\v\f\r]*\([a-zA-Z][0-9]+\)[ \t\n\v\f\r]+`)

var restated = []string{"restatable", "document"}

var reserved = []string{"align", "block", "box", "cite", "figure", "footnote", "heading", "image", "link", "list", "enum",
	"table", "terms", "text", "ref", "proof", "abstract", "bibitem", "math", "par", "emph", "strong", "raw", "quote",
	"outline", "title", "grid", "stack", "page", "place"}

var cellAlignments = map[string]string{"l": "left", "c": "center", "r": "right", "d": "right"}

// ---- displays ----

// maxKeptRows: a display of at most this many rows is shorter than about a
// third of a page, too short to need the break between rows LaTeX allows a
// long align: it is kept together (keepTogether). A taller display may break
// between its rows, as LaTeX's does.
const maxKeptRows = 10

// keepTogether: a short multi-row display as one unbreakable block, so no
// page foot takes its first rows and leaves the rest at the next page's head
// (papers/0036: the definitions after eq. (3) split so). What the display
// prints is unchanged: the same element, centred in the block's full width
// (a shrink-to-fit block would left-align it). A display taller than the
// limit stays breakable: an unbreakable block taller than its page overflows.
func keepTogether(element, body string) string {
	if rows := strings.Count(body, "\\\n") + 1; rows > 1 && rows <= maxKeptRows {
		return "#block(breakable: false, width: 100%)[" + element + "]"
	}
	return element
}

// maxStickyRunes: a lead-in longer than this (about two lines) is not made
// sticky. Typst moves a whole sticky paragraph to the next page, leaving a
// gap at the foot, where TeX moves only its last line(s).
const maxStickyRunes = 160

// stickyLeadIn: the paragraph leading into a display, wrapped sticky, so
// Typst keeps it with the display that follows: as TeX's \predisplaypenalty
// keeps at least the lead-in's last line with a display that would otherwise
// start the next page alone (papers/0036: "where" and "and" are such
// one-line lead-ins). Only a plain body paragraph: a head, a bibliography
// or front-matter line, a proof's run-in head paragraph, or a paragraph in
// a float, caption or note keeps its present form.
func (e *exporter) stickyLeadIn(output, id, nextID string) string {
	if output == "" || nextID == "" || e.consumed[nextID] {
		return output
	}
	if utf8.RuneCountInString(output) > maxStickyRunes {
		return output
	}
	node, next := e.node(id), e.node(nextID)
	if node.Type != "paragraph" || next.Type != "display_math" {
		return output
	}
	if e.floatDepth > 0 || e.noteDepth > 0 {
		return output
	}
	if e.scopeDepth > 0 && e.theoremDepth == 0 {
		// Scoped paragraphs keep their form, except a proof body's own
		// paragraphs after its head paragraph (which runs in after "Proof.").
		parentID, ok := e.parents[id]
		if !ok || e.node(parentID).Type != "proof" {
			return output
		}
		if siblings := e.node(parentID).Children; len(siblings) > 0 && siblings[0] == id {
			return output
		}
	}
	if _, heading := e.headingInfo[id]; heading {
		return output
	}
	if len(e.bibliography[id]) > 0 || slices.Contains(e.frontBlocks, id) || slices.Contains(e.abstractBlocks, id) {
		return output
	}
	if e.styledBib != nil && e.styledBib.blocks[id] {
		return output
	}
	if node.Align != nil || e.algorithmParagraph(node) {
		return output
	}
	return "#block(sticky: true)[" + output + "]"
}

// nextSibling: the sibling following id in its parent's sequence, or "".
func (e *exporter) nextSibling(id string) string {
	parentID, ok := e.parents[id]
	if !ok {
		return ""
	}
	siblings := e.node(parentID).Children
	if at := slices.Index(siblings, id); at >= 0 && at+1 < len(siblings) {
		return siblings[at+1]
	}
	return ""
}

func (e *exporter) display(node *paperdoc.Node) string {
	if group := e.alignmentGroup(node); len(group) > 1 {
		if output, ok := e.mergedDisplay(group); ok {
			for _, follower := range group[1:] {
				e.consumed[follower.ID] = true
			}
			return output
		}
	}
	spans := node.Content
	index := e.displayFormula(spans)
	if index < 0 {
		// A display set as a table (an equation in a minipage in a tabular) has no formula to carry its
		// label: the label marks the place, and its references print LaTeX's number through a link.
		return joinPresent("\n", e.inline(spans, node.ID, 0), e.anchors(node))
	}
	math := e.node(reqStr(spans[index].Node, "node"))
	rows := []*paperdoc.Node{}
	for _, id := range math.Children {
		if child := e.node(id); child.Type == "math_row" {
			rows = append(rows, child)
		}
	}
	tagged := []*paperdoc.Node{}
	for _, row := range rows {
		if strip(ptrText(row.Tag)) != "" {
			tagged = append(tagged, row)
		}
	}
	if len(tagged) > 1 {
		return e.displayRows(node, math, rows)
	}
	tag := e.displayTag(node, math, tagged, spans, index)
	candidates := e.displayCandidates(node, rows)
	label := e.pickLabel(candidates, tag)
	return joinPresent("\n", e.equation(e.displayBody(math), tag, label), e.anchorsOf(candidates, ""))
}

// displayTag: a display's printed tag, first source winning: its tag paragraph's, a tagged
// row's, a text span's, a neighbouring math span's, or its formula's equation-label cells.
func (e *exporter) displayTag(node, math *paperdoc.Node, taggedRows []*paperdoc.Node, spans []*paperdoc.Span, index int) *string {
	tags := slices.Clone(e.tags[node.ID])
	for _, row := range taggedRows {
		tags = append(tags, rowTag(row))
	}
	for _, span := range spans {
		if text := strip(ptrText(span.Text)); span.Type == "text" && isTagText(text) {
			tags = append(tags, text)
		}
	}
	tags = append(tags, e.mathTags(spans, index)...)
	for _, text := range e.math.labelTags(reqStr(math.MathML, "mathml")) {
		if text != "" {
			tags = append(tags, text)
		}
	}
	if len(tags) > 0 {
		return &tags[0]
	}
	return nil
}

// displayCandidates: the labels a display may carry: its own, its tag paragraph's ((16) set
// beside it) and its rows'.
func (e *exporter) displayCandidates(node *paperdoc.Node, rows []*paperdoc.Node) []string {
	names := slices.Concat(e.labelsByTarget[node.ID], e.tagLabels[node.ID])
	for _, row := range rows {
		names = append(names, e.labelsByTarget[row.ID]...)
	}
	return names
}

// pickLabel: the element's label among the candidates: the first whose LaTeX number is the
// printed tag (a subequation row's (9a) over its group's (9)), else the first. A claimed label
// is another element's.
func (e *exporter) pickLabel(candidates []string, tag *string) string {
	free := slices.DeleteFunc(slices.Clone(candidates), func(name string) bool { return e.claimedLabels[name] })
	if len(free) == 0 {
		return ""
	}
	if tag != nil {
		for _, name := range free {
			if comparableNumber(e.labelNumber(name)) == comparableNumber(*tag) {
				return name
			}
		}
	}
	return free[0]
}

// displayFormula is the index of the display's own formula: its block formula, not an inline
// formula of a tag typeset with math (\tag{$A$} reads "(" 𝐴 ")" beside it); else its first formula.
func (e *exporter) displayFormula(spans []*paperdoc.Span) int {
	first := -1
	for index, span := range spans {
		if span.Type != "math" {
			continue
		}
		if strings.Contains(ptrText(e.node(reqStr(span.Node, "node")).MathML), `display="block"`) {
			return index
		}
		if first < 0 {
			first = index
		}
	}
	return first
}

// mathTags: the spans before or after the display formula that hold a formula and print "(…)"
// are a tag typeset with math, read as its characters ((A) for \tag{$A$}).
func (e *exporter) mathTags(spans []*paperdoc.Span, display int) []string {
	tags := []string{}
	for _, part := range [][]*paperdoc.Span{spans[:display], spans[display+1:]} {
		if !slices.ContainsFunc(part, func(span *paperdoc.Span) bool { return span.Type == "math" }) {
			continue
		}
		if tag, ok := e.tagText(part); ok {
			tags = append(tags, tag)
		}
	}
	return tags
}

// rowTag: a math row's recorded tag as LaTeX printed it: a bare tag (\qedhere's □, a
// \tag* symbol) stays bare; only a tag recorded with its parentheses keeps them.
func rowTag(row *paperdoc.Node) string {
	return strip(ptrText(row.Tag))
}

// displayRows: a multi-row display whose rows carry their own numbers is one display:
// Typst numbers whole equations, so each row's tag prints as a final alignment cell and
// the equation itself is unnumbered; the rows' labels are link targets after it.
func (e *exporter) displayRows(node, math *paperdoc.Node, rows []*paperdoc.Node) string {
	cells, ok := e.math.rows(reqStr(math.MathML, "mathml"))
	candidates := e.displayCandidates(node, rows)
	// A pending \qedhere mark rides on the last row's line only.
	qedMark := e.pendingQedMark
	e.pendingQedMark = ""
	// Rows the MathML does not give one by one: one equation, its row numbers not written
	// (counted in the report); its labels are link targets after it.
	if !ok || len(cells) != len(rows) {
		e.collapsed++
		e.pendingQedMark = qedMark
		return joinPresent("\n", e.equation(e.displayBody(math), nil, ""), e.anchorsOf(candidates, ""))
	}
	if output, merged := e.mergedDisplay([]*paperdoc.Node{node}); merged {
		return output
	}
	e.collapsed++
	return joinPresent("\n", e.equation(e.displayBody(math), nil, ""), e.anchorsOf(candidates, ""))
}

// alignFamilyEnvironments are the environments whose rows LaTeX numbers one by one.
var alignFamilyEnvironments = alignFamilySet()

func alignFamilySet() map[string]bool {
	set := map[string]bool{}
	names := "align align* aligned alignedat alignat alignat* flalign flalign* gather gather* gathered multline multline* eqnarray eqnarray* split"
	for name := range strings.FieldsSeq(names) {
		set[name] = true
	}
	return set
}

// alignmentGroup: the consecutive sibling displays of one alignment environment
// instance (the same semantics entity), starting at node: an align recorded as one
// display per row (papers/0060, papers2/0252).
func (e *exporter) alignmentGroup(node *paperdoc.Node) []*paperdoc.Node {
	if node.Type != "display_math" || node.Semantics == nil {
		return nil
	}
	entity, ok := semanticsEntity(node.Semantics)
	if !ok || !alignFamilyEnvironments[ptrText(node.Semantics.Environment)] {
		return nil
	}
	parentID, ok := e.parents[node.ID]
	if !ok {
		return nil
	}
	parent := e.node(parentID)
	if parent == nil {
		return nil
	}
	at := slices.Index(parent.Children, node.ID)
	if at < 0 {
		return nil
	}
	group := []*paperdoc.Node{node}
	// A follower consumed by an earlier pass's merge (the writer renders twice)
	// still belongs to the group; within one pass its own render is skipped by
	// the consumed check in renderKind.
	for _, id := range parent.Children[at+1:] {
		sibling := e.node(id)
		if sibling == nil || sibling.Type != "display_math" || sibling.Semantics == nil {
			break
		}
		other, ok := semanticsEntity(sibling.Semantics)
		if !ok || other != entity || ptrText(sibling.Semantics.Environment) != ptrText(node.Semantics.Environment) {
			break
		}
		group = append(group, sibling)
	}
	return group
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
func (e *exporter) mergedDisplay(group []*paperdoc.Node) (string, bool) {
	rows, plain, tagTexts := []string{}, []string{}, []string{}
	candidates := []string{}
	quoter := newBracketQuoter()
	for _, display := range group {
		cells, mathRows, spans, index, ok := e.mergedRows(display)
		if !ok {
			return "", false
		}
		tags := e.mergedRowTags(display, spans, index, mathRows)
		own := e.displayCandidates(display, mathRows)
		candidates = append(candidates, own...)
		e.recordMergedLabels(own, mathRows, tags)
		for i, row := range cells {
			tagged, bare := e.mergedRowText(row, tags[i], quoter)
			rows, plain = append(rows, tagged), append(plain, bare)
			if tags[i] != "" {
				tagTexts = append(tagTexts, quote(tags[i]))
			}
		}
	}
	body := strings.Join(rows, " \\\n  ")
	// <ltd-aligned> marks a merged display for the acceptance checker, whose marker
	// build splits it back into per-row segments by that label alone (an element
	// keeps only its last label, so it cannot also carry <ltd-nonumber>; the
	// preamble suppresses numbering for <ltd-aligned> instead).
	display := "$ " + body + " $ <ltd-aligned>"
	if len(tagTexts) > 0 {
		// The numbers stand at the edge LaTeX sets them (the right, or the left for a leqno
		// document): ltd-aligned-tags pads the tag column to the block's width (the marker
		// build turns it off), the tag cell first when the numbers are on the left.
		display = "#ltd-aligned-tags((" + strings.Join(tagTexts, ", ") + ",), math.equation(block: true, numbering: none, $ " +
			strings.Join(plain, " \\\n  ") + " $), pad => [" + display + "])"
	}
	return joinPresent("\n", keepTogether(display, body), e.anchorsOf(candidates, "")), true
}

// mergedRows: one display's printed cells row by row, with its recorded math
// rows and spans for tags and labels. False when the formula or its rows are
// not there one by one.
func (e *exporter) mergedRows(display *paperdoc.Node) ([][]string, []*paperdoc.Node, []*paperdoc.Span, int, bool) {
	spans := display.Content
	index := e.displayFormula(spans)
	if index < 0 {
		return nil, nil, nil, 0, false
	}
	math := e.node(reqStr(spans[index].Node, "node"))
	if math == nil {
		return nil, nil, nil, 0, false
	}
	mathRows := []*paperdoc.Node{}
	for _, id := range math.Children {
		if child := e.node(id); child != nil && child.Type == "math_row" {
			mathRows = append(mathRows, child)
		}
	}
	cells, ok := e.math.rows(reqStr(math.MathML, "mathml"))
	if !ok || len(cells) == 0 || len(cells) != len(mathRows) {
		return nil, nil, nil, 0, false
	}
	return cells, mathRows, spans, index, true
}

// rowLabelTags: the display formula's equation-label cells, one per row (nil off a formula).
func (e *exporter) rowLabelTags(spans []*paperdoc.Span, index int) []string {
	if index < 0 || index >= len(spans) {
		return nil
	}
	math := e.node(reqStr(spans[index].Node, "node"))
	if math == nil {
		return nil
	}
	return e.math.labelTags(reqStr(math.MathML, "mathml"))
}

// mergedRowTags: each math row's tag as the model records it; a one-row display
// also takes its recorded and printed tags, first one winning.
func (e *exporter) mergedRowTags(display *paperdoc.Node, spans []*paperdoc.Span, index int, mathRows []*paperdoc.Node) []string {
	tags := make([]string, len(mathRows))
	// A row whose tag stands only in its :equation-label cell takes it from there.
	labelled := e.rowLabelTags(spans, index)
	for i, row := range mathRows {
		if strip(ptrText(row.Tag)) != "" {
			tags[i] = rowTag(row)
		} else if i < len(labelled) && labelled[i] != "" {
			tags[i] = labelled[i]
		}
	}
	if len(mathRows) == 1 {
		list := slices.Clone(e.tags[display.ID])
		for _, tag := range tags {
			if tag != "" {
				list = append(list, tag)
			}
		}
		for _, span := range spans {
			if text := strip(ptrText(span.Text)); span.Type == "text" && isTagText(text) {
				list = append(list, text)
			}
		}
		list = append(list, e.mathTags(spans, index)...)
		if len(list) > 0 {
			tags[0] = list[0]
		}
	}
	return tags
}

// recordMergedLabels: a merged display's row labels name their row's number, so
// references print it through the usual anchor path.
func (e *exporter) recordMergedLabels(own []string, mathRows []*paperdoc.Node, tags []string) {
	if e.labelNumbers == nil {
		return
	}
	for _, name := range own {
		if number := e.labelNumber(name); number != "" {
			e.labelNumbers[name] = number
		}
	}
	for i, row := range mathRows {
		if tags[i] == "" {
			continue
		}
		bare := strings.TrimSuffix(strings.TrimPrefix(tags[i], "("), ")")
		for _, name := range e.labelsByTarget[row.ID] {
			e.labelNumbers[name] = bare
		}
	}
}

// mergedRowText: one row's cells joined by &, its tag (if any) as a quoted cell at the
// edge LaTeX sets it: the final cell, padded to the block's right edge, or the first
// cell with the pad in the formula's first cell when the numbers are on the left
// (eqnumbers.go). A tag can carry words (a \tag annotation), which bare in math would be
// unknown variables; as a string it prints the same glyphs the old numbering
// function printed.
func (e *exporter) mergedRowText(row []string, tag string, quoter *bracketQuoter) (tagged, plain string) {
	for j, cell := range row {
		row[j] = quoter.quote(cell)
	}
	plain = strings.Join(row, " & ")
	if tag == "" {
		return plain, plain
	}
	if e.page.tagsLeft {
		if plain == "" {
			return quote(tag), plain
		}
		return quote(tag) + " & #h(pad) " + plain, plain
	}
	tagged = plain
	if tagged != "" {
		tagged += " & "
	}
	return tagged + "#h(pad) " + quote(tag), plain
}

func (e *exporter) displayBody(math *paperdoc.Node) (body string) {
	defer e.lost(math.ID, &body)
	mathml := reqStr(math.MathML, "mathml")
	if alignment.MatchString(mathml) {
		if rows, ok := e.math.rows(mathml); ok {
			joined := make([]string, len(rows))
			for index, row := range rows {
				joined[index] = strings.Join(row, " & ")
			}
			return strings.Join(joined, " \\\n  ")
		}
	}
	return e.math.convert(mathml)
}

func (e *exporter) equation(body string, tag *string, label string) string {
	if tag == nil {
		if mark := e.takeQedMark(); mark != "" {
			return qedEquation("#math.equation(block: true, numbering: none, $"+body+"$) <ltd-nonumber>", mark, nil, e.page.tagsLeft)
		}
		// In a theorem body the bare form is at the styling's mercy and can be set
		// inline in the text flow (papers/0089): a display stays a display.
		if e.theoremDepth > 0 {
			return keepTogether(e.withQedMark("#math.equation(block: true, numbering: none, $"+body+"$) <ltd-nonumber>"), body)
		}
		return keepTogether(e.withQedMark("$ "+body+" $ <ltd-nonumber>"), body)
	}
	directive := e.equations.next(*tag)
	lines := []string{}
	if directive.mode != nil {
		if e.scopeDepth > 0 {
			e.scopeSwitched = true
		}
		lines = append(lines, e.scoped("#set math.equation(numbering: "+e.equations.numbering(*directive.mode)+")"))
		if directive.mode.kind == "sectioned" {
			lines = append(lines, e.resetBySection("counter(math.equation)"))
		}
	}
	if directive.update != nil {
		lines = append(lines, "#counter(math.equation).update("+directive.update.String()+")")
	}
	// A footnote is set with the document's first styles, before the numbering's #set: its
	// equations print and count only with a numbering of their own.
	// The same holds in a block whose numbering #set is hoisted out: where the numbering changes inside
	// it, the hoisted sets of one block collapse into the last, so each equation carries its own
	// (papers6/1404: (i) and (ii) in one lemma).
	override := directive.override
	if override == nil && (e.noteDepth > 0 || e.scopeSwitched) {
		override = tag
	}
	if label != "" {
		if e.equationLabels == nil {
			e.equationLabels = map[string]bool{}
		}
		e.equationLabels[label] = true
		e.labelNumbers[label] = strings.TrimSuffix(strings.TrimPrefix(*tag, "("), ")")
		// A numbering function prints the whole tag, parentheses included, where a reference
		// to it is set: (@eq) would print ((5a)).
		if override != nil {
			e.labelNumbers[label] = *override
		}
	}
	suffix := e.labelSuffix(label, true, tag)
	// A \qedhere mark's element already sits in its own block or grid: it is
	// not wrapped again (numberedElement takes the mark).
	qed := e.pendingQedMark != ""
	element := e.numberedElement(body, tag, override, suffix)
	if !qed {
		element = keepTogether(element, body)
	}
	lines = append(lines, e.withQedMark(element))
	return strings.Join(lines, "\n")
}

// numberedElement: a numbered equation as markup. A \qedhere mark waiting is
// printed beside the equation, left of its tag.
func (e *exporter) numberedElement(body string, tag, override *string, suffix string) string {
	switch {
	case e.pendingQedMark != "":
		shown := tag
		if override != nil {
			shown = override
		}
		return qedEquation("#math.equation(block: true, numbering: _ => "+typstString(*shown)+", $"+body+"$)"+suffix, e.takeQedMark(), shown, e.page.tagsLeft)
	case override != nil:
		return "#math.equation(block: true, numbering: _ => " + typstString(*override) + ", $" + body + "$)" + suffix
	case e.theoremDepth > 0:
		return "#math.equation(block: true, $" + body + "$)" + suffix
	}
	return "$ " + body + " $" + suffix
}

// resetBySection: from here the counter restarts at each top-level section; the line records it.
func (e *exporter) resetBySection(counter string) string {
	if !slices.Contains(e.sectioned, counter) {
		e.sectioned = append(e.sectioned, counter)
	}
	return "#ltd-reset.update(a => a + (" + counter + ",))"
}

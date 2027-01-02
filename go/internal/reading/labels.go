package reading

import (
	"regexp"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/evidence"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

// The label targets of ReadingLabelTargets: the blocks a label names when its target
// context holds no block of its own: captions, headings, formulas and pictures the reading
// finds around the label.

// rubySpace is Ruby's \s: ASCII whitespace with the vertical tab.
const rubySpace = `[ \t\n\v\f\r]`

var (
	sectionCounters = []string{"chapter", "section", "subsection", "subsubsection"}
	equationNumber  = regexp.MustCompile(`\A\d+[a-z]?\z`)
)

func (e *Evidence) entityBlocks(entity any) []*Block {
	return e.blocksWhere(func(block *Block) bool { return equalValues(block.Entity, entity) })
}

func one(blocks []*Block) []*Block {
	if len(blocks) == 1 {
		return blocks
	}
	return []*Block{}
}

func textOf(block *Block, test func(*Span) bool) string {
	parts := []*Span{}
	for _, span := range block.Content {
		if test(span) {
			parts = append(parts, span)
		}
	}
	return joinedText(parts)
}

// boxedCaptionBlocks: a caption typeset in a box that flows with its figure (wrapfig) is
// read in the figure's own paragraph context, where the label also runs: its one block there.
func (e *Evidence) boxedCaptionBlocks(label *LabelRecord) []*Block {
	caption := false
	for _, row := range e.input.Diagnostics {
		caption = caption || (row.Code == "caption_context" && equalValues(row.Entity, label.TargetEntity))
	}
	if !caption {
		return []*Block{}
	}
	own := e.entityBlocks(label.Entity)
	// The caption is the block that starts with its name and number (Figure 3:).
	opening := regexp.MustCompile(`\A` + rubySpace + `*\p{L}+\.?` + rubySpace + `+` + regexp.QuoteMeta(label.Number) + `\b`)
	opens := func(blocks []*Block) []*Block {
		captions := []*Block{}
		for _, block := range blocks {
			if opening.MatchString(textOf(block, func(span *Span) bool { return span.Type == "text" })) {
				captions = append(captions, block)
			}
		}
		return captions
	}
	if len(own) == 1 {
		// A wrapfigure's picture paragraph runs the label while the caption sits in a block of its own.
		if len(opens(own)) == 0 {
			if capBlocks := one(opens(e.entityBlocks(label.TargetEntity))); len(capBlocks) == 1 {
				return capBlocks
			}
		}
		return own
	}
	return one(opens(own))
}

func (e *Evidence) unownedLabelBlocks(label *LabelRecord) []*Block {
	for _, find := range []func(*LabelRecord) []*Block{e.countedCellBlocks, e.richCaptionBlocks, e.followingCaptionBlocks, e.printedTagBlocks, e.precedingFormulaBlocks,
		e.ownSubfigureBlocks, e.ownCaptionLineBlocks, e.unobservedItemBlocks, e.algorithmicLineBlocks,
		e.pageAnchorBlocks, e.countedParagraphBlocks} {
		if blocks := find(label); len(blocks) > 0 {
			return blocks
		}
	}
	return []*Block{}
}

// leadingText is the text of a block's opening run of text spans, after any leading drawn
// rule ornaments. Only a non-text rule that paints is ignored; every other node ends the run.
func leadingText(block *Block) string {
	return leadingTextOf(block.Content)
}

func leadingTextOf(spans []*Span) string {
	parts := []*Span{}
	for _, span := range spans {
		if len(parts) == 0 && isDrawnRule(span) {
			continue
		}
		if span.Type != "text" {
			break
		}
		parts = append(parts, span)
	}
	return joinedText(parts)
}

// ownCaptionLineBlocks: a caption a package sets as a line of its own (algorithm2e's
// "Algorithm 1: ...", with no caption context) names the label in the same context: the one
// block opening with its number. An algorithm2e line label (AlgoLine) names the line its
// number opens ("2compute ...").
func (e *Evidence) ownCaptionLineBlocks(label *LabelRecord) []*Block {
	entity := label.Entity
	if own := e.captionLineBlocks(label, entity); len(own) > 0 {
		return own
	}
	// The caption may run on the other side of its caption context (the float's entity or the
	// caption's own: papers2/0372's table labels, algorithm2e's label before \caption).
	if partner := e.captionPartner(entity); partner != nil && positive(partner) {
		if caption := e.captionLineBlocks(label, partner); len(caption) > 0 {
			return caption
		}
	}
	if opened := e.openedCaptionLineBlocks(label); len(opened) > 0 {
		return opened
	}
	if named := e.namedCaptionLineBlocks(label); len(named) > 0 {
		return named
	}
	return e.unnumberedBoxBlocks(label)
}

// openedCaptionLineBlocks: an algorithm2e label between \begin{algorithm} and its \caption sits in
// the entity around the float (the environment steps its counter when it opens, so the label is
// valid there): the caption of the algorithm context opened next after the label names it, when
// it prints the label's number (arXiv hunt 1910.00048, 2211.05935, 2109.13042).
func (e *Evidence) openedCaptionLineBlocks(label *LabelRecord) []*Block {
	var opened *DiagnosticRecord
	for _, row := range e.input.Diagnostics {
		if row.Code != "caption_context" || row.Category != "algocf" || !less(label.Seq, row.Seq) {
			continue
		}
		if opened == nil || less(row.Seq, opened.Seq) {
			opened = row
		}
	}
	if opened == nil {
		return []*Block{}
	}
	if caption := e.captionLineBlocks(label, opened.Entity); len(caption) > 0 {
		return caption
	}
	if positive(opened.Float) {
		return e.captionLineBlocks(label, opened.Float)
	}
	return []*Block{}
}

// captionPartner is the other side of a caption context: the float of a caption entity, or the
// caption entity of a float; nil when no caption context names the entity.
func (e *Evidence) captionPartner(entity any) any {
	for _, row := range e.input.Diagnostics {
		if row.Code != "caption_context" {
			continue
		}
		if equalValues(row.Entity, entity) && row.Float != nil && positive(row.Float) {
			return row.Float
		}
		if equalValues(row.Float, entity) {
			return row.Entity
		}
	}
	return nil
}

// captionLineBlocks: the one block of entity that opens with the label's printed caption line.
// Two statements of one number in the entity ("Remark 6.4.1:" and "Example 6.4.1:", books/0006)
// leave the one whose name is the label's counter.
func (e *Evidence) captionLineBlocks(label *LabelRecord, entity any) []*Block {
	opens := captionLineOpening(label)
	if opens == nil {
		return []*Block{}
	}
	own := e.blocksWhere(func(block *Block) bool {
		return equalValues(block.Entity, entity) && opens(captionText(block))
	})
	if named := namedByCounter(own, label); len(own) > 1 && len(named) == 1 {
		return named
	}
	return one(own)
}

// namedCaptionLineBlocks: a statement whose head is set into the next paragraph of another context
// (a remark opening with a list: its head runs in the first item, papers2/0414; an example opening
// with a list in books/0006) names the one block of the document that opens with its caption line
// under its counter's name ("Remark 1 (...)." for remark 1).
func (e *Evidence) namedCaptionLineBlocks(label *LabelRecord) []*Block {
	opens := captionLineOpening(label)
	if opens == nil || strings.HasPrefix(label.Anchor, "AlgoLine.") || label.Counter == "" {
		return []*Block{}
	}
	return one(namedByCounter(e.blocksWhere(func(block *Block) bool { return opens(captionText(block)) }), label))
}

// captionText is the text a caption line opens with: the opening run of text spans after the
// pictures a class sets first in the caption paragraph (aipproc's figure and its "FIGURE 1." caption,
// papers3/0852).
func captionText(block *Block) string {
	spans := block.Content
	start := 0
	for start < len(spans) && (spans[start].Type == "image" || spans[start].Type == "rendered_graphic") {
		start++
	}
	return leadingTextOf(spans[start:])
}

// namesCounter: a caption name is the counter's ("Remark" of remark), or a word of a class's own
// counter name ("Algorithm" of MYalgorithmic, papers5/1242).
func namesCounter(word, counter string) bool {
	if counter == "" {
		return false
	}
	return strings.EqualFold(word, counter) || len(word) >= 4 && strings.Contains(strings.ToLower(counter), strings.ToLower(word))
}

func isHeading(block *Block) bool {
	return block.Type == "heading" || block.Type == "section"
}

// captionWord is the name a caption line opens with ("Remark" of "Remark 1.").
var captionWord = regexp.MustCompile(`\A` + rubySpace + `*(\p{L}+)`)

// namedByCounter: the blocks whose caption line opens with the label's counter as its name.
func namedByCounter(blocks []*Block, label *LabelRecord) []*Block {
	counter := label.Counter
	named := []*Block{}
	for _, block := range blocks {
		word := captionWord.FindStringSubmatch(captionText(block))
		// A heading is named by the whole counter only: part I of an exercise (ProbPart) is not "PART I" of the book (books/0014).
		if word != nil && namesCounter(word[1], counter) && (!isHeading(block) || strings.EqualFold(word[1], counter)) {
			named = append(named, block)
		}
	}
	return named
}

// captionLineOpening: the test of a text opening with the label's printed caption line; nil when the
// label prints none (no literal number, an equation or a sectioning label).
func captionLineOpening(label *LabelRecord) func(string) bool {
	number := evidence.LiteralNumber(label.Number)
	counter := label.Counter
	if number == nil || *number == "" || slices.Contains([]string{"equation", "chapter", "section", "subsection", "subsubsection"}, counter) {
		return nil
	}
	escaped := regexp.QuoteMeta(*number)
	// The number ends at a separator ("Table 1:", "Lemma 5.2."), at a parenthetical title ("Lemma 5.1
	// (Lovász Local Lemma).", papers4/1105) or at the caption's first word ("Table 1 Stellar wind…",
	// a class with no separator, papers2/0352).
	caption := regexp.MustCompile(`\A` + rubySpace + `*\p{L}+` + rubySpace + `+` + escaped +
		`(?:` + rubySpace + `*[:.]|` + rubySpace + `+[(\p{Lu}])`)
	if !strings.HasPrefix(label.Anchor, "AlgoLine.") {
		return caption.MatchString
	}
	return func(text string) bool {
		// \A\s*NUMBER(?!\d), without the lookahead RE2 lacks.
		rest := strings.TrimLeft(text, " \t\n\v\f\r")
		if !strings.HasPrefix(rest, *number) {
			return false
		}
		rest = rest[len(*number):]
		return rest == "" || rest[0] < '0' || rest[0] > '9'
	}
}

// sectionCounterOf is the counter of a label or, where a class records none (emulateapj's
// \section), the sectioning counter its anchor names ("section.3").
func sectionCounterOf(label *LabelRecord) string {
	if label.Counter != "" {
		return label.Counter
	}
	name, _, found := strings.Cut(label.Anchor, ".")
	if found && slices.Contains(sectionCounters, name) {
		return name
	}
	// An appendix section's anchor names the appendix (hyperref's appendix.A); it is a section
	// that prints a letter (papers4/1072 app:bin, papers5/1210, papers2/0372).
	if found && name == "appendix" {
		return "section"
	}
	return ""
}

// printedNumber: the text opens with the whole number, so "3" names a heading of "3. Title"
// but not one of "3.1 Title" (that is another counter's heading).
func printedNumber(text, number string) bool {
	text = strings.TrimLeft(text, " \t\n\v\f\r")
	if !strings.HasPrefix(text, number) {
		return false
	}
	rest := text[len(number):]
	if rest == "" {
		return true
	}
	if rest[0] >= '0' && rest[0] <= '9' {
		return false
	}
	// A lettered number (an appendix's A) ends where a word would go on: "A. BINNING", not
	// "ACKNOWLEDGMENTS".
	if last := number[len(number)-1]; isASCIILetter(last) && isASCIILetter(rest[0]) {
		return false
	}
	// "3.1" is another counter's heading; a class may print its own counter as "3." first.
	return rest[0] != '.' || len(rest) == 1 || rest[1] < '0' || rest[1] > '9'
}

// ownSubfigureBlocks: a subfigure label whose subcaption is not observed (subfig's
// \subfloat) names the subfigure it runs in: its one block. When the float's pictures share
// several blocks (\subfloat[] sets an empty subcaption, only the mark "(a)" under each picture:
// papers6/1147), it names the one block holding its own mark as a text of its own.
func (e *Evidence) ownSubfigureBlocks(label *LabelRecord) []*Block {
	if !subfloatCounter(label.Counter) {
		return []*Block{}
	}
	blocks := e.entityBlocks(label.Entity)
	if len(blocks) == 1 {
		return blocks
	}
	number := evidence.LiteralNumber(label.Number)
	if number == nil {
		return []*Block{}
	}
	opening := subfloatOpening(*number)
	if opening == "" {
		return []*Block{}
	}
	return one(blocksWhere(blocks, func(block *Block) bool {
		return slices.ContainsFunc(block.Content, func(span *Span) bool {
			return span.Type == "text" && strings.TrimSpace(span.Text) == opening
		})
	}))
}

// mainCaptionOpening starts a float's own caption ("Figure 1."): a subfigure label, whose number carries a
// letter, does not name it when the subfigure's own caption is not observed.
var mainCaptionOpening = regexp.MustCompile(`\A` + rubySpace + `*\p{L}+\.?` + rubySpace + `*\d+` + rubySpace + `*[.:]`)

// followingCaptionBlocks: listings (and the subfigure package) write a label before its
// caption: the label names the next caption of its own counter (a subfigure label, of its
// float's).
func (e *Evidence) followingCaptionBlocks(label *LabelRecord) []*Block {
	counter := label.Counter
	for _, row := range e.input.Diagnostics {
		if row.Code != "caption_context" || !less(label.Seq, row.Seq) {
			continue
		}
		category := row.Category
		if (category == counter || category == strings.TrimPrefix(counter, "sub")) && row.Numbered == true {
			blocks := e.entityBlocks(row.Entity)
			if subfloatCounter(counter) && len(blocks) > 0 && mainCaptionOpening.MatchString(leadingText(blocks[0])) {
				continue
			}
			return blocks
		}
	}
	return []*Block{}
}

// precedingFormulaBlocks: an equation label outside an equation context (an eqnarray row)
// names the row it is typeset in: the block of the last formula started before it (a display begins
// before its \label; the formulas that begin after it are the next rows).
func (e *Evidence) precedingFormulaBlocks(label *LabelRecord) []*Block {
	if label.Counter != "equation" || !equationNumber.MatchString(label.Number) {
		return []*Block{}
	}
	// The last formula before the label that the reading holds (not a nested or measured one).
	read := map[any]*Block{}
	for _, block := range e.blocks {
		for _, span := range block.Content {
			if truthy(span.Formula) {
				read[span.Formula] = block
			}
		}
	}
	var candidate *FormulaCandidate
	for _, id := range e.formulas.Keys() {
		row, _ := e.formulas.Get(id)
		if _, held := read[row.Formula]; !held || !less(row.Seq, label.Seq) {
			continue
		}
		if candidate == nil || less(candidate.Seq, row.Seq) {
			candidate = row
		}
	}
	if candidate == nil {
		return []*Block{}
	}
	return []*Block{read[candidate.Formula]}
}

// contextlessBlocks: the block a label names when its context holds none of its own: the display formula of an
// equation set in a box (a run-in heading's label is the print tree's: treeHeadingBlocks).
func (e *Evidence) contextlessBlocks(label *LabelRecord) []*Block {
	return e.boxedEquationBlocks(label)
}

// boxedEquationBlocks: an equation set inside a box (tcolorbox, minipage: arXiv hunt 2411.10972,
// 2312.08696) records its context in the box's entity, which holds no block of its own: the label
// names the display formula that closes right after the label (a formula is recorded when it ends),
// when no other equation context opens between the label and that formula and the label's context
// is the equation's only one before the label.
func (e *Evidence) boxedEquationBlocks(label *LabelRecord) []*Block {
	if label.Counter != "equation" || evidence.LiteralNumber(label.Number) == nil {
		return []*Block{}
	}
	next, contexts := e.equationContexts(label)
	if contexts != 1 {
		return []*Block{}
	}
	read := e.displayMathBlocks()
	candidate := e.closingFormula(label, next, read)
	if candidate == nil {
		return []*Block{}
	}
	return []*Block{read[candidate.Formula]}
}

// equationContexts: how many equation contexts the label's entity has, and the sequence of the first
// equation context after the label.
func (e *Evidence) equationContexts(label *LabelRecord) (next any, contexts int) {
	for _, record := range e.input.Diagnostics {
		if record.Code != "equation_context" || record.Source != "latex-equation-hooks" {
			continue
		}
		switch {
		case less(label.Seq, record.Seq):
			if next == nil || less(record.Seq, next) {
				next = record.Seq
			}
		case equalValues(record.Entity, label.TargetEntity):
			contexts++
		}
	}
	return next, contexts
}

// displayMathBlocks: the block printing each display formula, by formula id.
func (e *Evidence) displayMathBlocks() map[any]*Block {
	read := map[any]*Block{}
	for _, block := range e.blocks {
		for _, span := range block.Content {
			if truthy(span.Formula) && block.Type == "display_math" {
				read[span.Formula] = block
			}
		}
	}
	return read
}

// closingFormula: the read formula set after the label and before next that closes nearest to it.
func (e *Evidence) closingFormula(label *LabelRecord, next any, read map[any]*Block) *FormulaCandidate {
	var candidate *FormulaCandidate
	for _, id := range e.formulas.Keys() {
		row, _ := e.formulas.Get(id)
		_, held := read[row.Formula]
		if !held || !less(label.Seq, row.Seq) || next != nil && !less(row.Seq, next) {
			continue
		}
		if candidate == nil || less(row.Seq, candidate.Seq) {
			candidate = row
		}
	}
	return candidate
}

func (e *Evidence) richCaptionBlocks(label *LabelRecord) []*Block {
	if label.Counter != "" && label.Counter != "table" {
		return []*Block{}
	}
	var caption *RichTableCaptionRecord
	if label.Anchor != "" {
		caption = e.richCaptionRow(label, false, func(row *RichTableCaptionRecord) bool {
			return row.Anchor != nil && row.Anchor != "" && equalValues(row.Anchor, label.Anchor)
		})
	}
	if caption == nil && label.Counter == "" {
		if number := evidence.LiteralNumber(label.Number); number != nil && *number != "" {
			if e.isTableCaptionLabel(label) {
				// A class that records no counter leaves the enclosing section's anchor on a caption
				// label: when positively in a table context or table anchor, the following row whose
				// anchor prints the label's own table number ("table.4" for Table 4) is its caption.
				caption = e.richCaptionRow(label, true, func(row *RichTableCaptionRecord) bool {
					return tableAnchorNumber(row.Anchor) == *number
				})
			} else if isInheritedSectionAnchor(label, *number) {
				return e.followingEntityRichCaptionBlocks(label, *number)
			}
		}
	}
	if caption == nil {
		return []*Block{}
	}
	return e.richCaptionCellBlock(caption.Cell)
}

func (e *Evidence) richCaptionCellBlock(cell any) []*Block {
	for _, block := range e.blocks {
		if hasSpan(block, func(span *Span) bool {
			origin := e.origins[span]
			return origin != nil && origin.HasCell && equalValues(origin.Cell, cell)
		}) {
			return []*Block{block}
		}
	}
	return []*Block{}
}

// richCaptionRow is the last matching caption row before the label (else the first one at or
// after it), or when preferFollowing is true, the first matching row at or after the label (else
// the last one before it).
func (e *Evidence) richCaptionRow(label *LabelRecord, preferFollowing bool, match func(*RichTableCaptionRecord) bool) *RichTableCaptionRecord {
	if e.input == nil {
		return nil
	}
	var caption, following *RichTableCaptionRecord
	for i := range e.input.RichTableCaptions {
		row := &e.input.RichTableCaptions[i]
		if row.Source != tablemodel.RichSource || !match(row) {
			continue
		}
		switch {
		case !less(row.Seq, label.Seq):
			// A label written inside the caption's own argument (aastex's \tablecaption{… \label{…}}) comes before the
			// caption row the longtable records: the first row after it is the label's, when none precedes it.
			if following == nil || less(row.Seq, following.Seq) {
				following = row
			}
		case caption == nil || less(caption.Seq, row.Seq):
			caption = row
		}
	}
	if preferFollowing {
		if following != nil {
			return following
		}
		return caption
	}
	if caption == nil {
		return following
	}
	return caption
}

// tableAnchorNumber is the number a table anchor prints ("4" of hyperref's "table.4").
func tableAnchorNumber(anchor any) string {
	text, _ := anchor.(string)
	number, found := strings.CutPrefix(text, "table.")
	if !found {
		return ""
	}
	return number
}

// printedTheoremBlocks: a theorem prints its number in its head, which a class may set in a
// child context of the theorem's own (amsthm's exercises set the head before the body's
// paragraph: books/0005's "Exercise 1.2.15:" opens a context of its own under the theorem).
// When the label's direct blocks print no such head, the descendant block that opens with the
// number names the theorem.
func (e *Evidence) printedTheoremBlocks(label *LabelRecord, blocks []*Block) ([]*Block, error) {
	number := printedLabelNumber(label)
	if number == "" || printsNumber(blocks, number) {
		return nil, nil
	}
	descendants, err := e.theoremTargetBlocks(label)
	if err != nil {
		return nil, err
	}
	opening := captionOpening(number)
	return one(blocksWhere(descendants, func(block *Block) bool {
		text := leadingText(block)
		return printedNumber(text, number) || opening.MatchString(text)
	})), nil
}

func (e *Evidence) theoremTargetBlocks(label *LabelRecord) ([]*Block, error) {
	entity := label.TargetEntity
	observed := false
	for _, record := range e.input.TheoremContexts {
		observed = observed || (record.Source == "amsthm-arguments" &&
			equalValues(record.Entity, entity) && less(record.Seq, label.Seq))
	}
	if !observed {
		return []*Block{}, nil
	}
	blocks := []*Block{}
	for _, block := range e.blocks {
		current := block.Entity
		for positive(current) && !equalValues(current, entity) {
			parent, ok := e.parents[current]
			if !ok {
				return nil, missingIdentity(current)
			}
			current = parent
		}
		if equalValues(current, entity) {
			blocks = append(blocks, block)
		}
	}
	return blocks, nil
}

func isASCIILetter(char byte) bool {
	return (char >= 'A' && char <= 'Z') || (char >= 'a' && char <= 'z')
}

// headingNumber opens a heading that prints a number of its own ("A. NIGHT LOG", "3.2 Results",
// "IV Methods", "1) Introduction", "a) Details", "(iv) Notes"): an appendix table's label
// (number 4, anchor appendix.A) does not name it (papers2/0372). All callers test heading blocks.
var headingNumber = regexp.MustCompile(`\A(?:(?:\d+|[A-Z]|[IVXLCDM]+)(?:\.\d+)*\.?|(?:\d+|[A-Za-z])\)|\((?i:[ivxlcdm]+)\))(?:` + rubySpace + `|\z)`)

// unnumberedBoxAnchor: the anchors of labels that name a page, a note or front matter, not a box.
var unnumberedBoxAnchor = regexp.MustCompile(`\A(?:Doc-Start|page\.|footnote\.|Hfootnote\.|address\.|Item\.)`)

// boxTitle opens a box whose title prints its name and number ("Focus Box 2: Evaluating ...").
var boxTitle = regexp.MustCompile(`\A` + rubySpace + `*\p{L}+(?:` + rubySpace + `+\p{L}+)*` + rubySpace + `+\d+` + rubySpace + `*:`)

// unnumberedBoxBlocks: a label in a box whose title is typed with its number (a tcolorbox titled
// "Focus Box 2: ...", papers5/1187) records no number and whatever anchor hyperref set last: it
// names the one block of its context that opens with such a title.
func (e *Evidence) unnumberedBoxBlocks(label *LabelRecord) []*Block {
	entity := label.Entity
	if label.Number != "" || label.Counter != "" || !positive(entity) ||
		unnumberedBoxAnchor.MatchString(label.Anchor) {
		return []*Block{}
	}
	return one(e.blocksWhere(func(block *Block) bool {
		return equalValues(block.Entity, entity) && boxTitle.MatchString(leadingText(block))
	}))
}

// isTableCaptionLabel reports whether an uncounted label's anchor or enclosing context
// positively identifies a table target rather than another construct.
func (e *Evidence) isTableCaptionLabel(label *LabelRecord) bool {
	if label.Anchor == "" {
		return false
	}
	if tableAnchorNumber(label.Anchor) != "" {
		return true
	}
	return e.hasTableContext(label)
}

func (e *Evidence) hasTableContext(label *LabelRecord) bool {
	if e.input == nil {
		return false
	}
	for _, row := range e.input.Diagnostics {
		if (row.Code != "float_context" && row.Code != "caption_context") || row.Category != "table" {
			continue
		}
		if matchesTableEntity(row, label.Entity) || matchesTableEntity(row, label.TargetEntity) {
			return true
		}
	}
	return false
}

func matchesTableEntity(row *DiagnosticRecord, entity any) bool {
	if !positiveNumber(entity) {
		return false
	}
	return equalValues(row.Entity, entity) || (row.HasFloat && equalValues(row.Float, entity))
}

var sectionAnchorPrefixes = []string{"appendix", "chapter", "part", "section", "subsection", "subsubsection"}

// isInheritedSectionAnchor reports whether an uncounted, unowned label outside math carries
// an enclosing sectioning anchor whose own number differs from the label's (aastex63's
// \startlongtable\begin{deluxetable*} writes \label before the longtable sets table.N).
func isInheritedSectionAnchor(label *LabelRecord, number string) bool {
	if label.HasTreeHeading || positiveNumber(label.TargetEntity) || truthy(label.Formula) {
		return false
	}
	prefix, suffix, found := strings.Cut(label.Anchor, ".")
	return found && suffix != "" && suffix != number && slices.Contains(sectionAnchorPrefixes, prefix)
}

// followingEntityRichCaptionBlocks returns the block of the immediately following rich_table
// caption in label.Entity when that caption's table anchor prints number.
func (e *Evidence) followingEntityRichCaptionBlocks(label *LabelRecord, number string) []*Block {
	if e.input == nil || !positiveNumber(label.Entity) {
		return []*Block{}
	}
	var next *RichTableCaptionRecord
	var nextBlock *Block
	for i := range e.input.RichTableCaptions {
		row := &e.input.RichTableCaptions[i]
		if row.Source != tablemodel.RichSource || !less(label.Seq, row.Seq) || tableAnchorNumber(row.Anchor) == "" {
			continue
		}
		blocks := e.richCaptionCellBlock(row.Cell)
		if len(blocks) != 1 || !equalValues(blocks[0].Entity, label.Entity) {
			continue
		}
		if next == nil || less(row.Seq, next.Seq) {
			next = row
			nextBlock = blocks[0]
		}
	}
	if next == nil || tableAnchorNumber(next.Anchor) != number {
		return []*Block{}
	}
	return []*Block{nextBlock}
}

func positiveNumber(value any) bool {
	n, ok := numberOf(value)
	return ok && n > 0
}

package reading

import (
	"regexp"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/evidence"
	"github.com/sarielhp/relatex/internal/fold"
	"github.com/sarielhp/relatex/internal/omap"
)

var (
	parenthesized = regexp.MustCompile(`\A\(.+\)\z`)
	subLetter     = regexp.MustCompile(`\A[a-z]\z`)
)

// formulaLabel: a label in an unnumbered display (gather*) carries no equation number: like
// LaTeX, it names the enclosing numbered element (its section), not the formula.
func formulaLabel(label *LabelRecord) bool {
	return truthy(label.Formula) && !label.Enclosing
}

// enclosingLabel: a label in an unnumbered display (gather*, align*) names, like LaTeX, the
// enclosing element (its section or theorem) when its counter says so. A label with a row of its
// own is gated in resolveEnclosing via enclosingMatchesStarredRow so an unnumbered proof
// (books/0004 equation:m:k, counter proof 39) keeps targeting its row's display.
func enclosingLabel(label *LabelRecord) *LabelRecord {
	if !truthy(label.Formula) || !strings.HasSuffix(label.MathEnvironment, "*") || label.Counter == "" || label.Counter == "equation" {
		return nil
	}
	cp := *label
	cp.Enclosing = true
	return &cp
}

func (e *Evidence) resolveEnclosing(label *LabelRecord) (*LabelRecord, []*Block, error) {
	enclosing := enclosingLabel(label)
	if enclosing == nil {
		return nil, nil, nil
	}
	blocks, err := e.targetBlocks(enclosing)
	if err != nil {
		return nil, nil, err
	}
	if truthy(label.MathRow) && !enclosingMatchesStarredRow(label, blocks) {
		return nil, nil, nil
	}
	return enclosing, blocks, nil
}

func (e *Evidence) resolveTargets() error {
	numbers := e.labelNumbers()
	groups := omap.New[any, []*LabelRecord]()
	for _, record := range e.input.Labels {
		labels, _ := groups.Get(record.Name)
		groups.Set(record.Name, append(labels, record))
	}
	for _, name := range groups.Keys() {
		records, _ := groups.Get(name)
		label := e.lastLabel(name, records)
		e.noteRestated(label, numbers)
		if err := e.resolveLabel(name, label); err != nil {
			return err
		}
	}
	e.resolveTableAnchors()
	return nil
}

func (e *Evidence) lastLabel(name any, all []*LabelRecord) *LabelRecord {
	// A caption measured before it is set runs its label twice, identically.
	labels := []*LabelRecord{}
	for _, label := range all {
		duplicate := false
		for _, kept := range labels {
			duplicate = duplicate || sameLabelWithoutSeq(kept, label)
		}
		if !duplicate {
			labels = append(labels, label)
		}
	}
	if len(labels) > 1 {
		e.diagnostics = append(e.diagnostics, &Diagnostic{Code: "multiply_defined_label", Label: name})
	}
	// As in LaTeX, references print the last definition.
	last := labels[0]
	for _, label := range labels[1:] {
		if less(last.Seq, label.Seq) {
			last = label
		}
	}
	return last
}

func (e *Evidence) resolveLabel(name any, label *LabelRecord) error {
	if frontMatterMark(label) {
		if e.marks == nil {
			e.marks = map[any]bool{}
		}
		e.marks[name] = true
		// A mark whose printed text TeX recorded is declared with it (label.unowned_marker); an unobserved one stays silent.
		if row := markerDiagnostic(name, label); row.HasMarker {
			e.diagnostics = append(e.diagnostics, row)
		}
		return nil
	}
	label = e.printedRowLabel(e.displayTagLabel(e.staleSubcaptionLabel(label)))
	blocks, err := e.targetBlocks(label)
	if err != nil {
		return err
	}
	unmatched := len(blocks) != 1
	if !unmatched && e.mathRows != nil {
		_, ok, targetErr := e.mathRows.target(label, blocks[0])
		if targetErr != nil {
			return targetErr
		}
		unmatched = !ok
	}
	if unmatched {
		enclosing, enclosingBlocks, err := e.resolveEnclosing(label)
		if err != nil {
			return err
		}
		if enclosing != nil {
			label, blocks = enclosing, enclosingBlocks
		}
	}
	if len(blocks) == 0 || (formulaLabel(label) && len(blocks) != 1) {
		e.diagnostics = append(e.diagnostics, markerDiagnostic(name, label))
		if len(blocks) == 0 && !formulaLabel(label) {
			e.unowned = append(e.unowned, label)
		}
		return nil
	}
	return e.resolveTarget(label, blocks[0])
}

func (e *Evidence) resolveTarget(label *LabelRecord, block *Block) error {
	var rowID any
	if formulaLabel(label) && e.mathRows != nil {
		matched, ok, err := e.mathRows.target(label, block)
		if err != nil {
			return err
		}
		if !ok && !e.starredRowWithoutTag(label, block) {
			e.diagnostics = append(e.diagnostics, &Diagnostic{Code: "unresolved_math_row_target", Label: label.Name})
			return nil
		}
		rowID = matched
	}
	target := &Target{
		record: label, Label: label.Name, Number: label.Number, Block: block.ID, Anchor: label.Anchor,
	}
	if rowID != nil {
		target.Row, target.HasRow = rowID, true
	}
	if _, ok := label.Printed.Number(); ok {
		target.Printed = label.Printed
	}
	if title := plainTitle(label); title != "" {
		if e.titles == nil {
			e.titles = map[any]string{}
		}
		e.titles[label.Name] = title
	}
	e.targets = append(e.targets, target)
	return nil
}

func (e *Evidence) blocksWhere(test func(*Block) bool) []*Block {
	result := []*Block{}
	for _, block := range e.blocks {
		if test(block) {
			result = append(result, block)
		}
	}
	return result
}

func hasSpan(block *Block, test func(*Span) bool) bool {
	return slices.ContainsFunc(block.Content, test)
}

func (e *Evidence) targetBlocks(label *LabelRecord) ([]*Block, error) {
	if special := e.specialTargetBlocks(label); len(special) == 1 {
		return special, nil
	}
	if found := e.foreignAnchorBlocks(label); len(found) > 0 {
		return found, nil
	}
	if formulaLabel(label) {
		formula := label.Formula
		return e.continuedFormulaBlocks(label, e.blocksWhere(func(block *Block) bool {
			return hasSpan(block, func(span *Span) bool { return equalValues(span.Formula, formula) })
		})), nil
	}
	entity := e.floatCaptionEntity(label, e.footnoteEntity(label, e.listItemEntity(label, label.TargetEntity)))
	if !positive(entity) {
		return e.unownedLabelBlocks(label), nil
	}
	blocks := e.blocksWhere(func(block *Block) bool { return equalValues(block.Entity, entity) })
	if len(blocks) == 0 {
		return e.emptyEntityTargetBlocks(label, entity)
	}
	if label.Counter == "equation" {
		return e.equationBlocks(label, blocks), nil
	}
	if !hasText(blocks) {
		if boxed := e.boxedCaptionBlocks(label); len(boxed) > 0 {
			return boxed, nil
		}
	}
	if printed := e.printedFloatBlocks(label, blocks); len(printed) == 1 {
		return printed, nil
	}
	printed, err := e.printedTheoremBlocks(label, blocks)
	if err != nil {
		return nil, err
	}
	if len(printed) == 1 {
		return printed, nil
	}
	return blocks, nil
}

func (e *Evidence) emptyEntityTargetBlocks(label *LabelRecord, entity any) ([]*Block, error) {
	if caption := e.richCaptionBlocks(label); len(caption) > 0 {
		return caption, nil
	}
	if boxed := e.boxedCaptionBlocks(label); len(boxed) > 0 {
		return boxed, nil
	}
	// A caption context with no block of its own: its caption line is read in the float's
	// entity (papers5/1210 t:*, 1318's tables).
	if partner := e.captionPartner(entity); partner != nil && positive(partner) {
		if caption := e.captionLineBlocks(label, partner); len(caption) > 0 {
			return caption, nil
		}
	}
	if found := e.contextlessBlocks(label); len(found) == 1 {
		return found, nil
	}
	return e.theoremTargetBlocks(label)
}

func (e *Evidence) equationBlocks(label *LabelRecord, blocks []*Block) []*Block {
	displays := []*Block{}
	pictures := []*Block{}
	for _, block := range blocks {
		if block.Type == "display_math" {
			displays = append(displays, block)
		}
		if hasSpan(block, func(span *Span) bool { return span.Type == "rendered_graphic" }) {
			pictures = append(pictures, block)
		}
	}
	equations := 0
	for _, record := range e.input.Diagnostics {
		if record.Code == "equation_context" && record.Source == "latex-equation-hooks" &&
			equalValues(record.Entity, label.TargetEntity) && less(record.Seq, label.Seq) {
			equations++
		}
	}
	if equations != 1 {
		// An IEEEeqnarray's rows open no equation context (cellrows.go): a label recorded in a
		// float cell (papers6/0519 eq0rr1+, number 45) names the one cell-row display printing
		// its number, not its float's caption. Any other label keeps the context rule: a number
		// printed by several displays, or by a non-cell display, binds nothing here.
		if cell := e.cellRowPrintingDisplays(displays, printedLabelNumber(label)); len(cell) == 1 {
			return cell
		}
		return []*Block{}
	}
	// An eqnarray whose rows were set as several displays: the label names the display that prints its
	// number, as trailing text or in its formula's row label cell (a \label at a row's end, fourth cohort 1038).
	if tagged := e.printingDisplays(displays, printedLabelNumber(label)); len(displays) > 1 && len(tagged) == 1 {
		return tagged
	}
	if tag := e.unprintedDisplayTagBlocks(label, displays, blocks); len(tag) == 1 {
		return tag
	}
	// One numbered equation may span several display blocks; the label names the first.
	if len(displays) > 0 {
		return displays[:1]
	}
	// A class that sets an equation as text-mode math in a line-wide box (iopart's \equation:
	// \hbox to\linewidth{$\displaystyle ...$\@eqnnum}, third cohort 629) leaves one paragraph of
	// its formula and its printed tag: the label names that paragraph.
	if tagged := taggedDisplays(blocks, printedLabelNumber(label)); len(pictures) == 0 && len(tagged) == 1 &&
		hasSpan(tagged[0], func(span *Span) bool { return span.Type == "math" }) {
		return tagged
	}
	// An equation that is only a picture (an xymatrix diagram) prints its number in a block of its
	// own beside the picture: the label names that block, or the picture when none prints it.
	if len(pictures) == 1 {
		if tag := tagBlocks(blocks, label); len(tag) == 1 {
			return tag
		}
		return pictures
	}
	return taggedRowBlocks(blocks, label)
}

// tagBlocks are the blocks of text only that print exactly "(number)", the label's equation tag.
func tagBlocks(blocks []*Block, label *LabelRecord) []*Block {
	number := evidence.LiteralNumber(label.Number)
	if number == nil {
		return nil
	}
	tags := []*Block{}
	for _, block := range blocks {
		spans := block.Content
		allText := len(spans) > 0
		for _, span := range spans {
			allText = allText && span.Type == "text"
		}
		if allText && stripSpace(joinedText(spans)) == "("+*number+")" {
			tags = append(tags, block)
		}
	}
	return tags
}

// taggedDisplays are the displays whose last text is "(number)": the ones printing that
// equation number beside their formula. A space span may follow the tag (an IEEEeqnarray
// row's number block, papers6/0519: the "(45)" span, then a space); the tag itself stays
// whole in one span, as before.
func taggedDisplays(displays []*Block, number string) []*Block {
	if number == "" {
		return nil
	}
	tagged := []*Block{}
	for _, display := range displays {
		if printsTrailingTag(display.Content, number) {
			tagged = append(tagged, display)
		}
	}
	return tagged
}

// printsTrailingTag: the block's last non-space text span is "(number)".
func printsTrailingTag(spans []*Span, number string) bool {
	tag := "(" + number + ")"
	for end := len(spans); end > 0; end-- {
		span := spans[end-1]
		if span.Type != "text" {
			return false
		}
		if stripSpace(span.Text) == "" {
			continue
		}
		return stripSpace(span.Text) == tag
	}
	return false
}

// subreference: \subref names subcaption's sub@X, which holds only the subfigure's letter:
// it links to X's target when the printed letter is the one X's number ends with ((a) for
// 1a or 1(a)).
func subreference(targets map[any]*Target, span *Span, printed string) (*Target, *string) {
	name, _ := span.Target.(string)
	if !strings.HasPrefix(name, "sub@") {
		return nil, nil
	}
	base := targets[strings.TrimPrefix(name, "sub@")]
	if base == nil {
		return nil, nil
	}
	number := evidence.LiteralNumber(base.Number)
	letter := strings.NewReplacer("(", "", ")", "").Replace(printed)
	if number == nil || !subLetter.MatchString(letter) ||
		!strings.HasSuffix(strings.NewReplacer("(", "", ")", "").Replace(*number), letter) {
		return nil, nil
	}
	return base, &printed
}

// fullSubreference: subfig's \subref* prints the second field of sub@X, the whole subfigure
// number (\newlabel{sub@X}{{(c)}{3(c)}...} prints "3(c)"): it links to X's target when the
// printed text is X's number with or without the letter's parentheses (3(c) for 3c).
func fullSubreference(targets map[any]*Target, span *Span, printed string) (*Target, *string) {
	name, _ := span.Target.(string)
	if !strings.HasPrefix(name, "sub@") {
		return nil, nil
	}
	base := targets[strings.TrimPrefix(name, "sub@")]
	if base == nil {
		return nil, nil
	}
	number := evidence.LiteralNumber(base.Number)
	bare := strings.NewReplacer("(", "", ")", "")
	if number == nil || *number == "" || bare.Replace(printed) != bare.Replace(*number) {
		return nil, nil
	}
	return base, &printed
}

func (e *Evidence) resolveReferences() {
	targets := map[any]*Target{}
	for _, target := range e.targets {
		targets[target.Label] = target
	}
	split := e.resolveSplitUses(targets)
	linked := map[any]bool{}
	linkedSpans := map[any]*Span{}
	e.resolveBlockReferences(targets, split, linked, linkedSpans)
	e.resolveMathReferences(targets, split, linked, linkedSpans)
}

// resolveBlockReferences resolves the reference spans in the reading's blocks.
func (e *Evidence) resolveBlockReferences(targets map[any]*Target, split map[any]bool, linked map[any]bool, linkedSpans map[any]*Span) {
	for _, block := range e.blocks {
		for _, span := range block.Content {
			if span.Type != "reference" || split[span.Reference] {
				continue
			}
			e.resolveReference(targets, span, false)
			reference := span.Reference
			if _, seen := linkedSpans[reference]; !seen && !unlinked(span) {
				linkedSpans[reference] = span
			}
			linked[reference] = linked[reference] || !unlinked(span)
		}
	}
}

// resolveMathReferences resolves the reference spans printed inside formulas.
func (e *Evidence) resolveMathReferences(targets map[any]*Target, split map[any]bool, linked map[any]bool, linkedSpans map[any]*Span) {
	for _, entry := range e.mathReferences {
		for _, span := range entry.Content {
			if split[span.Reference] {
				continue
			}
			if !e.continuedLink(linked, span) {
				e.resolveReference(targets, span, true)
				e.linkMathNumber(targets, entry, span)
			} else if enclosing, ok := e.enclosingLinks[entry.Occurrence]; ok && equalValues(enclosing.reference, span.Reference) {
				linkFormula(enclosing.span, linkedSpans[span.Reference])
			}
		}
	}
}

// referenceNumber is the text a use of the label prints: the literal number, or the glyphs of a
// number typeset as math (an equation tagged \tag{$A$}); nil when neither.
func referenceNumber(number string) *string {
	if literal := evidence.LiteralNumber(number); literal != nil {
		return literal
	}
	return evidence.TagMathNumber(number)
}

// linkMathNumber: a formula that is wholly the printed math number of a resolved reference
// (\eqref{A} prints the A of \tag{$A$} as math) or wholly inside a named \hyperref to
// an unnumbered target keeps its MathML and links to the target.
func (e *Evidence) linkMathNumber(targets map[any]*Target, entry *MathReferenceEntry, span *Span) {
	target := targets[span.Target]
	enclosing, ok := e.enclosingLinks[entry.Occurrence]
	if target == nil || !ok || !equalValues(enclosing.reference, span.Reference) || unlinked(span) {
		return
	}
	if evidence.LiteralNumber(target.Number) == nil {
		linkFormula(enclosing.span, span)
	}
}

// linkFormula: a formula set wholly inside a \hyperref text whose words are linked ("$c$-packed")
// belongs to that link: its math span takes the link's label and target, and its MathML is kept.
func linkFormula(math, text *Span) {
	math.Link = &FormulaLink{
		Target:          text.Target,
		TargetBlock:     text.TargetBlock,
		HasTargetBlock:  text.HasTargetBlock,
		TargetRow:       text.TargetRow,
		HasTargetRow:    text.HasTargetRow,
		TargetPageTotal: text.TargetPageTotal,
		HasPageTotal:    text.HasPageTotal,
	}
}

// unlinked: the reference span was bound to no target.
func unlinked(span *Span) bool {
	return !span.HasTargetBlock && !span.HasTargetRow && !span.HasPageTotal
}

// continuedLink: a \hyperref whose text runs into a formula (the book's \HLinkPage prints
// "Theorem 1.2.8" then $_\text{p\pageref{..}}$) is one use: its text outside the formula is
// verified and linked, and the piece inside the formula ("p") stays unlinked text of that use.
func (e *Evidence) continuedLink(linked map[any]bool, span *Span) bool {
	definition, _ := e.references.Get(span.Reference)
	return linked[span.Reference] && definition != nil && definition.Selector == `\hyperref`
}

// resolveReference: inMath marks a use printed inside a formula, where a number's hyphen
// (\ref of A-1.3 in \stackrel{\rm ...}) prints as the math minus sign.
func (e *Evidence) resolveReference(targets map[any]*Target, span *Span, inMath bool) {
	target := targets[span.Target]
	definition, _ := e.references.Get(span.Reference)
	selector := ""
	if definition != nil {
		selector = definition.Selector
	}
	// A text-mode apostrophe (\tag{D'}) prints as the typographic one, a math prime (\tag{$A'$}) as ′.
	printed := normalizePrinted(span.Text, inMath)
	var printedNumber *string
	if target == nil && selector == pageSelector {
		// subfig's \subref* reads the second field of sub@X: a number, not a page.
		target, printedNumber = fullSubreference(targets, span, printed)
		if printedNumber != nil {
			selector = `\@firstoffive`
		}
	}
	if selector == pageSelector || selector == namedPageSelector {
		e.resolvePageReference(targets, span, selector == namedPageSelector)
		return
	}
	if target == nil {
		target, printedNumber = subreference(targets, span, printed)
	}
	if printedNumber != nil {
		span.Target = target.Label
	}
	expected := e.expectedRefPrint(target, printedNumber)
	// A \hyperref to a label with no number (an unnumbered heading, a box titled with its number)
	// links whatever text the author gives it ("Section~II", "Focus Box 1": papers2/0385, papers5/1187),
	// and so does one to a numbered label hyperref anchored (linkedHyperrefText).
	unnumbered := target != nil && (target.Number == "" || e.starredTitles[span.Target])
	named := target != nil && selector == `\hyperref` && unnumbered && printed != "" ||
		linkedHyperrefText(selector, target, printed)
	if selector == namerefSelector {
		// \nameref prints the title, never the number: it is verified against the target's own heading.
		named = target != nil && e.namerefUse(target, printed)
		expected = nil
	}
	if !named && target == nil && e.marks[span.Target] {
		return
	}
	if !named && (target == nil || expected == nil || !matchesPrintedUse(selector, span.Text, printed, *expected, inMath)) {
		e.diagnostics = append(e.diagnostics, &Diagnostic{Code: "unresolved_reference_use", Reference: span.ID, Target: span.Target})
		return
	}
	bindTarget(span, target)
}

func (e *Evidence) expectedRefPrint(target *Target, printedNumber *string) *string {
	if target == nil {
		return nil
	}
	if printedNumber != nil {
		return printedNumber
	}
	return e.labelPrints(target)
}

func bindTarget(span *Span, target *Target) {
	if target.Kind == "document_page_total" {
		span.TargetPageTotal, span.HasPageTotal = target.Label, true
	} else {
		span.TargetBlock, span.HasTargetBlock = target.Block, true
	}
	if target.HasRow && truthy(target.Row) {
		span.TargetRow, span.HasTargetRow = target.Row, true
	}
}

var apostrophes = strings.NewReplacer("’", "'", "′", "'")

func joinedText(spans []*Span) string {
	var builder strings.Builder
	for _, span := range spans {
		builder.WriteString(span.Text)
	}
	return builder.String()
}

// taggedRowBlocks: an alignment read without rows (its rows are pictures) is a run of blocks
// per row, each ending with its tag ("(17)"): the label names the first block of its tag's row.
func taggedRowBlocks(blocks []*Block, label *LabelRecord) []*Block {
	number := evidence.LiteralNumber(label.Number)
	tags := []int{}
	for index, block := range blocks {
		spans := block.Content
		allText := true
		for _, span := range spans {
			allText = allText && span.Type == "text"
		}
		if allText && parenthesized.MatchString(stripSpace(joinedText(spans))) {
			tags = append(tags, index)
		}
	}
	tag := "()"
	if number != nil {
		tag = "(" + *number + ")"
	}
	own := -1
	for _, index := range tags {
		if stripSpace(joinedText(blocks[index].Content)) == tag {
			own = index
			break
		}
	}
	if own < 0 {
		return []*Block{}
	}
	start := 0
	for _, index := range tags {
		if index < own && index+1 > start {
			start = index + 1
		}
	}
	return []*Block{blocks[start]}
}

// floatCaptionEntity: a subfigure label of the old subfigure package runs before its float's
// caption, so the caption last set (the previous float's) is its recorded target. A label whose
// target caption belongs to another float names the caption of its own float instead.
func (e *Evidence) floatCaptionEntity(label *LabelRecord, entity any) any {
	if !subfloatCounter(label.Counter) || !positive(entity) {
		return entity
	}
	for _, row := range e.input.Diagnostics {
		if row.Code == "caption_context" && equalValues(row.Entity, entity) {
			if equalValues(row.Float, label.Entity) {
				return entity
			}
			break
		}
	}
	for _, row := range e.input.Diagnostics {
		if row.Code == "caption_context" && row.Numbered == true &&
			equalValues(row.Float, label.Entity) && less(label.Seq, row.Seq) {
			return row.Entity
		}
	}
	return entity
}

// lastBibliographyItem: a class's \label{LastBibItem} (set after the bibliography) names the
// last bibliography entry, the block printing "[N]" or "N" for the label's number N.
func (e *Evidence) lastBibliographyItem(label *LabelRecord) []*Block {
	number := label.Number
	if label.Name != "LastBibItem" || number == "" {
		return []*Block{}
	}
	printing := one(e.blocksWhere(func(block *Block) bool {
		text := strings.TrimLeft(leadingText(block), " \t\n\v\f\r")
		return strings.HasPrefix(text, "["+number+"]") || printedNumber(text, number)
	}))
	if len(printing) == 1 {
		return printing
	}
	return e.numberedEntryBlocks(number)
}

// numberedEntryBlocks: an author-year style prints no label number (REVTeX's rmp style, third
// cohort 599), so LastBibItem names the first block of the one bibliography entry recorded
// with that number.
func (e *Evidence) numberedEntryBlocks(number string) []*Block {
	entries := []any{}
	for _, record := range e.input.Diagnostics {
		if record.Code == "bibliography_anchor" && record.Number == number {
			entries = append(entries, record.Entry)
		}
	}
	if len(entries) != 1 {
		return []*Block{}
	}
	blocks := e.blocksWhere(func(block *Block) bool {
		return hasSpan(block, func(span *Span) bool {
			return span.Citation.HasBibEntry && equalValues(span.Citation.BibliographyEntry, entries[0])
		})
	})
	if len(blocks) == 0 {
		return blocks
	}
	return blocks[:1]
}

// hasText: some block holds a text span (a picture-only paragraph does not).
func hasText(blocks []*Block) bool {
	for _, block := range blocks {
		if hasSpan(block, func(span *Span) bool { return span.Type == "text" }) {
			return true
		}
	}
	return false
}

// linkedHyperrefText: hyperref links a \hyperref text to a defined label's anchor, so the PDF links
// the text as printed: it is that label's reference, printed as is, even when it prints another
// number ("algorithm 4" to Algorithm 3, papers3/0789) or glues the number to other words
// ("Fig.1(a)", papers6/0886); the observable decides (decision 196). A text to an undefined label
// or to a label without hyperref's anchor is left to printedUse.
func linkedHyperrefText(selector string, target *Target, printed string) bool {
	return target != nil && selector == `\hyperref` && printed != "" && toS(target.Anchor) != ""
}

// normalizePrinted folds spaces, typographic apostrophes/primes, and (when foldMinus is set) math
// minus signs into the canonical reference spelling.
func normalizePrinted(raw string, foldMinus bool) string {
	text := apostrophes.Replace(stripSpace(fold.SqueezeSpace(raw, " ")))
	if foldMinus {
		text = fold.Minus(text)
	}
	return text
}

// matchesPrintedUse: whether a reference span's text uses the expected label number.
// A TeX thin-space kern (\, in REVTeX subsection numbers such as V\,C or II\,B) is kept as U+2009
// in text runs while label.printed.text drops kerns ("VC", "IIB"), so also accept a match when U+2009
// is removed before space folding.
func matchesPrintedUse(selector, rawText, printed, expected string, foldMinus bool) bool {
	if printedUse(selector, printed, expected) {
		return true
	}
	if !strings.ContainsRune(rawText, '\u2009') {
		return false
	}
	return printedUse(selector, normalizePrinted(strings.ReplaceAll(rawText, "\u2009", ""), foldMinus), expected)
}

// printedUse: whether the printed text is the use of the target number. \ref prints the number
// alone; \hyperref[label]{text} prints the author text, which links to the label's target as
// printed. A text that prints a number names the target's number: it must end with it as a word,
// bare or parenthesized, so a stale or foreign number stays unlinked text.
func printedUse(selector, printed, expected string) bool {
	expected = stripSpace(fold.SqueezeSpace(expected, " "))
	switch selector {
	case `\@firstoffive`:
		return printed == expected
	case `\cref`:
		// cleveref's link prints the number alone or after the type name nameinlink puts in it
		// ("Theorem 3", "eqs. (1)"): words without a digit, then the number as a word.
		return crefUse(printed, expected)
	case `\hyperref`:
		// The author's link text names the number, alone or after its words, bare or in the
		// parentheses of an equation ("Lemma 2.1", "Eq. (30.2)", "(30.2)").
		for _, number := range []string{expected, "(" + expected + ")"} {
			if printed == number || strings.HasSuffix(printed, " "+number) {
				return true
			}
		}
		// A range text (\linesref: \hyperref[a]{Lines~\ref*{a}--\ref*{b}}) links its first end: the target
		// number closes the words before the dash and a number follows it.
		if rangeUse(printed, expected) {
			return true
		}
		// A text printing no digit is a name ("$c$-packed", "dense"): hyperref links it as is.
		return printed != "" && !strings.ContainsAny(printed, "0123456789")
	}
	return false
}

// rangeUse: a range text cut at its first dash (an en dash, an em dash or hyphens) whose first end is the
// target number, bare or parenthesized, closing the words before the dash, and whose last end is one
// word holding a digit.
func rangeUse(printed, expected string) bool {
	at := strings.IndexAny(printed, "–—-")
	if at <= 0 {
		return false
	}
	first := strings.TrimSpace(printed[:at])
	last := strings.TrimSpace(strings.TrimLeft(printed[at:], "–—-"))
	if !strings.ContainsAny(last, "0123456789") || strings.Contains(last, " ") {
		return false
	}
	for _, number := range []string{expected, "(" + expected + ")"} {
		if first == number || strings.HasSuffix(first, " "+number) {
			return true
		}
	}
	return false
}

// crefUse: a cleveref link text is the target number, bare or parenthesized, optionally after the
// type name nameinlink includes in the link; the name carries no digit.
func crefUse(printed, expected string) bool {
	for _, number := range []string{expected, "(" + expected + ")"} {
		if printed == number {
			return true
		}
		if name, ok := strings.CutSuffix(printed, " "+number); ok && name != "" && !strings.ContainsAny(name, "0123456789") {
			return true
		}
	}
	return false
}

// resolveProjectedTargets: a table label read before its table is projected finds no block (a
// deluxetable's caption runs in the continued table's grid, papers5/1210 t:*, papers2/0372
// tab:nightlog); once the tables are projected, it names the one block that now opens with its
// caption line.
func (e *Evidence) resolveProjectedTargets() error {
	resolved := map[any]bool{}
	for _, label := range e.unowned {
		blocks, err := e.targetBlocks(label)
		if err != nil {
			return err
		}
		if len(blocks) != 1 {
			continue
		}
		resolved[label.Name] = true
		if err := e.resolveTarget(label, blocks[0]); err != nil {
			return err
		}
	}
	if len(resolved) == 0 {
		return nil
	}
	kept := []*Diagnostic{}
	for _, diagnostic := range e.diagnostics {
		owner := diagnostic.Code == "unresolved_label_owner" && resolved[diagnostic.Label]
		use := diagnostic.Code == "unresolved_reference_use" && resolved[diagnostic.Target]
		if !owner && !use {
			kept = append(kept, diagnostic)
		}
	}
	e.diagnostics = kept
	// The uses of those labels were read before they had a target: they are read again.
	targets := map[any]*Target{}
	for _, target := range e.targets {
		targets[target.Label] = target
	}
	for _, block := range e.blocks {
		for _, span := range block.Content {
			if span.Type == "reference" && resolved[span.Target] {
				e.resolveReference(targets, span, false)
			}
		}
	}
	return nil
}

// footnoteAnchor is hyperref's anchor of a footnote (Hfootnote.4, or equation.11-footnote.4 where
// the footnote's anchor extends the current one): its number.
var footnoteAnchor = regexp.MustCompile(`(?:\A|[-.])H?footnote\.(\d+)\z`)

// footnoteEntity: a \label in a footnote's text names the footnote, though the counter the class
// leaves current there is the section's (papers2/0355 fraction: counter subsection, number 4,
// anchor equation.11-footnote.4); entity otherwise.
func (e *Evidence) footnoteEntity(label *LabelRecord, entity any) any {
	match := footnoteAnchor.FindStringSubmatch(label.Anchor)
	if match == nil || match[1] != label.Number {
		return entity
	}
	own := label.Entity
	for _, row := range e.input.Diagnostics {
		if row.Code == "note_body" && equalValues(row.Entity, own) && row.Number == match[1] {
			return own
		}
	}
	return entity
}

// subfloatCounter: a subfigure-like counter (subfigure, subtable, subfloat), not a sectioning one: the
// subsection and subsubsection counters also begin with "sub" (a \label before a float's \caption records the
// subsection it sits in, and names its heading, papers6/0823).
func subfloatCounter(counter string) bool {
	return strings.HasPrefix(counter, "sub") && !strings.HasSuffix(counter, "section") && !strings.HasSuffix(counter, "paragraph")
}

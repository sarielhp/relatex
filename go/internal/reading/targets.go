package reading

import (
	"github.com/sarielhp/relatex/internal/evidence"
	"github.com/sarielhp/relatex/internal/omap"
	"regexp"
	"slices"
	"strings"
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
	return e.resolveCodeLabels()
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
	if found, ok := e.captionlessBlocks(label); ok {
		return found, nil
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

// counterMacro is the macro that prints a counter ("\theequation", "\theALG@line").
var counterMacro = regexp.MustCompile(`\\the([A-Za-z@]+)`)

// numberCounter is the counter whose number a label prints, "" when TeX told none: the one its number is printed from
// where the label keeps the macro ("\theALG@line" of an algorithm's line, "\theequation" of an align's row), else the counter
// in force at the label, which those packages leave at the algorithm's or the section's.
func numberCounter(label *LabelRecord) string {
	if label == nil {
		return ""
	}
	if label.Printed != nil {
		tex, _ := label.Printed.Raw["tex"].(string)
		if found := counterMacro.FindAllStringSubmatch(tex, -1); len(found) > 0 {
			return found[len(found)-1][1]
		}
	}
	return label.Counter
}

// captionlessBlocks: a label set in a float before its caption, by the caption package's anchor of the float, has no number (\ref prints
// ??) and names the float it stands in, by its first block, or the caption where the float has no block of its own (decision 233). A box
// without a number may carry the same anchor, of a float before it, and names nothing here.
func (e *Evidence) captionlessBlocks(label *LabelRecord) ([]*Block, bool) {
	caption := e.captionPartner(label.Entity)
	if caption == nil || label.Number != "" || label.Counter != "" || !strings.Contains(label.Anchor, ".caption.") {
		return nil, false
	}
	if blocks := e.entityBlocks(label.Entity); len(blocks) > 0 {
		return blocks, true
	}
	return e.entityBlocks(caption), true
}

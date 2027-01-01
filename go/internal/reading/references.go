package reading

import (
	"github.com/sarielhp/relatex/internal/evidence"
	"github.com/sarielhp/relatex/internal/fold"
	"html"
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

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
	e.markUses()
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
				e.linkBracketedReference(targets, entry, span)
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

// linkMathNumber: a formula set wholly inside one resolved reference's text (the A of \tag{$A$}
// that \eqref prints, \hyperref[x]{$k$}, $\ref{x}$) keeps its MathML and links to the target.
func (e *Evidence) linkMathNumber(targets map[any]*Target, entry *MathReferenceEntry, span *Span) {
	enclosing, ok := e.enclosingLinks[entry.Occurrence]
	if targets[span.Target] == nil || !ok || !equalValues(enclosing.reference, span.Reference) || unlinked(span) {
		return
	}
	linkFormula(enclosing.span, span)
}

// linkBracketedReference: a formula in running text that prints one reference and only brackets
// or punctuation beside it ($(\ref{x})$) is one link to the target.
func (e *Evidence) linkBracketedReference(targets map[any]*Target, entry *MathReferenceEntry, span *Span) {
	if !entry.inline || len(entry.Content) != 1 || entry.math.Link != nil || targets[span.Target] == nil || unlinked(span) {
		return
	}
	source, err := e.formulaMathMLFor(entry.math.Formula)
	if err != nil {
		return
	}
	if bracketed(visibleText(source), visible(span.Text)) {
		linkFormula(entry.math, span)
	}
}

// bracketed: shown is the printed number with only punctuation, some, around it.
func bracketed(shown, printed string) bool {
	before, after, found := strings.Cut(shown, printed)
	notPunctuation := func(r rune) bool { return !unicode.IsPunct(r) }
	return found && printed != "" && before+after != "" && strings.IndexFunc(before+after, notPunctuation) < 0
}

// visible drops spaces and the invisible operators (U+2061 to U+2064), and reads a math letter as the
// plain one the reference holds: a tag NLS$_a$ prints an italic a.
func visible(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || r >= 0x2061 && r <= 0x2064 {
			return -1
		}
		return r
	}, norm.NFKC.String(text))
}

// mathMarkup is what a formula's MathML holds beside its token texts: the TeX annotation, the tags.
var mathMarkup = regexp.MustCompile(`(?s)<annotation[ >].*?</annotation>|<[^>]*>`)

// visibleText is what a formula's MathML shows.
func visibleText(source string) string {
	return visible(html.UnescapeString(mathMarkup.ReplaceAllString(source, "")))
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
		span.Page = true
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

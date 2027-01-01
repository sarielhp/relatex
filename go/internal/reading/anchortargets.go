package reading

import (
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/sarielhp/relatex/internal/areas"
)

// starredAnchor is hyperref's anchor of an object that steps no counter: a starred heading's
// (`section*.21`) or a bare `\phantomsection`'s (`section*.2`).
var starredAnchor = regexp.MustCompile(`\A[A-Za-z]+\*\.\d+\z`)

// TableAnchor is a label from the settled auxiliary file whose PDF destination falls inside
// exactly one printed table. The destination provides a place for named links.
type TableAnchor struct {
	Label, Anchor string
	Table         int64
	Page          int64
}

// resolveTableAnchors handles caption-package labels absent from the collector's label records.
func (e *Evidence) resolveTableAnchors() {
	for _, label := range e.input.TableAnchors {
		blocks := e.blocksWhere(func(block *Block) bool {
			return slices.Contains(block.Pages, any(label.Page)) && hasSpan(block, func(span *Span) bool {
				origin := e.origins[span]
				return origin != nil && origin.HasTable && equalValues(origin.Table, label.Table)
			})
		})
		if len(blocks) == 1 {
			e.targets = append(e.targets, &Target{Label: label.Label, Anchor: label.Anchor, Block: blocks[0].ID})
		}
	}
}

// specialTargetBlocks: the targets TeX's own records name (the last bibliography item; a box titled with its number; the heading whose reference
// state the label carries, on the print tree: treeHeadingBlocks), before the label's printed number decides.
func (e *Evidence) specialTargetBlocks(label *LabelRecord) []*Block {
	if handSetTarget(label) || e.bareMark(label) {
		return e.handSetBlocks(label)
	}
	if last := e.lastBibliographyItem(label); len(last) == 1 {
		return last
	}
	// A label in a box titled "Focus Box 2: ..." carries the state of the heading before the box.
	if box := e.unnumberedBoxBlocks(label); len(box) == 1 && !equalValues(label.Entity, label.TreeHeading) {
		return box
	}
	if runIn := e.unnumberedRunInBlocks(label); len(runIn) == 1 {
		return runIn
	}
	return e.treeHeadingBlocks(label)
}

// handSetPrefix keeps the names of \hypertarget from those of \label.
const handSetPrefix = "hypertarget:"

// handSetTarget: the record of a \hypertarget{name}{text}, which the collector writes as a label without a number (decision 266).
func handSetTarget(label *LabelRecord) bool {
	return strings.HasPrefix(toS(label.Name), handSetPrefix)
}

// bareMark: a label behind a \phantomsection before the first numbered heading, which has no number to name an element by, and that a link
// leads to (REVTeX's own `FirstPage` has none).
func (e *Evidence) bareMark(label *LabelRecord) bool {
	if label.Number != "" || label.Counter != "" || label.HasTreeHeading || formulaLabel(label) || !strings.HasPrefix(label.Anchor, "section*.") {
		return false
	}
	return slices.ContainsFunc(e.input.References, func(use *ReferenceRecord) bool { return equalValues(use.Target, label.Name) })
}

// handSetBlocks: what is printed next in the target's own context: the paragraph it stands in or before, the display, the table; the heading
// where that comes first (pandoc's \hypertarget{x}{\section{..}}). Else its place.
func (e *Evidence) handSetBlocks(label *LabelRecord) []*Block {
	if formulaLabel(label) {
		return e.placeBlocks(label)
	}
	headings, rows := e.input.HeadingContexts, e.input.FlowCandidates
	next := sort.Search(len(headings), func(i int) bool { return less(label.Seq, headings[i].Seq) })
	first := sort.Search(len(rows), func(i int) bool { return less(label.Seq, rows[i].Seq) })
	for _, row := range rows[first:] {
		if next < len(headings) && less(headings[next].Seq, row.Seq) {
			break
		}
		if found := e.printedBlock(row, label); len(found) > 0 {
			return found[:1]
		}
	}
	if next < len(headings) {
		if entity, ok := headings[next].Entity.(int64); ok {
			return e.headingTitleBlock(entity)
		}
	}
	return e.placeBlocks(label)
}

// printedBlock: the block of a paragraph, a display or a table's cells; none for the line of a page's head or foot, and for what is no part of
// the text the label stands in. A float or a note between the target and its text has a context of its own; so has a numbered display, but it
// stands in the text, as a theorem, a proof or a list does that opens right behind the target (books/0005).
func (e *Evidence) printedBlock(row *FlowCandidate, label *LabelRecord) []*Block {
	if row.Group == "math" {
		return e.displaysOf(row)
	}
	if row.Group == "hbox" || !equalValues(row.Entity, label.Entity) && !e.opensInText(row.Entity, label.Entity) {
		return nil
	}
	table := tableOf(row)
	return e.blocksWhere(func(block *Block) bool {
		return equalValues(block.Owner, row.Owner) || table != nil && hasSpan(block, func(span *Span) bool {
			origin := e.origins[span]
			return origin != nil && origin.HasTable && equalValues(origin.Table, table)
		})
	})
}

// textRoles are the contexts whose words stand in the text around them. A float is a paragraph to the records.
var textRoles = []string{"theorem", "proof", "ordered_list", "unordered_list", "description_list", "list_item"}

// opensInText: a context within that of a label or beside it, through theorems, proofs and lists alone.
func (e *Evidence) opensInText(entity, label any) bool {
	contexts := map[any]ContextRecord{}
	for _, record := range e.input.Contexts {
		contexts[record.Entity] = record
	}
	home := contexts[label].Parent
	for range len(contexts) {
		context, known := contexts[entity]
		if !known || !slices.Contains(textRoles, context.Role) {
			return false
		}
		if entity = context.Parent; equalValues(entity, label) || equalValues(entity, home) {
			return true
		}
	}
	return false
}

func (e *Evidence) displaysOf(row *FlowCandidate) []*Block {
	return e.blocksWhere(func(block *Block) bool { return block.Type == "display_math" && equalValues(block.Owner, row.Owner) })
}

// tableOf: the table whose cells the row sets.
func tableOf(row *FlowCandidate) any {
	for _, item := range row.Items {
		if row.Group == "align_set" && truthy(item.Table) {
			return item.Table
		}
	}
	return nil
}

// placeBlocks: the block that holds the point where a label stands: that of the context it runs in, or, where the context has several (a
// display splits its text), of the paragraph holding the point.
func (e *Evidence) placeBlocks(label *LabelRecord) []*Block {
	if blocks := e.entityBlocks(label.Entity); len(blocks) == 1 {
		return blocks
	}
	if blocks := e.followingParagraphBlocks(label); len(blocks) > 0 {
		return blocks
	}
	return e.documentEndBlocks(label)
}

// unnumberedRunInBlocks: a label right behind a run-in heading that prints no number (`\subsubsection{Encoder.}\label{..}`
// with secnumdepth 2). The heading steps no counter, and without hyperref it sets no anchor: the label's number and anchor
// are those of whatever came before, the heading above it or an equation (papers6/0641). A reader who follows the reference
// wants the heading the author labelled. With hyperref the heading has a starred anchor of its own, and treeHeadingBlocks decides.
func (e *Evidence) unnumberedRunInBlocks(label *LabelRecord) []*Block {
	if e.input == nil || formulaLabel(label) || !slices.Contains(anchorCounters, label.Counter) || starredAnchor.MatchString(label.Anchor) {
		return nil
	}
	for _, heading := range e.input.HeadingContexts {
		if !heading.RunIn || !equalValues(heading.Entity, label.Entity) || asInt(label.Seq) != asInt(heading.Seq)+1 {
			continue
		}
		entity, ok := heading.Entity.(int64)
		if !ok || e.numberedHeading(entity) || label.HasTreeHeading && label.TreeHeading == entity {
			return nil
		}
		return e.headingTitleBlock(entity)
	}
	return nil
}

// treeHeadingBlocks: the block of the heading a label names, on the print tree (decision 200, plan step E2
// "headings and labels"). TeX records the heading whose reference state the label carries (tree_heading: hyperref's
// anchor, the counter and the label text as that heading left them, nothing stepped since; tex/relatex.lua
// label_heading) and the headings area says whether the tree holds that heading's title. A displayed heading is its
// context's heading (or section) block; a run-in heading is the first block of its context that holds the title's
// spans (title_spans). A label whose heading prints no number (TeX's printed-0.1 heading_number fact) is remembered
// (starredTitles): no use can name it by a number. None for a label that names no heading, a formula's label, or a
// heading the tree holds no title for: the label's counter then decides (targetBlocks).
func (e *Evidence) treeHeadingBlocks(label *LabelRecord) []*Block {
	if !label.HasTreeHeading || formulaLabel(label) {
		return nil
	}
	heading, ok := e.headingTree.Heading(label.TreeHeading)
	if !ok {
		return nil
	}
	// A numbered tree heading does not own a foreign (equation/AMS) anchor, nor a starred anchor
	// set elsewhere than at it: the anchor was set after it, by a bare `\phantomsection` or an
	// equation that steps no heading counter, while the counter and label text stayed the
	// heading's (the collector's heading_numbers fallback). The label's place is that later
	// anchor's object (foreignAnchorBlocks), not the heading that prints its stale number. A
	// heading does own a starred anchor set at it (an unnumbered heading, revtex's starred
	// appendix and subsection headings, `Appendix C` and the `4.` under it): treeHeadingOwnsAnchor.
	if foreignEquationAnchor(label) && e.numberedHeading(heading.Context) {
		return nil
	}
	if starredAnchor.MatchString(label.Anchor) && !e.treeHeadingOwnsAnchor(label, heading.Context) {
		return nil
	}
	if !e.numberedHeading(heading.Context) {
		if e.starredTitles == nil {
			e.starredTitles = map[any]bool{}
		}
		e.starredTitles[label.Name] = true
	}
	if found := e.headingTitleBlock(heading.Context); len(found) == 1 && !e.anchoredAway(label, found[0]) {
		return found
	}
	return nil
}

// headingTitleBlock is the block that prints a tree heading's title: a displayed heading's own block, or, for a run-in
// heading, the first block of its context that holds the title's spans.
func (e *Evidence) headingTitleBlock(context int64) []*Block {
	blocks := e.entityBlocks(context)
	if displayed := one(blocksWhere(blocks, func(block *Block) bool {
		return block.Type == "heading" || block.Type == "section"
	})); len(displayed) == 1 {
		return displayed
	}
	for _, block := range blocks {
		if titleSpans(block) > 0 {
			return []*Block{block}
		}
	}
	return nil
}

// anchoredAway: the PDF destination of the label's starred anchor is on a page the heading's block does not print on,
// nor on the next: the anchor was set by a later \phantomsection, not by the heading, whatever else says the heading
// owns it (no earlier label of its own shows its anchor).
func (e *Evidence) anchoredAway(label *LabelRecord, heading *Block) bool {
	if e.input == nil || !starredAnchor.MatchString(label.Anchor) {
		return false
	}
	page, known := e.input.AnchorPages[label.Anchor]
	return known && len(heading.Pages) > 0 && !slices.ContainsFunc(heading.Pages, func(printed any) bool {
		return equalValues(printed, any(page)) || equalValues(printed, any(page+1))
	})
}

// foreignEquationAnchor reports whether the label carries an equation's or an AMS display's
// anchor under a heading counter: no heading owns such an anchor.
func foreignEquationAnchor(label *LabelRecord) bool {
	kind, _, _ := strings.Cut(label.Anchor, ".")
	return slices.Contains(anchorCounters, label.Counter) && (kind == "equation" || kind == "AMS")
}

// treeHeadingOwnsAnchor: the tree heading's own anchor is the label's starred anchor. It is
// not when the label runs under another heading (its target entity is a later heading of its
// counter, the starred heading before the `\phantomsection`), nor when the heading has an
// earlier label of its own with a non-starred anchor (`subsection.1.1` for article's numbered
// headings, which a later `section*.N` therefore is not). Revtex's headings below the section
// (`B.`, `Appendix C`, a `4.` in an appendix) carry `section*.N` anchors of their own and no
// earlier non-starred label: they own theirs.
func (e *Evidence) treeHeadingOwnsAnchor(label *LabelRecord, context int64) bool {
	if e.input == nil {
		return true
	}
	if e.numberedHeading(context) && e.anchorOfItsNumber(label) {
		return false
	}
	if e.underLaterHeading(label, context) {
		return false
	}
	for _, other := range e.input.Labels {
		if toS(other.Name) == toS(label.Name) || !less(other.Seq, label.Seq) {
			continue
		}
		if other.HasTreeHeading && other.TreeHeading == context && other.Anchor != "" &&
			!starredAnchor.MatchString(other.Anchor) {
			return false
		}
	}
	return true
}

// underLaterHeading: the label runs under a later heading of its own counter (its target entity is one set
// after the tree heading, not the tree heading itself): a starred heading intervened since
// the tree heading set the counter. An enclosing heading set before the tree heading (the
// subsection a starred subsubsection sits in, `target_entity` 84 before heading 91) is a
// parent, not an intervention.
func (e *Evidence) underLaterHeading(label *LabelRecord, context int64) bool {
	if !positiveNumber(label.TargetEntity) || equalValues(label.TargetEntity, any(context)) {
		return false
	}
	var treeSeq, targetSeq any
	for _, heading := range e.input.HeadingContexts {
		if equalValues(heading.Entity, any(context)) {
			treeSeq = heading.Seq
		}
		if equalValues(heading.Entity, label.TargetEntity) && heading.Counter == label.Counter {
			targetSeq = heading.Seq
		}
	}
	return treeSeq != nil && targetSeq != nil && less(treeSeq, targetSeq)
}

// starredMark: a label with a heading's number and a starred anchor. Where no heading owns the anchor (treeHeadingBlocks), it is that of a
// `\phantomsection` behind the heading.
func starredMark(label *LabelRecord) bool {
	return starredAnchor.MatchString(label.Anchor) && slices.Contains(anchorCounters, label.Counter) && positive(label.Entity) && !truthy(label.Formula)
}

// anchorOfItsNumber: the PDF has a destination named after the counter and the number that the label carries (`section.1`), which is the
// anchor of the heading with that number: a starred anchor beside it is that of a `\phantomsection` after the heading.
func (e *Evidence) anchorOfItsNumber(label *LabelRecord) bool {
	return slices.ContainsFunc(NumberAnchors(label), func(name string) bool { _, known := e.input.AnchorPages[name]; return known })
}

// NumberAnchors are the names that hyperref gives the anchor of the heading whose number the label carries.
func NumberAnchors(label *LabelRecord) []string {
	number := strings.TrimSuffix(strings.TrimSpace(label.Number), ".")
	if number == "" || label.Counter == "" {
		return nil
	}
	return []string{label.Counter + "." + number, "appendix." + number}
}

// foreignAnchorBlocks: a label whose counter is a sectioning counter but whose anchor is an equation's, a float's or an
// AMS display's (hyperref's `equation.1.D.3`) is that object's label with the heading's stale counter (an eqnarray
// row after \lefteqn leaves \@currentcounter at subsection): its target entity is the heading's context, not its
// object. The object is found by its printed number as any label without a context of its own (papers4/1034
// eq:sumpartitioned, whose old target was the next heading, which printed the same number D.3).
func (e *Evidence) foreignAnchorBlocks(label *LabelRecord) []*Block {
	counter := label.Counter
	// A starred anchor set where no heading owns it (a bare `\phantomsection` after the last
	// numbered heading, whose tree heading is that heading by its counter alone): the label
	// marks what is printed next, as a \hypertarget does. The printed number is unchanged: TeX's \ref prints the heading's.
	if starredMark(label) {
		return e.handSetBlocks(label)
	}
	kind, _, _ := strings.Cut(label.Anchor, ".")
	if !slices.Contains(anchorCounters, counter) || !slices.Contains([]string{"equation", "AMS", "figure", "table"}, kind) {
		return nil
	}
	if formulaLabel(label) {
		return nil
	}
	displays := e.blocksWhere(func(block *Block) bool {
		return equalValues(block.Entity, label.Entity) && block.Type == "display_math"
	})
	if tagged := e.printingDisplays(displays, printedLabelNumber(label)); len(tagged) == 1 {
		return tagged
	}
	if display := e.anchoredDisplay(label.Anchor); display != nil {
		return display
	}
	return e.unownedLabelBlocks(label)
}

// anchoredDisplay is the anchor's own display, when the printed number is the heading's stale one and no
// display of the label's context prints it: hyperref's anchor names the equation by its
// number (`equation.24` is the display tagged (24), papers3/0528's float labels,
// papers2/0317's table label on `equation.8`). The PDF's link lands there. Printing the
// tag covers every form it takes: a trailing text span, a math tag, and an align row's
// label cell (papers5/1185's `equation.50`, an align whose numbered last row prints (50)
// only there, which no trailing text span holds).
func (e *Evidence) anchoredDisplay(anchor string) []*Block {
	kind, suffix, _ := strings.Cut(anchor, ".")
	if suffix == "" || kind != "equation" && kind != "AMS" {
		return nil
	}
	all := e.blocksWhere(func(block *Block) bool { return block.Type == "display_math" })
	tagged := e.printingDisplays(all, suffix)
	if len(tagged) > 1 {
		// A formula that only mentions "(5)" is not equation 5: the tag set beside its display is.
		tagged = taggedDisplays(tagged, suffix)
	}
	if len(tagged) != 1 {
		return nil
	}
	return tagged
}

// numberedHeading: TeX observed the heading print a number (its printed-0.1 heading_number fact has text).
func (e *Evidence) numberedHeading(context int64) bool {
	if e.input == nil {
		return false
	}
	printed, observed := e.input.HeadingNumbers[toS(context)]
	return observed && printed.Text != ""
}

// declareUntreedHeadings declares, once, the sectioning labels of a build without a print tree
// (heading_membership_untreed, heading.untreed): TeX's binding of a label to its heading is a print-tree fact, so
// such a label names the block of its counter's last heading context, which after an unnumbered heading or in a
// class's own sectioning may be another heading.
func (e *Evidence) declareUntreedHeadings() {
	if e.headingTree == nil {
		e.headingTree = areas.NoHeadings{}
	}
	if e.headingTree.Treed() {
		return
	}
	labels := 0
	for _, record := range e.input.Labels {
		if slices.Contains(sectionCounters, sectionCounterOf(record)) {
			labels++
		}
	}
	if labels > 0 {
		e.diagnostics = append(e.diagnostics, &Diagnostic{Code: "heading_membership_untreed", Labels: int64(labels), HasLabels: true})
	}
}

// anchorCounters are the heading counters a label after a later anchor still carries: IEEEtran's and article's run-in
// paragraph headings number too.
var anchorCounters = []string{"chapter", "section", "subsection", "subsubsection", "paragraph", "subparagraph"}

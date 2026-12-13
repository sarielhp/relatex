package reading

import (
	"regexp"
	"slices"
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

// specialTargetBlocks: the targets TeX's own records name (the last bibliography item; the heading whose reference
// state the label carries, on the print tree: treeHeadingBlocks), before the label's printed number decides.
func (e *Evidence) specialTargetBlocks(label *LabelRecord) []*Block {
	if last := e.lastBibliographyItem(label); len(last) == 1 {
		return last
	}
	return e.treeHeadingBlocks(label)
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
	blocks := e.entityBlocks(heading.Context)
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

// foreignEquationAnchor reports whether the label carries an equation's or an AMS display's
// anchor under a heading counter: no heading owns such an anchor.
func foreignEquationAnchor(label *LabelRecord) bool {
	kind, _, _ := strings.Cut(label.Anchor, ".")
	return slices.Contains(sectionCounters, label.Counter) && (kind == "equation" || kind == "AMS")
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
	// The label runs under a later heading of its own counter (its target entity is one set
	// after the tree heading, not the tree heading itself): a starred heading intervened since
	// the tree heading set the counter. An enclosing heading set before the tree heading (the
	// subsection a starred subsubsection sits in, `target_entity` 84 before heading 91) is a
	// parent, not an intervention.
	if positiveNumber(label.TargetEntity) && !equalValues(label.TargetEntity, any(context)) {
		var treeSeq, targetSeq any
		for _, heading := range e.input.HeadingContexts {
			if equalValues(heading.Entity, any(context)) {
				treeSeq = heading.Seq
			}
			if equalValues(heading.Entity, label.TargetEntity) && heading.Counter == label.Counter {
				targetSeq = heading.Seq
			}
		}
		if treeSeq != nil && targetSeq != nil && less(treeSeq, targetSeq) {
			return false
		}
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

// foreignAnchorBlocks: a label whose counter is a sectioning counter but whose anchor is an equation's, a float's or an
// AMS display's (hyperref's `equation.1.D.3`) is that object's label with the heading's stale counter (an eqnarray
// row after \lefteqn leaves \@currentcounter at subsection): its target entity is the heading's context, not its
// object. The object is found by its printed number as any label without a context of its own (papers4/1034
// eq:sumpartitioned, whose old target was the next heading, which printed the same number D.3).
func (e *Evidence) foreignAnchorBlocks(label *LabelRecord) []*Block {
	counter := label.Counter
	// A starred anchor set where no heading owns it (a bare `\phantomsection` after the last
	// numbered heading, whose tree heading is that heading by its counter alone): the label's
	// place is the one block of the context the label runs in, the paragraph holding the
	// phantomsection point. The printed number is unchanged: TeX's \ref prints the heading's.
	if starredAnchor.MatchString(label.Anchor) && slices.Contains(sectionCounters, counter) && positive(label.Entity) && !truthy(label.Formula) {
		if blocks := e.entityBlocks(label.Entity); len(blocks) == 1 {
			return blocks
		}
		return nil
	}
	kind, _, _ := strings.Cut(label.Anchor, ".")
	if !slices.Contains(sectionCounters, counter) || !slices.Contains([]string{"equation", "AMS", "figure", "table"}, kind) {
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
	// The anchor's own display, when the printed number is the heading's stale one and no
	// display of the label's context prints it: hyperref's anchor names the equation by its
	// number (`equation.24` is the display tagged (24), papers3/0528's float labels,
	// papers2/0317's table label on `equation.8`). The PDF's link lands there. Printing the
	// tag covers every form it takes: a trailing text span, a math tag, and an align row's
	// label cell (papers5/1185's `equation.50`, an align whose numbered last row prints (50)
	// only there, which no trailing text span holds).
	if kind == "equation" || kind == "AMS" {
		if _, suffix, found := strings.Cut(label.Anchor, "."); found && suffix != "" {
			all := e.blocksWhere(func(block *Block) bool { return block.Type == "display_math" })
			if tagged := e.printingDisplays(all, suffix); len(tagged) == 1 {
				return tagged
			}
		}
	}
	return e.unownedLabelBlocks(label)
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

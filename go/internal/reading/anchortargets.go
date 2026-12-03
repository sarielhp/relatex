package reading

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/areas"
)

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

// foreignAnchorBlocks: a label whose counter is a sectioning counter but whose anchor is an equation's, a float's or an
// AMS display's (hyperref's `equation.1.D.3`) is that object's label with the heading's stale counter (an eqnarray
// row after \lefteqn leaves \@currentcounter at subsection): its target entity is the heading's context, not its
// object. The object is found by its printed number as any label without a context of its own (papers4/1034
// eq:sumpartitioned, whose old target was the next heading, which printed the same number D.3).
func (e *Evidence) foreignAnchorBlocks(label *LabelRecord) []*Block {
	counter := label.Counter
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
	if tagged := taggedDisplays(displays, printedLabelNumber(label)); len(tagged) == 1 {
		return tagged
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

// Package typstheadings is the headings unit of the source-faithful Typst writer (decision 204): which blocks are
// headings, their levels and numbers, and how references print them.
package typstheadings

import (
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	"github.com/sarielhp/relatex/internal/typstsource/numbering"
	"github.com/sarielhp/relatex/internal/typstsource/slides"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
	"github.com/sarielhp/relatex/internal/typstsource/theorems"
	"regexp"
	"slices"
	"strings"
)

// Headings of the source-faithful writer (TypstSourceHeadings): which blocks are headings,
// their levels and numbers, and how references print them.

// Probe is TypstSourceHeadings::PROBE: verification only (typst eval --input ltd-probe=1):
// each label's rendered number, as a reference prints it.
const Probe = `#let ltd-probe(name) = if sys.inputs.at("ltd-probe", default: none) != none {
  context {
    let el = query(label(name)).first()
    let shown = if el.func() == heading and el.numbering != none { ltd-heading-ref(el) } else {
      let ctr = if el.func() == math.equation { counter(math.equation) } else if el.func() == figure { counter(figure.where(kind: el.kind)) } else if el.func() == footnote { counter(footnote) } else { none }
      if ctr == none or el.numbering == none { none } else { numbering(el.numbering, ..ctr.at(el.location())) }
    }
    [#metadata((label: name, number: shown))<ltd-number>]
  }
}`

var (
	texSpace     = regexp.MustCompile(`\\[,;: ]|~|\x{00A0}`)
	hasDigit     = regexp.MustCompile(`[0-9]`)
	labelParts   = regexp.MustCompile(`[. ]`)
	trailingStop = regexp.MustCompile(`\\?\.\z`)
)

// headingInfo is a heading's level, printed number and where its title starts.
type headingKey struct {
	level   int
	segment string
}

type headingFormat struct {
	prefix string
	parts  []formatPart
	// rooted: the document has top-level numbered headings, so a short number (REVTeX's "II 1") starts at the
	// top level; without them (llncs sections at level 2) the number is the counter's last parts.
	rooted bool
}

type formatPart struct {
	kind      numbering.NumeralKind
	separator *string
}

// headingState is the headings unit's state (decision 204), installed on ctx.Headings: the document's heading
// plan and facts, the numbering formats and shifted labels of this pass, and two document caches (whether the
// document has sectioning, each entity's last heading block) that last across passes.
type headingState struct {
	segment *string
	// shiftedLabels: labels of headings that carry their own number (a section printed 0), with it as a Typst string.
	shiftedLabels  map[string]string
	headingFormats map[headingKey]headingFormat
	headingPlan    map[string]numbering.HeadingDirective
	headingInfo    map[string]*headingInfo
	numbered       bool // whether the plan numbers any heading
	sectioning     *bool
	lastHeadings   map[string]string
	contents       contentsList   // the printed contents list (contents.go)
	pagesBefore    map[string]int // the last page printed before each main block (pageBefore)
}

// Level is the heading's level, and whether the node is a heading.
func (s *headingState) Level(id string) (int, bool) {
	if heading := s.headingInfo[id]; heading != nil {
		return heading.level, true
	}
	return 0, false
}

// headings is the unit's state, installed on first use.
func headings(ctx *core.Ctx) *headingState {
	state, ok := ctx.Headings.(*headingState)
	if !ok {
		state = &headingState{}
		ctx.Headings = state
	}
	return state
}

// Install puts the unit's state on the Ctx (the writer does it when it starts).
func Install(ctx *core.Ctx) { headings(ctx) }

// BeginPass starts a pass: no segment, no shifted label, no format, and the heading plan made again.
func (s *headingState) BeginPass(ctx *core.Ctx) {
	s.segment = nil
	s.shiftedLabels = map[string]string{}
	s.headingFormats = map[headingKey]headingFormat{}
	s.headingPlan = planHeadings(ctx, core.Env{})
	s.numbered = false
	for _, directive := range s.headingPlan {
		s.numbered = s.numbered || directive.Numbering != ""
	}
	s.contents = indexContents(ctx)
}

type headingInfo struct {
	level    int
	number   *string
	printed  *string
	prefix   string
	skip     int
	titleEnd int
	runin    bool
}

// planHeadings is TypstSourceHeadings#plan_headings: every heading in reading order with its
// level, printed number and where its title starts.
func planHeadings(ctx *core.Ctx, env core.Env) map[string]numbering.HeadingDirective {
	headings(ctx).headingInfo = map[string]*headingInfo{}
	order := []string{}
	ctx.Walk(ctx.Doc.Document.Root, func(node *paperdoc.Node) {
		if info := headingOf(ctx, env, node); info != nil {
			headings(ctx).headingInfo[node.ID] = info
			order = append(order, node.ID)
		}
	})
	entries := make([]numbering.HeadingEntry, len(order))
	for index, id := range order {
		info := headings(ctx).headingInfo[id]
		entries[index] = numbering.HeadingEntry{Level: info.level, Printed: info.printed, Prefix: info.prefix, Runin: info.runin}
	}
	plan := numbering.PlanHeadings(entries)
	result := map[string]numbering.HeadingDirective{}
	for index, id := range order {
		result[id] = plan[index]
	}
	return result
}

// Walk visits the node and its descendants in document order.
func Walk(ctx *core.Ctx, id string, visit func(*paperdoc.Node)) { ctx.Walk(id, visit) }

func headingOf(ctx *core.Ctx, env core.Env, node *paperdoc.Node) *headingInfo {
	semanticRunin := node.Semantics != nil && node.Semantics.Runin != nil && *node.Semantics.Runin
	runin := semanticRunin || strayHeading(ctx, env, node)
	if !headingBlock(ctx, node, runin) {
		return nil
	}
	// A semantics-carrying paragraph the collector gave no title spans is no heading at all: it is a
	// later paragraph of a run-in heading (the entity stays on every paragraph of its section, e.g.
	// papers3/0829's prose after a display). Only a paragraph carrying its title starts one; a stray
	// heading (amsart's, inside a theorem) carries none and is found by its own shape instead.
	if node.Type == "paragraph" && semanticRunin && !strayHeading(ctx, env, node) && runinTitleSpans(node) == 0 {
		return nil
	}
	text := markup.Marked(node)
	levels := 0
	if node.Semantics != nil && node.Semantics.Level != nil {
		levels = int(*node.Semantics.Level)
	}
	match, matched := paperdoc.MatchHeadingHead(text, levels)
	if levels < 0 {
		matched = false
	}
	var number *string
	if printed, observed := printedHeadingNumber(ctx, node); observed {
		number = printedHeadNumber(printed, match, matched)
	} else if matched {
		number = headingNumber(ctx, node, match)
	}
	info := &headingInfo{level: headingLevel(ctx, node, number), number: number, runin: runin}
	info.skip = strtext.Size(strtext.Lead(text))
	if number != nil {
		printed := *number + match.Separator
		info.printed = &printed
		info.skip = match.End
		if node.Semantics != nil && node.Semantics.HeadingParts != nil && node.Semantics.HeadingParts.Prefix != "" {
			info.prefix = node.Semantics.HeadingParts.Prefix
		} else {
			info.prefix = match.Prefix
		}
	}
	info.titleEnd = strtext.Size(text)
	if runin {
		info.titleEnd = runinTitleEnd(node, text, info.skip)
	}
	return info
}

// headingBlock: lines before the first section the reading typed as headings (affiliations)
// are front matter. When the collector recorded the paper's sectioning commands, only those
// are headings; a class that prints its title block inside the first section's context
// (AASTeX) leaves several heading blocks on one heading, of which the last is the heading.
func headingBlock(ctx *core.Ctx, node *paperdoc.Node, runin bool) bool {
	if node.Type != "heading" {
		return node.Type == "paragraph" && runin
	}
	if slices.Contains(ctx.Front.FrontBlocks(), node.ID) {
		return false
	}
	if !sectioningKnown(ctx) {
		return true
	}
	if !headingSemantics(ctx, node) {
		return false
	}
	entity, hasEntity := markup.SemanticsEntity(node.Semantics)
	return !hasEntity || lastHeadingBlock(ctx, entity) == node.ID
}

func sectioningKnown(ctx *core.Ctx) bool {
	if headings(ctx).sectioning == nil {
		known := false
		for _, id := range ctx.SortedIDs() {
			node := ctx.Node(id)
			known = known || (node.Semantics != nil && node.Semantics.KindIs("heading"))
		}
		headings(ctx).sectioning = &known
	}
	return *headings(ctx).sectioning
}

func lastHeadingBlock(ctx *core.Ctx, entity string) string {
	if headings(ctx).lastHeadings == nil {
		headings(ctx).lastHeadings = map[string]string{}
		for _, id := range ctx.Doc.Document.BlockOrder {
			node := ctx.Node(id)
			if found, ok := markup.SemanticsEntity(node.Semantics); node.Type == "heading" && ok {
				headings(ctx).lastHeadings[found] = id
			}
		}
	}
	return headings(ctx).lastHeadings[entity]
}

func parentOf(ctx *core.Ctx, node *paperdoc.Node) *paperdoc.Node {
	parent, ok := ctx.Parents.ID(node.ID)
	if !ok {
		return nil
	}
	return ctx.Doc.Nodes[parent]
}

func headingSemantics(ctx *core.Ctx, node *paperdoc.Node) bool {
	if node.Semantics != nil && node.Semantics.KindIs("heading") {
		return true
	}
	parent := parentOf(ctx, node)
	return parent != nil && parent.Semantics != nil && parent.Semantics.KindIs("heading")
}

// strayHeading: amsart sets a run-in heading followed by a theorem inside the theorem's first
// paragraph: a short, partly bold, numbered paragraph ahead of the theorem's head.
func strayHeading(ctx *core.Ctx, env core.Env, node *paperdoc.Node) bool {
	parent := parentOf(ctx, node)
	if node.Type != "paragraph" || parent == nil || parent.Type != "theorem" {
		return false
	}
	if len(parent.Children) == 0 || parent.Children[0] != node.ID {
		return false
	}
	if _, ok := theorems.TheoremHead(ctx, env, parent, node); ok {
		return false
	}
	bold := false
	for _, span := range node.Content {
		if span.Type != "text" {
			return false
		}
		bold = bold || (span.Style != nil && strings.HasPrefix(strtext.PtrText(span.Style.Series), "b"))
	}
	text := markup.Plain(node)
	_, numbered := paperdoc.MatchHeadingHead(text, 0)
	return bold && strtext.Size(text) < 120 && numbered
}

// printedHeadingNumber is the number the collector saw the heading print (the semantics' printed_number of the
// heading or of the section it opens: the heading-number switch, collector step 7), "" for a heading observed
// unnumbered; false where the probe did not observe it, and the text is read with headingNumber, the frozen legacy
// reading.
func printedHeadingNumber(ctx *core.Ctx, node *paperdoc.Node) (string, bool) {
	for _, owner := range []*paperdoc.Node{node, parentOf(ctx, node)} {
		if owner != nil && owner.Semantics != nil && owner.Semantics.PrintedNumber != nil {
			return *owner.Semantics.PrintedNumber, true
		}
	}
	return "", false
}

// printedHeadNumber is the heading's number where the collector saw it print: the number its text opens with when
// that is the printed one and a numbering can say it. An observed unnumbered heading has none, and so has a text that
// opens with no number the head pattern reads as the printed one ("1)"): the text keeps what it prints, and the
// reconcile stage reports a printed number its reading disagrees with (collector.printed_heading_number).
func printedHeadNumber(printed string, match paperdoc.HeadingMatch, matched bool) *string {
	if _, ok := numbering.ParseNumber(printed); !ok || !matched || match.Number != printed {
		return nil
	}
	return &printed
}

// headingNumber (frozen legacy reading, for headings without a printed number): a leading numeral is the heading's
// number when it has a digit, a dot after it, or a label that prints it ("A Note" is a title, "A. Proofs" a
// numbered appendix).
func headingNumber(ctx *core.Ctx, node *paperdoc.Node, match paperdoc.HeadingMatch) *string {
	candidate := match.Number
	if _, ok := numbering.ParseNumber(candidate); !ok {
		return nil
	}
	labelled := false
	for _, name := range ctx.Labels.Of(node.ID) {
		labelled = labelled || ctx.LabelNumber(name) == candidate
	}
	if hasDigit.MatchString(candidate) || match.HasSep || labelled {
		return &candidate
	}
	return nil
}

func headingLevel(ctx *core.Ctx, node *paperdoc.Node, number *string) int {
	if node.Semantics != nil && node.Semantics.Level != nil {
		return int(*node.Semantics.Level)
	}
	if parent := parentOf(ctx, node); parent != nil && parent.Semantics != nil && parent.Semantics.Level != nil {
		return int(*parent.Semantics.Level)
	}
	if number != nil {
		return len(numbering.RubySplit(*number))
	}
	return 1
}

// runinTitleSpans: how many of a paragraph's first spans the collector saw set as a run-in title
// (title_spans, semantics), 0 when it recorded none.
func runinTitleSpans(node *paperdoc.Node) int {
	if node.Semantics == nil {
		return 0
	}
	if node.Semantics.TitleSpans != nil {
		return int(*node.Semantics.TitleSpans)
	}
	if value, ok := node.Semantics.Extra["title_spans"].(float64); ok {
		return int(value)
	}
	if value, ok := node.Semantics.Extra["title_spans"].(int64); ok {
		return int(value)
	}
	if value, ok := node.Semantics.Extra["title_spans"].(int); ok {
		return value
	}
	return 0
}

// runinTitleEnd: a run-in heading's title ends where the collector marked it (its first
// title_spans spans), else where its bold run ends, or at its first full stop. The title spans
// are what the book's \subsubsection{...} set: an IEEE number ("1)") and a bold name may both
// precede them, and the body that follows is the paragraph's, not the heading's.
func runinTitleEnd(node *paperdoc.Node, text string, skip int) int {
	if count := runinTitleSpans(node); count > 0 && count <= len(node.Content) {
		end := 0
		for _, span := range node.Content[:count] {
			if span.Type == "text" {
				end += strtext.Size(strtext.PtrText(span.Text))
			} else {
				end++
			}
		}
		if end > skip {
			return end
		}
	}
	bold := 0
	for _, span := range node.Content {
		if span.Type != "text" || span.Style == nil || !strings.HasPrefix(strtext.PtrText(span.Style.Series), "b") {
			break
		}
		bold += strtext.Size(strtext.PtrText(span.Text))
	}
	if bold > skip {
		return bold
	}
	runes := []rune(text)
	for at := skip; at < len(runes); at++ {
		if runes[at] == '.' && (at+1 == len(runes) || strtext.IsSpace(runes[at+1])) {
			return at + 1
		}
	}
	return len(runes)
}

// Heading is the heading's markup: its directives, number and title, its paragraph's body when run in, and its labels.
func Heading(ctx *core.Ctx, env core.Env, node *paperdoc.Node) string {
	info := headings(ctx).headingInfo[node.ID]
	directive := headings(ctx).headingPlan[node.ID]
	lines := headingDirectives(ctx, directive)
	if info.level == 1 {
		sectionReset(ctx, info)
	}
	label := ctx.Labels.Own(node.ID)
	if label != "" && info.number != nil {
		recordHeadingReference(ctx, info, label)
	}
	// A run-in heading is set in its paragraph's line (IEEEtran's \subsubsection): the title is
	// styled as printed, the body stays in the same paragraph, and no heading element is written
	// for it -- a Typst heading is a block of its own and would put the paragraph's text in the
	// heading and on the next line. Its number, when the class prints one the heading counter
	// does not say ("1)"), is text of the title; a numbered label's references keep LaTeX's number
	// through a link target placed after the title. The directives above still stand: they set up
	// what follows.
	mark := headMark(ctx, node, func(cut bool) string { return headTitle(ctx, env, node, info, cut) })
	if info.runin {
		lines = append(lines, runinReset(info)...)
		lines = append(lines, mark...)
		body := strtext.Strip(ctx.Renderer().Inline(ctx, node.Content, node.ID, info.titleEnd, env))
		title := runinTitle(ctx, env, node, info, label)
		if suffix := runinLabelSuffix(ctx, node, info, label); suffix != "" {
			title = strtext.Strip(title + suffix)
		}
		joined := markup.JoinPresent(" ", contentsAnchor(ctx, node.ID, "#metadata(none) "), title, strtext.ProtectStart(body))
		if joined != "" {
			lines = append(lines, joined)
		}
	} else {
		// A slide deck's frame title (slides.go): a new page, the title at its
		// recorded size at the page's top, the body below it.
		title := slides.SlideFrameTitle(ctx, node, info.level, headingTitle(ctx, env, node, info))
		if pagebreak := headingBreak(ctx, node, info.level); pagebreak != "" {
			lines = append(lines, pagebreak)
		}
		lines = append(lines, headingLine(ctx, info, directive, title, label)+contentsAnchor(ctx, node.ID, " "))
		lines = append(lines, mark...)
	}
	// The heading's other labels (\label{sec:a}\label{sec:b}) follow it as link targets.
	if anchors := ctx.Labels.Anchors(node.ID); anchors != "" {
		lines = append(lines, anchors)
	}
	return strings.Join(lines, "\n")
}

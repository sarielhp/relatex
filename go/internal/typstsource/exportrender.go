package typstsource

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/bibliography"
	"github.com/sarielhp/relatex/internal/typstsource/blocks"
	"github.com/sarielhp/relatex/internal/typstsource/code"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/front"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
	"github.com/sarielhp/relatex/internal/typstsource/panels"
	"github.com/sarielhp/relatex/internal/typstsource/slides"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
	"github.com/sarielhp/relatex/internal/typstsource/theorems"
	"github.com/sarielhp/relatex/internal/typstsource/typstfloats"
	"github.com/sarielhp/relatex/internal/typstsource/typstheadings"
	"github.com/sarielhp/relatex/internal/typstsource/typstinline"
	"github.com/sarielhp/relatex/internal/typstsource/typsttables"
)

// ---- one pass ----

func renderDocument(ctx *core.Ctx) string {
	ctx.BeginPass()
	parts := []panels.BoxPart{}
	page := ctx.Page
	for _, id := range ctx.Node(ctx.Doc.Document.Root).Children {
		if lines := openTail(ctx, id); lines != "" {
			parts = append(parts, panels.BoxPart{Markup: lines})
		}
		output := renderNode(ctx, panels.OnGround(core.Env{}, ctx.Node(id)), id)
		if hoisted, ok := ctx.Scope.Hoist(); ok {
			output = markup.JoinPresent("\n", hoisted, output)
		}
		panel := ctx.Node(id).Panel
		if floats, ok := typstfloats.Release(ctx); ok {
			output, panel = markup.JoinPresent("\n\n", output, floats), nil
		}
		output = slides.SlideRootBlock(ctx, id, output)
		if output != "" {
			parts = append(parts, panels.BoxPart{Panel: panel, Markup: output})
			ctx.Deck.SetBegun(true)
		}
	}
	ctx.Page = page
	if closing := closeAbstract(ctx); closing != "" {
		parts = append(parts, panels.BoxPart{Markup: closing})
	}
	body := typstinline.ReleaseFloatNotes(strings.Join(panels.Boxed(parts), "\n\n"))
	if !ctx.Counters.Sectioned() {
		body = typstheadings.WithoutRestarts(body)
	}
	settings := documentSettings(ctx)
	frontMatter := frontMatterBlock(ctx)
	if trailing := front.TrailingNotes(ctx, core.Env{}); trailing != "" {
		body = markup.JoinPresent("\n\n", body, trailing)
	}
	sections := []string{}
	for _, part := range []string{header, settings, bibliography.Setup(ctx), frontMatter, front.LicenceBlock(ctx), body} {
		if part != "" {
			sections = append(sections, part)
		}
	}
	return strings.Join(sections, "\n\n") + "\n"
}

// frontMatterBlock: the front matter; a two-column class sets its title block full-width (parent scope), as in the
// column flow it would stand in the first column only. Typst prints no footnote set in that float, so its notes are
// written after it (typstinline.ReleaseFloatNotes).
func frontMatterBlock(ctx *core.Ctx) string {
	if ctx.Page.Columns <= 1 {
		return front.Matter(ctx, core.Env{})
	}
	matter := front.Matter(ctx, core.Env{PageFloat: true})
	if matter == "" {
		return ""
	}
	return typstinline.ReleaseFloatNotes("#place(top, float: true, scope: \"parent\")[\n" + matter + "\n]" + typstinline.FloatNotesRelease)
}

// documentSettings: global settings learned in the first pass: float supplements, references, resets.
func documentSettings(ctx *core.Ctx) string {
	setup := ctx.Page
	if setup.Width == 0 {
		setup = pagesetup.DerivePageSetup(ctx.Doc.Document, pagesetup.LayoutData{})
	}
	lines := []string{"#show <ltd-nonumber>: set math.equation(numbering: none)",
		"#show <ltd-aligned>: set math.equation(numbering: none)", tagClearanceRules(ctx),
		`#show figure.where(kind: "ltd-bibitem"): set block(breakable: true)`}
	if setup.TagsLeft {
		// LaTeX printed the numbers at the left margin (eqnumbers.go): flush them at the
		// container's start (a column's left edge in two columns), the formula centred
		// between them as Typst centres every display.
		lines = append(lines, "#set math.equation(number-align: start)")
	}
	lines = append(setup.PageLines(), lines...)

	// The document's declared language (decision 080) and its normalsize (pagesetup.go);
	// Typst's own defaults are English and 11pt.
	language := decodeLanguage(ctx.Doc.Document)
	if line := setup.TextLine(language.present, language.source, language.tag); line != "" {
		lines = append([]string{line}, lines...)
	}
	if ctx.Page.Ink != "" {
		lines = append(lines, "#set text(fill: rgb("+strconv.Quote(ctx.Page.Ink)+"))")
	}
	if line := setup.ParLine(); line != "" {
		lines = append(lines, line)
	}
	lines = append(lines, ctx.Figures.Lines()...)
	if document := ctx.Doc.Document; document != nil && len(document.NoteOrder) > 0 {
		lines = append(lines, notedParagraphs)
	}
	lines = append(lines, typstheadings.HeadingReferences(ctx), typstheadings.Probe)
	if rule := typstheadings.ContentsRule(ctx); rule != "" {
		lines = append(lines, rule)
	}
	if hasQuotes(ctx.Doc.Document) {
		lines = append(lines, quoteRule)
	}
	if line := slides.SlideFitSetup(ctx); line != "" {
		lines = append(lines, line)
	}
	if ctx.Counters.Sectioned() {
		// The counters a section restarts are those whose numbering is section-relative from the place it
		// became so (ltd-reset, filled there): headings before it restart nothing.
		lines = append(lines, "#let "+resetStateName+" = state(\""+resetStateName+"\", ())",
			"#show heading.where(level: 1): it => { context { for c in "+resetStateName+".get() { c.update(0) } }; it }")
	}
	return strings.Join(lines, "\n")
}

// quoteRule sets a quotation as LaTeX does, indented on both sides by the margin of a list.
const quoteRule = `#show quote.where(block: true): it => block(width: 100%, inset: (x: 2.5em), spacing: 1.2em, it.body)`

func hasQuotes(document *paperdoc.Document) bool {
	if document == nil {
		return false
	}
	for _, node := range document.Nodes {
		if node != nil && node.Type == "quote" {
			return true
		}
	}
	return false
}

// notedParagraphs keeps a note on the page of its call. Typst places a line with its note first and then, against a
// lone line at a page's foot or head, moves the line to the next page: the note stays behind, a page before its call
// (papers2/0320, papers2/0482). A paragraph whose note prints on another page may therefore break anywhere, as TeX
// breaks one for a small penalty; every other one keeps Typst's rule. Typst lays the document out until nothing
// changes: a paragraph once let loose leaves a mark (ltd-loose) that the next layout reads, so it stays loose when
// its note is in place. The call of a note stands in the paragraph after a weak space of no width.
const notedParagraphs = `#let ltd-noted(it) = if it.func() == h { it.amount == 0pt and it.at("weak", default: false) } else if it.has("children") { it.children.any(ltd-noted) } else if it.has("child") { ltd-noted(it.child) } else if it.has("body") { type(it.body) == content and ltd-noted(it.body) } else { false }
#let ltd-calls = counter("ltd-calls")
#show par: it => if ltd-noted(it.body) {
  ltd-calls.step()
  context {
    let own = ltd-calls.get()
    let apart(entry) = entry.note.location().page() != entry.location().page() and ltd-calls.at(entry.note.location()) == own
    if query(<ltd-loose>).any(mark => mark.value == own) or query(footnote.entry).any(apart) {
      [#metadata(own) <ltd-loose>]
      set text(costs: (widow: 0%, orphan: 0%))
      it
    } else { it }
  }
} else { it }`

// tagClearanceRules: Typst centres a numbered display over the whole container
// and flushes its number at the right edge, so a wide display's last glyph
// prints over the number's "(" (papers6/0785 (3.15), (3.20)). As amsmath
// does, a display whose number would stand within 1em of the formula drops
// the number to a line of its own at the right. The element keeps its
// numbering, so counters, probes and references are unchanged; the body is
// centred over the container, so the clearance is the container width less
// the body and twice the tag and gap widths; the body is measured as a
// block equation, as printed, since a bare body measures narrow without
// its math spacing. The acceptance checker's
// marker build turns it off with the ltd-tag-below state: there a second
// equation element would nest a second pair of markers inside the first.
// ltd-aligned-tags pads a merged display's tag column to the block's width, so each
// row's number stands at the right edge (off in the marker build likewise). A document
// whose numbers LaTeX set at the left (eqnumbers.go) mirrors both: number-align: start
// in the settings, the dropped tag aligned left here, and the merged tag column first.
const tagClearance = tagBelowState + "\n" + `#show math.equation.where(block: true): it => context if it.has("label") and it.label == <ltd-measure> { it } else {
  let numbered = it.numbering != none
  layout(size => {
    let body = measure([#math.equation(block: true, numbering: none, it.body) <ltd-measure>]).width
    let gap = measure([m]).width
    let tag = if numbered { numbering(it.numbering, ..counter(math.equation).at(it.location())) } else { none }
    let tagged = numbered and ltd-tag-below.at(it.location())
    let tag-width = if numbered { measure(tag).width } else { 0pt }
    let needed = body + if numbered { 2 * tag-width + 2 * gap } else { 0pt }
    // Wider than the column, as Typst's layout judges fitting (Abs::fits: 1e-4pt slack, typst-library
    // layout/abs.rs): a display that fits by construction (ltd-aligned-tags) is not caught by rounding.
    if body > size.width + 0.0001pt {
      // Wider than the column: a display is never wrapped, so it is scaled down to the container
      // (numbering, label and tag column kept: the element itself is scaled, in a box as wide as it
      // and its tag need).
      let f = size.width / needed
      let fits = none
      if block.breakable {
        // One that breaks across pages (keepMerged) is not boxed: its text is set smaller, to the size whose
        // width (scaling text plus fixed spaces, measured at 1 and f) fits. A display whose width does not
        // scale with its text (an image) keeps the box.
        let at(s) = measure([#set text(size: s * text.size); #math.equation(block: true, numbering: none, it.body) <ltd-measure>]).width
        let per = (body - at(f)) / (1 - f)
        let extra = if numbered { 2 * tag-width + 2 * gap } else { 0pt }
        if per > 0pt {
          let s = (size.width - (body - per)) / (per + extra)
          if s > 0 and at(s) + s * extra <= size.width + 0.0001pt { fits = s }
        }
      }
      if fits != none { text(size: fits * text.size, it) } else {
        scale(x: f * 100%, y: f * 100%, reflow: true, box(width: needed, it))
      }
    } else if tagged and needed > size.width {
      block(width: 100%)[ #math.equation(block: true, numbering: none, it.body) #v(0.7em) #align(right)[#tag] #v(0.7em) ]
    } else { it }
  })
}
` + "\n" + alignedTagsHelper + "\n" + spreadHelper

// tagBelowState and alignedTagsHelper are definitions a book's chapter files repeat when they use them
// (chapterImports): a chapter imports only the preamble, not main.typ's settings.
// tagClearanceFor is the tagClearance show rule (above), mirrored to the left for a
// leqno document: the dropped number aligns at the container's start, not its right.
func tagClearanceRules(ctx *core.Ctx) string {
	if ctx.Page.TagsLeft {
		return strings.Replace(tagClearance, "#align(right)[#tag]", "#align(left)[#tag]", 1)
	}
	return tagClearance
}

const tagBelowState = `#let ltd-tag-below = state("ltd-tag-below", true)`

const alignedTagsHelper = `#let ltd-aligned-tags(tags, plain, tagged, gathered: false, indent: none) = context {
  // The lines of a gather, each with a middle of its own.
  let formula = if plain.body.func() == math.equation { plain.body.body } else { plain.body }
  let lines = if gathered and formula.has("children") {
    let found = ((),)
    for part in formula.children {
      if part.func() == linebreak { found.push(()) } else { found.last().push(part) }
    }
    found.map(line => math.equation(block: true, numbering: none, line.join()))
  } else { (plain,) }
  let lead(at) = if gathered { lines.map(at) } else { at(plain) }
  if not ltd-tag-below.get() { tagged(lead(_ => 0pt), 0pt) } else {
    layout(size => {
      let gap = measure([m]).width
      // The tagged display itself is measured with no pad: its tag column and the alignment
      // around it are wider than the plain display and its widest tag, so a pad taken from
      // those set it past the container, where the display show rule scaled it into a box
      // that never breaks across pages (case 20261216-tall-display).
      let natural = measure(tagged(lead(_ => 0pt), 0pt)).width
      let numbers = natural - calc.max(..lines.map(line => measure(line).width))
      // A formula stands in the middle of the line, or as near to it as its number leaves it room, or as far in as
      // the document sets its displays.
      let place(line) = {
        let width = measure(line).width
        let middle = if indent == none { (size.width - width) / 2 } else { indent }
        calc.max(0pt, calc.min(middle, size.width - numbers - gap - width))
      }
      let room = size.width - measure(tagged(lead(place), 0pt)).width
      // Too wide for its numbers a gap apart: set a gap apart, the display show rule fits it to the container.
      if room >= gap - 0.001pt { tagged(lead(place), room) } else { tagged(lead(_ => 0pt), gap) }
    })
  }
}`

// ---- structure ----

// renderNode is a node's Typst followed by the long descriptions of the images it holds that no
// node inside it placed (decision 110); inside a float they wait for the figure's end, and before a caption outside one for the caption.
func renderNode(ctx *core.Ctx, env core.Env, id string) string {
	if env.FloatDepth > 0 {
		return renderNodeOnly(ctx, env, id)
	}
	next := blocks.NextSibling(ctx, id)
	waited, end := ctx.Descriptions.Block()
	written := renderNodeOnly(ctx, env, id)
	output := markup.JoinPresent("\n\n", written, strings.Join(append(waited, end(captionAfter(ctx, next))...), "\n\n"))
	// The page break of a restarted count stands ahead of a lead-in's block: Typst breaks no page inside one.
	return ctx.Page.AtRestart(id, blocks.StickyLeadIn(ctx, env, output, id, next))
}

// captionAfter reports whether the next block is the caption of a picture outside a float (\captionof): a paragraph that the label of a
// figure stands in (books/0003, Figure 1.1).
func captionAfter(ctx *core.Ctx, next string) bool {
	if next == "" || ctx.Consumed(next) || ctx.Node(next).Type != "paragraph" {
		return false
	}
	return slices.ContainsFunc(ctx.Labels.Of(next), func(name string) bool {
		label := ctx.Doc.Document.Labels[name]
		return label != nil && label.Counter == "figure"
	})
}

// renderNodeOnly wraps the abstract's blocks in #abstract[...]: it opens before the first block that
// prints and closes after the last block of the abstract, printed or not (its heading line is consumed
// by the template's own title, papers/0015). The last block may stand inside a container that renders
// it without a renderNodeOnly of its own (a list item's first paragraph, papers/0217's PACS numbers):
// the wrap then opens before and closes after the outermost ancestor whose last descendant is that
// block, so the rest of the body never lands inside the abstract block.
func renderNodeOnly(ctx *core.Ctx, env core.Env, id string) string {
	tableScaleReport(ctx, env, id)
	if len(ctx.Front.AbstractBlocks()) == 0 || env.FloatDepth > 0 {
		return renderKind(ctx, env, id)
	}
	opened := false
	if !ctx.Abstract.Open() && holdsAbstractBlock(ctx, id) {
		// Mark the wrapper open before rendering children: a block inside it must not open a
		// second wrapper while this one's output is still being built.
		ctx.Abstract.SetOpen(true)
		opened = true
	}
	floatEnv := env
	if ctx.Abstract.Open() && ctx.Page.Columns > 1 {
		// A two-column abstract is a page-wide float: its notes are written after it (closeAbstract).
		// Keep container nodes from carrying PageFloat past the child that closes the abstract.
		floatEnv.PageFloat = true
		if typstinline.TypstSource(ctx.Node(id).Type) != "children" {
			env.PageFloat = true
		}
	}
	output := renderKind(ctx, env, id)
	if opened {
		if output != "" {
			output = abstractOpenLine(ctx, floatEnv) + output
		} else {
			ctx.Abstract.SetOpen(false)
		}
	}
	if abstractClosesAt(ctx, id) {
		output = markup.JoinPresent("\n", output, closeAbstract(ctx))
	}
	return output
}

// tableScaleReport: a table a whole-table layout shrinks (wholeTable, tablefit.go) is a loss of
// fidelity, and the writer says so: it is shrunk only when its recorded height runs past the
// layout's height under its float's caption reserve, by the ratio of the two. The report names
// the table (its first cell's words) and the factor.
func tableScaleReport(ctx *core.Ctx, env core.Env, id string) {
	if ctx.Doc.Nodes == nil {
		return
	}
	// Only a node holding a grid can report; skipping the rest keeps the anchored
	// neighbour lookup off every other block of a hand-built or whole page.
	holdsGrid := false
	if ctx.Doc.Nodes[id] == nil {
		return
	}
	for _, span := range ctx.Doc.Nodes[id].Content {
		if span != nil && span.Grid != nil {
			holdsGrid = true
			break
		}
	}
	if !holdsGrid {
		return
	}
	in, anchor := "", ""
	if env.TableFloat != nil {
		in = env.TableFloat.ID
	} else {
		anchor = id
	}
	if !typstfloats.ParentFloatedIn(ctx, env, in, anchor) || typsttables.TableScaleLimitFor(ctx, env, anchor) <= 0 {
		return
	}
	tableScaleReportNode(ctx, env, ctx.Doc.Nodes[id])
}

// gridScaled: a grid this pass set whole beside a parent float and shrank: a breakable grid
// (tableDepth 1, the layout wholeTable writes -- in a table float, or at the top level beside
// a near parent float) whose height runs past the layout under the caption reserve. A grid
// with no parent neighbour is never scaled, and not reported.
func gridScaled(ctx *core.Ctx, env core.Env, grid *paperdoc.Grid) bool {
	in, anchor := "", ""
	if env.TableFloat != nil {
		in = env.TableFloat.ID
	} else {
		anchor = typsttables.GridAnchor(ctx, grid)
	}
	limit := typsttables.TableScaleLimitFor(ctx, env, anchor)
	height := typsttables.TableModelHeight(grid)
	scaled := env.TableDepth == 0 && typsttables.TableBreakable(grid) && typstfloats.ParentFloatedIn(ctx, env, in, anchor) &&
		limit > 0 && height > limit

	return scaled
}

// tableScaleReportNode: tableScaleReport over one node's own grids, not those of its child
// blocks, which renderNodeOnly reports for themselves.
func tableScaleReportNode(ctx *core.Ctx, env core.Env, node *paperdoc.Node) {
	if node == nil {
		return
	}
	anchor := ""
	if env.TableFloat == nil {
		anchor = node.ID
	}
	limit := typsttables.TableScaleLimitFor(ctx, env, anchor)
	for _, span := range node.Content {
		if span == nil || span.Grid == nil {
			continue
		}
		grid := span.Grid
		height := typsttables.TableModelHeight(grid)
		if !gridScaled(ctx, env, grid) {
			continue
		}
		name := gridName(grid)
		ctx.Losses.Lose(name, "table "+name+" set whole beside a float spanning the columns, "+
			"scaled to "+strconv.FormatFloat(strtext.RubyRound(100*limit/height), 'f', -1, 64)+"% of its recorded height")
	}
}

// gridName: the words a table is called by: its first cell's whole text (a loss report may be
// long; no part of the name is cut), else its id.
func gridName(grid *paperdoc.Grid) string {
	if len(grid.Cells) > 0 && grid.Cells[0] != nil {
		words := []string{}
		for _, span := range grid.Cells[0].Content {
			if span != nil && span.Type == "text" && span.Text != nil {
				words = append(words, *span.Text)
			}
		}
		if name := strings.Join(words, " "); name != "" {
			return name
		}
	}
	if id, ok := grid.Extra["id"].(string); ok && id != "" {
		return id
	}
	return "a table"
}

// holdsAbstractBlock: the node's subtree holds an abstract block.
func holdsAbstractBlock(ctx *core.Ctx, id string) bool {
	found := false
	typstheadings.Walk(ctx, id, func(node *paperdoc.Node) {
		if slices.Contains(ctx.Front.AbstractBlocks(), node.ID) {
			found = true
		}
	})
	return found
}

// abstractClosesAt: id is the outermost ancestor (the block itself included, the document root
// excluded) whose subtree ends with the abstract's last block: no ancestor of id also ends with
// that block, so the closer lands here and not inside a container's own brackets.
func abstractClosesAt(ctx *core.Ctx, id string) bool {
	last := ctx.Front.AbstractBlocks()[len(ctx.Front.AbstractBlocks())-1]
	if !isAncestorOrSelf(ctx, id, last) || !endsWithBlock(ctx, id, last) {
		return false
	}
	parent := ctx.Parents.Of(id)
	if parent == "" || parent == ctx.Doc.Document.Root {
		return true
	}
	return !endsWithBlock(ctx, parent, last)
}

// isAncestorOrSelf: anc is id or an ancestor of id in the document tree.
func isAncestorOrSelf(ctx *core.Ctx, anc, id string) bool {
	for current := id; current != ""; current = ctx.Parents.Of(current) {
		if current == anc {
			return true
		}
	}
	return false
}

// endsWithBlock: id's subtree ends with last: in document order nothing of the
// subtree follows last except what is inside last itself (a paragraph's spans
// stand after it in its own subtree).
func endsWithBlock(ctx *core.Ctx, id, last string) bool {
	passed, ok := false, true
	var visit func(nid string)
	visit = func(nid string) {
		node := ctx.Node(nid)
		if node == nil || !ok {
			return
		}
		if nid == last {
			passed = true
			return
		}
		if passed {
			ok = false
			return
		}
		for _, child := range node.Children {
			visit(child)
		}
	}
	visit(id)
	return ok
}

// abstractOpenLine: the abstract block as LaTeX prints it, from the recorded spans, never the
// class name: the body at its recorded size; a run-in title already stands in the first
// paragraph with its own spans (bold italic, small caps); a title on a line of its own prints
// on that line, at its recorded size and alignment; no title, no heading line.
func abstractOpenLine(ctx *core.Ctx, env core.Env) string {
	open := "#block(width: 100%, inset: (x: 2em))["
	if front.AbstractAtEdge(ctx) {
		open = "#block(width: 100%)["
	}
	if ctx.Front.AbstractBodySize() > 0 && front.BelowBodySize(ctx, ctx.Front.AbstractBodySize()) {
		open += "#set text(size: " + front.PtText(ctx.Front.AbstractBodySize()) + ")\n"
	} else {
		open += "\n"
	}
	if ctx.Front.AbstractRunIn() || ctx.Front.AbstractHeadingBlock() == "" {
		return floatAbstract(ctx, open)
	}
	node := ctx.Node(ctx.Front.AbstractHeadingBlock())
	line := strtext.Strip(typstinline.Inline(ctx, env, node.Content, node.ID, 0))
	if pt, ok := front.DominantSizePt(markup.BlockSpans(node)); ok && pt != ctx.Front.AbstractBodySize() {
		line = "#block[#set text(size: " + front.PtText(pt) + ")\n" + line + "]"
	}
	if strtext.PtrText(node.Align) == "center" {
		line = "#align(center)[" + line + "]"
	}
	return floatAbstract(ctx, open+line+"\n\n")
}

// floatAbstract: a two-column class sets its abstract full-width, above the columns.
func floatAbstract(ctx *core.Ctx, open string) string {
	if ctx.Page.Columns > 1 {
		return "#place(top, float: true, scope: \"parent\")[" + open
	}
	return open
}

// closeAbstract: the bracket that ends an open abstract, else nothing; after a two-column abstract (a page-wide
// float), the place its notes are released to (typstinline.ReleaseFloatNotes). An abstract with no room below a long
// list of authors goes to the next page, and the text after it waits for it there (papers2/0351).
func closeAbstract(ctx *core.Ctx) string {
	if !ctx.Abstract.Open() {
		return ""
	}
	ctx.Abstract.SetOpen(false)
	if ctx.Page.Columns > 1 {
		return "]]\n#place.flush()" + typstinline.FloatNotesRelease
	}
	return "]"
}

func renderKind(ctx *core.Ctx, env core.Env, id string) string {
	if ctx.Consumed(id) {
		return ""
	}
	node := ctx.Node(id)
	kind := node.Type
	switch {
	case kind == "framed" && ruleFramed(node) && (node.Panel == nil || node.Panel.Line == ""):
		// A \framebox around code: the frame the PDF draws.
		// Its lines start at the frame's left edge, also in a centred figure, and take no paragraph indent of the
		// document: the indents of the code are their own.
		return "#block(stroke: 0.5pt, inset: 6pt)[\n#set align(left)\n#set par(first-line-indent: 0pt)\n" + renderChildren(ctx, env, node) + "\n]"
	case kind == "quote":
		return "#quote(block: true)[\n" + renderChildren(ctx, env, node) + "\n]"
	case typstinline.TypstSource(kind) == "children":
		return renderChildren(ctx, env, node)
	case kind == "heading" || kind == "paragraph":
		return renderText(ctx, env, node)
	case kind == "display_math":
		return blocks.Display(ctx, env, node)
	case kind == "theorem":
		return theorems.Theorem(ctx, env, node)
	case kind == "proof":
		return theorems.Proof(ctx, env, node)
	case kind == "code":
		return code.Code(ctx, env, node)
	case kind == "ordered_list" || kind == "unordered_list" || kind == "description_list":
		return typstfloats.List(ctx, env, node)
	case kind == "figure_float" || kind == "table_float":
		return typstfloats.Float(ctx, env, node)
	case kind == "document_page_total":
		// The page total's label (lastpage's TotPages, papers/0097) prints nothing where it is set;
		// its references link to it.
		return ctx.Labels.Anchors(node.ID)
	}
	return ""
}

// renderText writes a paragraph or a heading, in its frame when it has one of its own.
func renderText(ctx *core.Ctx, env core.Env, node *paperdoc.Node) string {
	column := ctx.TextWidthPt()
	if ctx.Page.Columns > 1 {
		column = ctx.Page.ColumnWidthPt()
	}
	node = panels.WithoutBox(node)
	if own, opening, framed := panels.FramedParagraph(node, column); framed && node.Type == "paragraph" {
		return opening + renderText(ctx, env, own) + "\n]"
	}
	if _, ok := ctx.Headings.Level(node.ID); ok {
		return typstheadings.Heading(ctx, env, node)
	}
	if entry := typstheadings.ContentsEntry(ctx, env, node); entry != "" {
		return entry
	}
	return front.SmallPrint(ctx, env, node, typstinline.Paragraph(ctx, env, node))
}

func renderChildren(ctx *core.Ctx, env core.Env, node *paperdoc.Node) string {
	return renderNodeSlice(ctx, env, node.Children)
}

// ruleFramed tells a framed node made from a box's four rules (papersource/frames.go), which no environment set.
func ruleFramed(node *paperdoc.Node) bool {
	return strings.HasSuffix(node.Provenance.InspectionKey, "/frame")
}

// tabbingLabel: a paragraph holding only a case number ("0.", "3a.") -- one tabbing row's
// label, which the collector set as its own paragraph (papers2/0469). One with a formula behind its number is a line of the text.
var tabbingLabel = regexp.MustCompile(`\A\s*\d+[a-z]?\.\s*\z`)

// tabbingMerges: where a sibling sequence holds two or more such labels it is a tabbing: each
// label (a run of them, "3." then "3a.") opens the row its following paragraph holds, and they
// are written as one line together (defect 6) instead of the label alone on its own.
func tabbingMerges(ctx *core.Ctx, ids []string) map[int][]int {
	// A plain paragraph: neither a bibliography item nor a heading paragraph.
	body := func(id string) bool {
		if ctx.Node(id).Type != "paragraph" || len(ctx.Citations.InBlock(id)) > 0 {
			return false
		}
		_, heading := ctx.Headings.Level(id)
		return !heading
	}
	words := func(span *paperdoc.Span) bool { return span.Type != "text" }
	label := func(id string) bool {
		return body(id) && !slices.ContainsFunc(ctx.Node(id).Content, words) && tabbingLabel.MatchString(markup.Plain(ctx.Node(id)))
	}
	count := 0
	for _, id := range ids {
		if label(id) {
			count++
		}
	}
	if count < 2 {
		return nil
	}
	merges := map[int][]int{}
	for index := 0; index < len(ids); index++ {
		if !label(ids[index]) {
			continue
		}
		row := []int{index}
		next := index + 1
		for next < len(ids) && label(ids[next]) {
			row = append(row, next)
			next++
		}
		if next < len(ids) && body(ids[next]) {
			merges[index] = append(row, next)
			index = next
		}
	}
	if len(merges) == 0 {
		return nil
	}
	return merges
}

// openTail begins the last part in one column before its first block: the lines that set the page, "" before any other block.
func openTail(ctx *core.Ctx, id string) string {
	tail := ctx.Page.Tail
	if tail.First == "" || id != tail.First {
		return ""
	}
	ctx.Page = ctx.Page.InOneColumn()
	return tail.Lines()
}

func renderNodeSlice(ctx *core.Ctx, env core.Env, ids []string) string {
	merges := tabbingMerges(ctx, ids)
	outputs := []string{}
	kept := []string{}
	boxes := []*paperdoc.Panel{}
	for index, id := range ids {
		var output string
		tail := openTail(ctx, id)
		if row, ok := merges[index]; ok {
			// The row's labels and its paragraph, written once here; every part is consumed,
			// so none is written again below.
			labels := []string{}
			for _, at := range row {
				ctx.Consume(ids[at])
			}
			for _, at := range row[:len(row)-1] {
				part := strtext.Escape(strtext.Strip(markup.Plain(ctx.Node(ids[at]))))
				labels = append(labels, markup.JoinPresent(" ", ctx.Labels.Anchors(ids[at]), part))
			}
			body := typstinline.Paragraph(ctx, panels.OnGround(env, ctx.Node(id)), ctx.Node(ids[row[len(row)-1]]))
			output = markup.JoinPresent(" ", strings.Join(labels, " "), body)
		} else {
			output = renderNode(ctx, panels.OnGround(env, ctx.Node(id)), id)
		}
		if hoisted, ok := ctx.Scope.Hoist(); ok {
			output = markup.JoinPresent("\n", hoisted, output)
		}
		panel := ctx.Node(id).Panel
		if floats, ok := typstfloats.Release(ctx); ok {
			output, panel = markup.JoinPresent("\n\n", output, floats), nil
		}
		output = markup.JoinPresent("\n\n", tail, output)
		if output != "" {
			// A slide deck's section page closing a frame (slides.go).
			output = slides.SlideSectionPage(ctx, id, index == len(ids)-1, output)
			outputs = append(outputs, output)
			kept = append(kept, id)
			boxes = append(boxes, panel)
			ctx.Deck.SetBegun(true)
		}
	}
	// A slide deck's frame bodies are fitted to their page (slides.go).
	outputs = slides.SlideFrameFit(ctx, kept, outputs)
	parts := make([]panels.BoxPart, len(outputs))
	for index, output := range outputs {
		parts[index].Markup = output
		if len(outputs) == len(boxes) {
			parts[index].Panel = boxes[index]
		}
	}
	return strings.Join(panels.Boxed(parts), "\n\n")
}

// ---- labels ----

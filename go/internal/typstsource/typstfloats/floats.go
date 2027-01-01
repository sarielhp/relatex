package typstfloats

import (
	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/rubynum"
	"github.com/sarielhp/relatex/internal/typstsource/code"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	"github.com/sarielhp/relatex/internal/typstsource/numbering"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
	"github.com/sarielhp/relatex/internal/typstsource/panels"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
	"github.com/sarielhp/relatex/internal/typstsource/typstinline"
	"github.com/sarielhp/relatex/internal/typstsource/typsttables"
	"slices"
	"strings"
)

// ---- floats and tables ----

// ParentFloated reports whether a float that spans the columns (WideFloatOptions: it is set
// with placement: top, scope: "parent") is near the table being set, within a page's worth of
// recorded float height (parentNeighbours): across a breakable table, Typst 0.15.1's PDF tag builder fails ("parent group",
// papers5/1210), so such a table is set whole instead (tablefit.go). The scope is the tables
// among the floats around it, not the whole document: one wide float flooded with a breakable
// table far from it must not take every table of the paper with it (its recorded page data
// cannot say where Typst sets the table, so distance is counted in the floats between them).
// A table outside any float is scoped the same way from its own block: a wide float a page's
// worth of recorded float heights away is no neighbour and it breaks as LaTeX broke it.
func ParentFloated(ctx *core.Ctx, env core.Env) bool {
	in := ""
	if env.TableFloat != nil {
		in = env.TableFloat.ID
	}
	return ParentFloatedIn(ctx, env, in, "")
}

// ParentFloatedIn is ParentFloated for a table in a float whose body is being written, in, or at
// the top level for a table in the block anchor. An anchorless top-level table is never
// parent-floated.
func ParentFloatedIn(ctx *core.Ctx, env core.Env, in, anchor string) bool {
	key := in + "\x00" + anchor
	memo := state(ctx)
	if memo.floated != nil && memo.floatedIn == key {
		return *memo.floated
	}
	found := parentFloatedAt(ctx, env, in, anchor)
	memo.floated, memo.floatedIn = &found, key
	return found
}

// parentFloatedAt: parentFloatedIn uncached.
func parentFloatedAt(ctx *core.Ctx, env core.Env, in, anchor string) bool {
	return len(ParentNeighbours(ctx, env, in, anchor)) > 0
}

// FloatItem is one float of the body in reading order: its id, whether it is set across the
// columns, and whether a table could stand inside it.
type FloatItem struct {
	Block  string
	Parent bool
	Table  bool
}

// FloatOrder is the body's floats in reading order, and the one whose body is being written (nil
// at the top level, where a table of its own is no float's body). A breakable table is set whole
// for a parent float near the float it stands in: only a table inside a float is written like
// this (wholeTable), a top-level one has no page-break tag to tag. A float's ids missing from the
// node map (a hand-built page) carry no body, so they cannot hold a table.
func FloatOrder(ctx *core.Ctx, env core.Env) ([]FloatItem, *FloatItem) {
	items := floatItems(ctx)
	if env.TableFloat == nil || env.TableFloat.ID == "" {
		return items, nil
	}
	for at := range items {
		if items[at].Block == env.TableFloat.ID {
			return items, &items[at]
		}
	}
	return items, nil
}

// floatItems is the list of FloatOrder, made once for each pass and page setup (a part of one column may end a document of two): every
// table and algorithm asks for it.
func floatItems(ctx *core.Ctx) []FloatItem {
	memo := state(ctx)
	page := [3]float64{float64(ctx.Page.Columns), ctx.Page.ColumnWidthPt(), ctx.Page.Height - ctx.Page.Top - ctx.Page.Bottom}
	if memo.order != nil && memo.orderPage == page {
		return memo.order
	}
	items := []FloatItem{}
	ctx.Walk(ctx.Doc.Document.Root, func(node *paperdoc.Node) {
		if node.Type != "figure_float" && node.Type != "table_float" {
			return
		}
		// A table can stand in a figure's body (a float wrapping a tabular); the tag failure
		// is the parent float's, so any parent float beside the table counts as the near
		// neighbour, holding a grid or only images (papers5/1210). The table flag records
		// whether the float itself holds a table (holdsTable), for its own-float case.
		table := node.Type == "table_float" || HoldsTable(ctx, node)
		items = append(items, FloatItem{Block: node.ID, Parent: strings.Contains(WideFloatOptions(ctx, node), "parent"), Table: table})
	})
	memo.order, memo.orderPage = items, page
	return items
}

// present: every id is in the node map (else nodesOf's lookup would fail on a hand-built page).
func present(ctx *core.Ctx, ids []string) bool {
	for _, id := range ids {
		if ctx.Doc.Nodes[id] == nil {
			return false
		}
	}
	return true
}

// HoldsTable reports whether a float's body holds a table (a figure wrapping a tabular, as papers5/1210's wide
// float does): some span at or under the float carries a grid. A float holding only images or
// text does not hold a table, however well its ids are known.
func HoldsTable(ctx *core.Ctx, node *paperdoc.Node) bool {
	seen := map[*paperdoc.Node]bool{}
	stack := []*paperdoc.Node{node}
	for len(stack) > 0 {
		current := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if current == nil || seen[current] {
			continue
		}
		seen[current] = true
		for _, span := range current.Content {
			if span != nil && span.Grid != nil {
				return true
			}
		}
		for _, child := range current.Children {
			if found := ctx.Doc.Nodes[child]; found != nil {
				stack = append(stack, found)
			}
		}
	}
	return false
}

// stack to at the column width, and how many images have a height.
func floatImageStats(ctx *core.Ctx, node *paperdoc.Node, column float64) (float64, float64, int) {
	widest, stack, images := 0.0, 0.0, 0
	var walk func(id string, depth int)
	walk = func(id string, depth int) {
		child := ctx.Doc.Nodes[id]
		if depth > 8 || child == nil {
			return
		}
		for _, span := range child.Content {
			if span == nil {
				continue
			}
			if span.Type == "image" && span.WidthSP != nil {
				width := geometry.SPToBP(float64(*span.WidthSP))
				widest = max(widest, width)
				if span.HeightSP != nil && width > 0 {
					stack += float64(geometry.SPToBP(float64(*span.HeightSP)) * min(1, column/width))
					images++
				}
			}
			if span.Grid != nil {
				widest = max(widest, geometry.SPToBP(rubynum.Float(span.Grid.Extra["width_sp"])))
			}
		}
		for _, id := range child.Children {
			walk(id, depth+1)
		}
	}
	walk(node.ID, 0)
	return widest, stack, images
}

// floatLabel returns the label of a float: its own, or else the first of its caption or the caption's text.
func floatLabel(ctx *core.Ctx, node, caption, textNode *paperdoc.Node) string {
	label := ctx.Labels.Own(node.ID)
	for _, owner := range []*paperdoc.Node{caption, textNode} {
		if names := ctx.Labels.Of(owner.ID); label == "" && len(names) > 0 {
			label = names[0]
		}
	}
	return label
}

// Float writes a figure or table float, its caption and directives.
func Float(ctx *core.Ctx, env core.Env, node *paperdoc.Node) string {
	env.FloatWidthPt = floatEnvWidth(env, node)
	parts := ctx.ChildNodes(node)
	var caption *paperdoc.Node
	for _, part := range slices.Backward(parts) {
		if part.Type == "float_caption" {
			caption = part
			break
		}
	}
	if caption == nil {
		return uncaptionedFloat(ctx, env, node, parts)
	}
	if len(caption.Children) == 0 {
		markup.LookupFail("index 0 outside of array bounds: 0...0")
	}
	textNode := ctx.Node(caption.Children[0])
	text := markup.Marked(textNode)
	match := floatCaptionHead(caption, textNode, text)
	if match == nil {
		return floatWithoutHead(ctx, env, node, parts, caption, textNode)
	}
	supplement, number, separator := text[match[2]:match[3]], text[match[4]:match[5]], text[match[6]:match[7]]
	kind := floatKind(node)
	// An algorithm float's body paragraphs are its lines (defect 6): joined by forced breaks
	// they stay lines, where the plain join would run them together as one paragraph. The
	// body renders once only: a second render would find every label of its lines claimed.
	wideOptions := floatPlacement(ctx, env, node, parts)
	wide := strings.Contains(wideOptions, "parent")
	savedWide := env.Wide
	env.Wide = wide
	env, releaseNotes := floatReleaseEnv(env, wideOptions)
	// The caption whole, head included: written inside the body only where recorded frame
	// rules stand around it (floatFigure); rendered there once, in place.
	fullCaption := func() string {
		// The rules around an algorithm's caption are drawn by its body.
		env := env
		env.AlgorithmFrame = env.AlgorithmFrame || strings.HasPrefix(strings.ToLower(supplement), "algorithm")
		return scopeCaptionText(ctx, caption, floatCaptionWhole(ctx, env, caption, textNode))
	}
	figure, captionPosition, captionInBody := floatFigure(ctx, env, node, parts, caption, supplement, fullCaption)
	env.Wide = savedWide
	figure = capFloatFigure(ctx, parts, caption, wide, figure, captionInBody)
	bare := strtext.Strip(text[match[1]:]) == "" && len(caption.Children) == 1
	options, captionSeparator := ctx.Figures.Style(kind, supplement, separator, bare)
	series := ctx.Counters.SeriesFor(kind)
	directive := series.Next(number)
	lines := floatDirectives(ctx, kind, directive)
	if directive.Override != nil {
		options += ", numbering: _ => " + strtext.TypstString(*directive.Override)
	} else if !ctx.Scope.TopLevel() {
		// A later float's rule can be hoisted before this block. Bind the current
		// pattern to the figure so its caption and references use its own counter style.
		options += ", numbering: " + series.Numbering(*series.Mode)
	}
	figureOptions, placed := splitPlacement(ctx, node, wideOptions, releaseNotes)
	options += figureOptions
	label := floatLabel(ctx, node, caption, textNode)
	if label != "" {
		ctx.Labels.SetNumber(label, number)
	}
	// A caption's text may stand in the paragraphs after its head's: IEEEtran sets the
	// head ("TABLE I") in one paragraph and the caption in the next, and the text after
	// the head is the rest of the caption, not nothing.
	captionText := ""
	if !captionInBody {
		captionText = floatCaptionText(ctx, env, caption, textNode, strtext.RuneOffset(text, match[1]))
	}
	element := placeFloat(placed, floatElement(ctx, figure, captionText, captionOptions(captionPosition, captionSeparator), captionInBody, kind, options, label, &number))
	if kind == "table" && longFloatBody(ctx, parts) {
		if tallTableStartsPage(ctx, env, parts) {
			lines = append(lines, "#pagebreak(weak: true)")
		}
		element = longTable(element)
	}
	element = finishFloatElement(ctx, caption, element, captionInBody, releaseNotes)
	if algorithmAfterWideFloat(ctx, env, node, supplement) || wideFloatDeferred(ctx, env, node) {
		lines = append(lines, "#pagebreak(weak: true)")
	}
	lines = append(lines, element)
	// The float's other labels (a second \label in the caption) are link targets after it.
	names := slices.Concat(ctx.Labels.Of(node.ID), ctx.Labels.Of(caption.ID), ctx.Labels.Of(textNode.ID))
	if extra := ctx.Labels.AnchorsOf(names, label); extra != "" {
		lines = append(lines, extra)
	}
	return afterBlock(ctx, env, releaseNotes, strings.Join(lines, "\n"))
}

// floatElement: the #figure element: the caption as the figure's own (at its position)
// unless it was written inside the body between frame rules, where the figure carries
// none and its references still print through supplement and numbering.
func floatElement(ctx *core.Ctx, figure, captionText, captionOptions string, captionInBody bool, kind, options, label string, number *string) string {
	if captionInBody {
		return "#figure(\n  " + figure + ",\n  kind: " + kind + options + ",\n)" +
			ctx.LabelSuffix(label, true, number)
	}
	captionArg := "[" + captionText + "]"
	if captionOptions != "" {
		captionArg = "figure.caption(" + captionOptions + ")" + captionArg
	}
	return "#figure(\n  " + figure + ",\n  caption: " + captionArg + ",\n  kind: " + kind + options + ",\n)" +
		ctx.LabelSuffix(label, true, number)
}

// captionOptions are the arguments of a caption that differs from the others of its kind: its place, and what ends its head.
func captionOptions(position, separator string) string {
	if position != "" {
		position = "position: " + position
	}
	return markup.JoinPresent(", ", position, separator)
}

// floatCaptionText: a caption's paragraphs as inline text, its first paragraph after
// skip characters (its printed head, for the figure's own caption). A caption's text may
// stand in the paragraphs after its head's: IEEEtran sets the head ("TABLE I") in one
// paragraph and the caption in the next, and the text after the head is the rest of the
// caption, not nothing.
func floatCaptionText(ctx *core.Ctx, env core.Env, caption, textNode *paperdoc.Node, skip int) string {
	return ctx.Scope.Nested(func() string {
		parts := []string{strtext.Strip(ctx.Renderer().Inline(ctx, textNode.Content, textNode.ID, skip, env))}
		for _, id := range caption.Children[1:] {
			child := ctx.Node(id)
			parts = append(parts, strtext.Strip(ctx.Renderer().Inline(ctx, child.Content, child.ID, 0, env)))
		}
		// The caption opens its content block (caption: [...]): protect its start, unless
		// a printed head ("Figure 1:") already stands there.
		return strtext.ProtectStart(markup.JoinPresent(" ", parts...))
	})
}

// floatCaptionWhole: the caption whole, head included, as written between frame rules:
// its recorded ink is kept, as in the body around it.
func floatCaptionWhole(ctx *core.Ctx, env core.Env, caption, textNode *paperdoc.Node) string {
	env.ColorText = true
	return floatCaptionText(ctx, env, caption, textNode, 0)
}

// captionAbove: the caption comes before the float's first content part (a table's
// \caption before its tabular, papers/0060): its position is above the body. A part
// holding only rules (an algorithm's frame) is no content, and one holding only text decides only
// where the float has nothing else (a stray word before the caption of a table, papers3/0777).
func captionAbove(parts []*paperdoc.Node, captionID string) bool {
	for _, content := range []func(*paperdoc.Node) bool{holdsMoreThanText, holdsText} {
		if first := slices.IndexFunc(parts, func(part *paperdoc.Node) bool { return part.ID != captionID && content(part) }); first >= 0 {
			return slices.ContainsFunc(parts[:first], func(part *paperdoc.Node) bool { return part.ID == captionID })
		}
	}
	return false
}

func holdsMoreThanText(part *paperdoc.Node) bool {
	return part.Type != "float_caption" && (part.Type != "paragraph" || slices.ContainsFunc(part.Content, func(span *paperdoc.Span) bool {
		return span.Type != "rule" && span.Type != "text"
	}))
}

func holdsText(part *paperdoc.Node) bool {
	return part.Type != "paragraph" || slices.ContainsFunc(part.Content, func(span *paperdoc.Span) bool {
		return span.Type == "text" && strtext.Strip(strtext.PtrText(span.Text)) != ""
	})
}

// floatFigure: the figure's body and, for an algorithm with lines, the caption position its
// children's order gives ("" for the default). fullCaption renders the caption whole (its
// printed head included); it is called only when the caption stands between recorded frame
// rules, where it is written inside the body in the order the model records (a ruled float:
// rule, caption, rule, lines, rule) and the figure carries no caption of its own -- its
// references still print through the figure's supplement and numbering.
func floatFigure(ctx *core.Ctx, env core.Env, node *paperdoc.Node, parts []*paperdoc.Node, caption *paperdoc.Node, supplement string, fullCaption func() string) (string, string, bool) {
	if !strings.HasPrefix(strings.ToLower(supplement), "algorithm") {
		if row, ok := captionedRow(ctx, env, node, parts, fullCaption); ok {
			return row, "", true
		}
		if stack, ok := stackedCaptions(ctx, env, node, parts, caption, fullCaption); ok {
			return stack, "", true
		}
		body := floatBodyOf(ctx, env, node, parts, caption.ID)
		if captionAbove(parts, caption.ID) {
			return body, "top", false
		}
		return body, "", false
	}
	if segments := code.AlgorithmSegments(ctx, parts, caption); segments != nil {
		above := code.AlgorithmCaptionAbove(parts, caption.ID)
		beforeCaption := false
		for _, segment := range segments {
			if segment.Caption {
				break
			}
			if segment.Rule != nil {
				beforeCaption = true
			}
		}
		inBody := above && beforeCaption
		figure := code.AlgorithmSegmentsBody(ctx, env, segments, inBody, fullCaption)
		switch {
		case figure == "[]":
			return figure, "", false
		case inBody:
			return figure, "", true
		case above:
			return figure, "top", false
		}
		return figure, "bottom", false
	}
	figure := code.AlgorithmFloatBody(ctx, env, parts, caption.ID)
	switch {
	case figure == "[]":
		return figure, "", false
	case code.AlgorithmCaptionAbove(parts, caption.ID):
		return figure, "top", false
	}
	return figure, "bottom", false
}

func floatKind(node *paperdoc.Node) string {
	if node.Type == "table_float" {
		return "table"
	}
	return "image"
}

// floatBodyOf is floatBody for a float's body: while it is written e.env.TableFloat is the float (when it
// is a table float), so a breakable table under it knows the caption it must leave room for and the
// page span LaTeX gave it (wholeTable, tablefit.go).
func floatBodyOf(ctx *core.Ctx, env core.Env, node *paperdoc.Node, parts []*paperdoc.Node, skipID string) string {
	return floatBodyIn(ctx, env, panels.FactsOf(ctx), node, parts, skipID)
}

// floatBodyIn is floatBodyOf by the given facts, which may set the parts in a cell of the float.
func floatBodyIn(ctx *core.Ctx, env core.Env, facts *panels.Facts, node *paperdoc.Node, parts []*paperdoc.Node, skipID string) string {
	if node != nil && node.Type == "table_float" {
		env.TableFloat = node
	}
	env.FloatDepth++
	// A paragraph a display prints (its drawing, papers3/0817) is no panel of the float.
	parts = slices.DeleteFunc(slices.Clone(parts), func(part *paperdoc.Node) bool { return ctx.Consumed(part.ID) })
	body := ctx.Scope.Nested(func() string {
		outputs := []panels.BoxPart{}
		for index := 0; index < len(parts); {
			written, consumed := floatPart(ctx, env, facts, parts, index, skipID)
			for _, markup := range written {
				part := panels.BoxPart{Markup: markup}
				if consumed == 1 {
					part.Panel = parts[index].Panel
				}
				outputs = append(outputs, part)
			}
			index += consumed
		}
		return strings.Join(panels.Boxed(outputs), "\n")
	})
	if body == "" {
		return "[]"
	}
	if size := displayTextSizePt(ctx, parts, skipID); size > 0 {
		return "[#set text(size: " + strtext.FormatPoints(size) + ")\n" + body + "]"
	}
	return "[" + body + "]"
}

// floatPart writes the float's part at index, and how many parts that took: rows of a table, frames
// around text, a run of panels, or the part alone. The part skipID names (the caption) is written elsewhere.
func floatPart(ctx *core.Ctx, env core.Env, facts *panels.Facts, parts []*paperdoc.Node, index int, skipID string) ([]string, int) {
	if skipID != "" && parts[index].ID == skipID {
		return nil, 1
	}
	if rows, ok := tableRows(ctx, env, parts[index]); ok {
		return []string{rows}, 1
	}
	if framed, consumed, ok := panels.FramedParts(ctx, env, facts, parts, index, skipID); ok {
		return framed, consumed
	}
	if blocks, consumed, ok := panels.MiniPanelBlocks(ctx, env, facts, parts, index, skipID); ok {
		return blocks, consumed
	}
	if rows, consumed, ok := panels.PanelRows(ctx, env, facts, parts, index, skipID); ok {
		grids := make([]string, 0, len(rows))
		for _, row := range rows {
			grids = append(grids, panels.PanelGrid(ctx, env, facts, row))
		}
		return grids, consumed
	}
	if text, ok := flushText(ctx, env, parts[index]); ok {
		return []string{text}, 1
	}
	if output := ctx.Render(parts[index].ID, env); output != "" {
		return []string{output}, 1
	}
	return nil, 1
}

// longFloatBody reports whether a float carries a table that may split
// across pages (tableBreakable): its figure then breaks as a longtable
// breaks, where an unbreakable figure holding a splitting table would pile
// the rows past the bottom margin.
func longFloatBody(ctx *core.Ctx, parts []*paperdoc.Node) bool {
	return floatTable(ctx, parts, typsttables.TableBreakable)
}

// tallTablePt is the model height past which a table is, as LaTeX sets it, a
// float of its own page (about 60% of a text page): it starts a Typst page
// too, rather than opening as one orphan row at a page foot.
const tallTablePt = 390.0

// tallFloatBody reports whether a float carries a table taller than tallTablePt.
func tallFloatBody(ctx *core.Ctx, parts []*paperdoc.Node) bool {
	return floatTable(ctx, parts, func(grid *paperdoc.Grid) bool {
		total := typsttables.TableModelHeight(grid)
		return total > tallTablePt
	})
}

// floatTable reports whether test holds for a grid of the float's parts, or
// of their children (a table set inside a cell block or a centered block).
func floatTable(ctx *core.Ctx, parts []*paperdoc.Node, test func(*paperdoc.Grid) bool) bool {
	for _, part := range parts {
		for _, span := range part.Content {
			if span != nil && span.Grid != nil && test(span.Grid) {
				return true
			}
		}
		for _, childID := range part.Children {
			child := ctx.Node(childID)
			if child == nil {
				continue
			}
			for _, span := range child.Content {
				if span != nil && span.Grid != nil && test(span.Grid) {
					return true
				}
			}
		}
	}
	return false
}

// floatWithoutHead renders a float whose caption has no recognized head: its one-paragraph
// caption is unnumbered, and a multi-paragraph one is rendered with the caption scoped apart at
// its recorded size.
func floatWithoutHead(ctx *core.Ctx, env core.Env, node *paperdoc.Node, parts []*paperdoc.Node, caption, textNode *paperdoc.Node) string {
	if len(caption.Children) == 1 {
		return unnumberedCaptionFloat(ctx, env, node, parts, caption, textNode)
	}
	if captionSizePt(ctx, caption) == 0 {
		return ctx.Renderer().RenderNodes(ctx, node.Children, env)
	}
	// The children around the caption render as whole runs (one slice each), so the renderer's
	// cross-node passes (tabbing merges, slide pages) see the same neighbours as without the size.
	outputs := []string{}
	run := []string{}
	flush := func() {
		if len(run) == 0 {
			return
		}
		if out := ctx.Renderer().RenderNodes(ctx, run, env); out != "" {
			outputs = append(outputs, out)
		}
		run = nil
	}
	for _, id := range node.Children {
		if id != caption.ID {
			run = append(run, id)
			continue
		}
		flush()
		if out := ctx.Renderer().RenderNodes(ctx, caption.Children, env); out != "" {
			outputs = append(outputs, scopeCaptionText(ctx, caption, out))
		}
	}
	flush()
	return strings.Join(outputs, "\n\n")
}

// unnumberedCaptionFloat is a float whose caption prints no number (Beamer's "Figure: text"): LaTeX
// still prints a figure, so it is one, numbered by none, and the caption keeps the text it printed.
func unnumberedCaptionFloat(ctx *core.Ctx, env core.Env, node *paperdoc.Node, parts []*paperdoc.Node, caption, textNode *paperdoc.Node) string {
	kind := floatKind(node)
	wideOptions := floatPlacement(ctx, env, node, parts)
	env, releaseNotes := floatReleaseEnv(env, wideOptions)
	figureOptions, placed := splitPlacement(ctx, node, wideOptions, releaseNotes)
	figure := floatBodyOf(ctx, env, node, parts, caption.ID)
	figure = capFloatBodyHeight(ctx, parts, caption, strings.Contains(wideOptions, "parent"), figure)
	label := ctx.Labels.Own(node.ID)
	for _, owner := range []*paperdoc.Node{caption, textNode} {
		if names := ctx.Labels.Of(owner.ID); label == "" && len(names) > 0 {
			label = names[0]
		}
	}
	captionText := ctx.Scope.Nested(func() string {
		parts := []string{strtext.Strip(ctx.Renderer().Inline(ctx, textNode.Content, textNode.ID, 0, env))}
		for _, id := range caption.Children[1:] {
			child := ctx.Node(id)
			parts = append(parts, strtext.Strip(ctx.Renderer().Inline(ctx, child.Content, child.ID, 0, env)))
		}
		return markup.JoinPresent(" ", parts...)
	})
	suffix := ctx.LabelSuffix(label, false, nil)
	names := slices.Concat(ctx.Labels.Of(node.ID), ctx.Labels.Of(caption.ID), ctx.Labels.Of(textNode.ID))
	if extra := ctx.Labels.AnchorsOf(names, label); extra != "" {
		suffix += "\n" + extra
	}
	captionArg := "[" + captionText + "]"
	if captionAbove(parts, caption.ID) {
		captionArg = "figure.caption(position: top)" + captionArg
	}
	out := placeFloat(placed, "#figure(\n  "+figure+",\n  caption: "+captionArg+",\n  kind: "+kind+figureOptions+", numbering: none,\n)"+suffix)
	if kind == "table" && longFloatBody(ctx, parts) {
		out = longTable(out)
	}
	out = scopeCaptionSize(ctx, caption, out)
	if releaseNotes {
		out += typstinline.FloatNotesRelease
	}
	return afterBlock(ctx, env, releaseNotes, out)
}

// captionTextSize is a float caption's recorded text size in points: the size carrying the
// most of its text, 0 when no span records one.
func captionTextSize(ctx *core.Ctx, caption *paperdoc.Node) float64 {
	if caption == nil {
		return 0
	}
	counts := map[int64]int64{}
	var visit func(node *paperdoc.Node)
	visit = func(node *paperdoc.Node) {
		if node == nil {
			return
		}
		pagesetup.AddSpanSizes(counts, markup.FlattenSpans(node.Content))
		for _, id := range node.Children {
			visit(ctx.Node(id))
		}
	}
	visit(caption)
	if best := pagesetup.ModalSizeSP(counts); best > 0 {
		return strtext.RubyRound(geometry.SPToBP(float64(best)))
	}
	return 0
}

// captionSizePt is the caption's recorded text size when it differs from the body size, as the
// model rounds both to points; 0 when the caption records no size or records the body size.
func captionSizePt(ctx *core.Ctx, caption *paperdoc.Node) float64 {
	size := captionTextSize(ctx, caption)
	if size <= 0 {
		return 0
	}
	base := ctx.Page.TextSize
	if base <= 0 {
		base = pagesetup.DefaultTextSizePt
	}
	if size == base {
		return 0
	}
	return size
}

// scopeCaptionSize sets the caption (supplement, number and text) at the caption's recorded
// size, as LaTeX sets it. Typst's caption otherwise inherits the body size, so a caption
// recorded smaller (IEEEtran's 8pt caption at 10pt body) runs longer and its float runs off
// the page bottom. Unchanged when the recorded size is the body size.
func scopeCaptionSize(ctx *core.Ctx, caption *paperdoc.Node, body string) string {
	return scopeCaption(ctx, caption, "#show figure.caption: set text(size: ", body)
}

// scopeCaptionText sets caption text written in the set-wide scope itself (a caption placed in
// the float body, not a figure.caption) at the caption's recorded size.
func scopeCaptionText(ctx *core.Ctx, caption *paperdoc.Node, body string) string {
	return scopeCaption(ctx, caption, "#set text(size: ", body)
}

func scopeCaption(ctx *core.Ctx, caption *paperdoc.Node, rule, body string) string {
	size := captionSizePt(ctx, caption)
	if size == 0 {
		return body
	}
	return "#[\n" + rule + strtext.FormatPoints(size) + ")\n" + body + "]"
}

func uncaptionedFloat(ctx *core.Ctx, env core.Env, node *paperdoc.Node, parts []*paperdoc.Node) string {
	kind := floatKind(node)
	wideOptions := floatPlacement(ctx, env, node, parts)
	env, releaseNotes := floatReleaseEnv(env, wideOptions)
	figureOptions, placed := splitPlacement(ctx, node, wideOptions, releaseNotes)
	figure := floatBodyOf(ctx, env, node, parts, "")
	figure = capFloatBodyHeight(ctx, parts, nil, strings.Contains(wideOptions, "parent"), figure)
	label := ctx.Labels.Own(node.ID)
	suffix := ctx.LabelSuffix(label, false, nil)
	if extra := ctx.Labels.AnchorsOf(ctx.Labels.Of(node.ID), label); extra != "" {
		suffix += "\n" + extra
	}
	out := placeFloat(placed, "#figure(\n  "+figure+",\n  kind: "+kind+figureOptions+", numbering: none,\n)"+suffix)
	if kind == "table" && longFloatBody(ctx, parts) {
		out = longTable(out)
	}
	if releaseNotes {
		out += typstinline.FloatNotesRelease
	}
	return afterBlock(ctx, env, releaseNotes, out)
}

// bareCaptionHead: a caption head with no separator after it, in captionHead's match layout
// with an empty separator: the caption's whole text, or its first span set in bold with text
// going on after a space ("Fig. 9" then the caption: Springer's and Elsevier's styles).
func bareCaptionHead(textNode *paperdoc.Node, text string) []int {
	// A caption that is its head alone (an empty \caption{}: "Figure 2", papers4/1108).
	if whole := markup.BoldHead.FindStringSubmatchIndex(text); whole != nil {
		return []int{0, len(text), whole[2], whole[3], whole[4], whole[5], whole[5], whole[5]}
	}
	spans := textNode.Content
	if len(spans) < 2 || spans[0].Type != "text" || spans[0].Style == nil || !strings.HasPrefix(strtext.PtrText(spans[0].Style.Series), "b") {
		return nil
	}
	head := markup.ReqStr(spans[0].Text, "text")
	match := markup.BoldHead.FindStringSubmatchIndex(head)
	if match == nil || !strings.HasPrefix(text, head) {
		return nil
	}
	rest := text[len(head):]
	trimmed := strings.TrimLeft(rest, " \t\n\v\f\r")
	spaced := len(trimmed) < len(rest) || strings.TrimRight(head, " \t\n\v\f\r") != head
	if trimmed == "" || !spaced {
		return nil
	}
	end := len(text) - len(trimmed)
	return []int{0, end, match[2], match[3], match[4], match[5], match[5], match[5]}
}

func floatDirectives(ctx *core.Ctx, kind string, directive numbering.SeriesDirective) []string {
	lines := []string{}
	if directive.Mode != nil {
		lines = append(lines, ctx.Scope.Scoped("#show figure.where(kind: "+kind+"): set figure(numbering: "+
			ctx.Counters.SeriesFor(kind).Numbering(*directive.Mode)+")"))
		counter := "counter(figure.where(kind: " + kind + "))"
		if directive.Mode.Kind == "sectioned" {
			lines = append(lines, ctx.Counters.ResetBySection(counter))
		} else if keep := ctx.Counters.KeepOverSections(counter); keep != "" {
			lines = append(lines, keep)
		}
	}
	if directive.Update != nil {
		lines = append(lines, "#counter(figure.where(kind: "+kind+")).update("+directive.Update.String()+")")
	}
	return lines
}

// tallTableStartsPage reports a tall table at the top level, before which the page ends: a pagebreak is an error inside
// a container, and nested floats stay in flow.
func tallTableStartsPage(ctx *core.Ctx, env core.Env, parts []*paperdoc.Node) bool {
	topLevel := ctx.Scope.TopLevel() && env.TableDepth == 0 && env.TheoremDepth == 0 && env.NoteDepth == 0
	return topLevel && tallFloatBody(ctx, parts)
}

// longTable is the figure of a long table under the rule that lets it break across pages. The rule holds for this figure
// alone: a short table after it kept its caption at the foot of a page and stood on the next (papers6/1281 Table 2).
func longTable(element string) string {
	return "#[\n" + panels.LongTableShow + "\n" + element + "]"
}

// WideByCaption reports whether the float's caption runs wider than a column (pagesetup.WideByCaption).
func WideByCaption(ctx *core.Ctx, node *paperdoc.Node) bool {
	page := ctx.Page
	return page.WideByCaption(ctx.Doc.Nodes, node)
}

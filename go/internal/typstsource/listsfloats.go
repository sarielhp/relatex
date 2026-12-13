package typstsource

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/geometry"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/rubynum"
)

type itemLabelForm struct {
	open, close string
	kind        numeralKind
	value       value
	// text is the component as printed ("i", "ii", "3"): "i" alone reads as roman 1
	// or the ninth letter, which the run's other labels settle.
	text string
}

type renderedItem struct {
	body       string
	label      *itemLabelForm
	labelText  string
	mathBullet bool
	// mathLabel: the item opens with a math label of its own ($(i=1)$ …): the label
	// stays in the body, only the list's bullet goes.
	mathLabel bool
}

func (e *exporter) list(node *paperdoc.Node) string {
	ordered := node.Type == "ordered_list"
	items := []renderedItem{}
	e.nestedList(func() []string {
		for _, item := range e.nodesOf(node) {
			body, label, labelText, mathBullet, mathLabel := e.listItem(item, ordered, node.Type == "unordered_list")
			items = append(items, renderedItem{body, label, labelText, mathBullet, mathLabel})
		}
		return nil
	})
	if node.Type == "description_list" {
		// A description item prints its own (bold) term and no bullet.
		return "#list(marker: none, " + itemBodies(items) + ")"
	}
	if !ordered {
		return bulletList(items)
	}
	// The kind comes from the run, not the first label alone: "i" alone reads as the
	// ninth letter, where "(i), (ii), (iii)" is roman (papers/0198).
	if pattern, start, ok := explicitEnum(items); ok {
		return "#enum(numbering: " + pattern + ", start: " + start + ", " + itemBodies(items) + ")"
	}
	pattern, start := `"1."`, "1"
	if len(items) > 0 && items[0].label != nil {
		first := items[0].label
		pattern = typstString(first.open + patterns[first.kind] + first.close)
		start = first.value.String()
	}
	return "#enum(numbering: " + pattern + ", start: " + start + ", " + itemBodies(items) + ")"
}

func itemBodies(items []renderedItem) string {
	bodies := make([]string, len(items))
	for index, item := range items {
		bodies[index] = "[" + item.body + "]"
	}
	return strings.Join(bodies, ", ")
}

// bulletList: an unordered list. An item with an explicit label of its own (\item[(i)])
// prints that label, not the list's marker: a run of them in one form is an enum
// numbering so, kept as text where they are not (papers/0089). An item whose marker the
// model prints as a formula ($•$ …) keeps that marker as a formula: as the list's marker
// where every item's is one, in its body where they are mixed — never the list's text
// bullet beside it.
func bulletList(items []renderedItem) string {
	if pattern, start, ok := explicitEnum(items); ok {
		return "#enum(numbering: " + pattern + ", start: " + start + ", " + itemBodies(items) + ")"
	}
	// Some items carry a label of their own (a printed "(i)" or a math "$(i=1)$"): they
	// print it instead of a bullet, and a plain item in the same list keeps its bullet.
	if slices.ContainsFunc(items, func(item renderedItem) bool { return item.labelText != "" || item.mathLabel }) {
		bodies := make([]string, len(items))
		for index, item := range items {
			switch {
			case item.labelText != "":
				bodies[index] = "[" + joinPresent(" ", escape(item.labelText), item.body) + "]"
			case item.mathLabel:
				bodies[index] = "[" + item.body + "]"
			case item.mathBullet:
				bodies[index] = "[" + joinPresent(" ", "$bullet$", item.body) + "]"
			default:
				bodies[index] = "[" + joinPresent(" ", "•", item.body) + "]"
			}
		}
		return "#list(marker: none, " + strings.Join(bodies, ", ") + ")"
	}
	if slices.ContainsFunc(items, func(item renderedItem) bool { return item.mathBullet }) {
		return mathBulletList(items)
	}
	return "#list(" + itemBodies(items) + ")"
}

func mathBulletList(items []renderedItem) string {
	if !slices.ContainsFunc(items, func(item renderedItem) bool { return !item.mathBullet }) {
		return "#list(marker: $bullet$, " + itemBodies(items) + ")"
	}
	bodies := make([]string, len(items))
	for index, item := range items {
		bodies[index] = "[" + item.body + "]"
		if item.body != "" && item.mathBullet {
			bodies[index] = "[$bullet$ " + item.body + "]"
		} else if item.body != "" {
			bodies[index] = "[• " + item.body + "]"
		}
	}
	return "#list(marker: none, " + strings.Join(bodies, ", ") + ")"
}

// explicitEnum: the numbering pattern and start for items whose explicit labels are one
// consecutive run in one form ("(i)", "(ii)", …), false for any other set. The kind is
// read from the run: "(i), (ii)" is roman where "(i), (j)" is the alphabet, though "i"
// alone parses as either.
func explicitEnum(items []renderedItem) (string, string, bool) {
	if len(items) == 0 {
		return "", "", false
	}
	first := items[0].label
	if first == nil {
		return "", "", false
	}
	texts := make([]string, len(items))
	for index, item := range items {
		label := item.label
		if label == nil || label.open != first.open || label.close != first.close || label.text == "" {
			return "", "", false
		}
		texts[index] = label.text
	}
	consecutive := func(values []int64) bool {
		for index, number := range values {
			if number != values[0]+int64(index) {
				return false
			}
		}
		return true
	}
	isUpper := texts[0] == strings.ToUpper(texts[0])
	romanKind := lowerRoman
	alphaKind := lowerAlpha
	if isUpper {
		romanKind, alphaKind = roman, upper
	}
	candidates := []struct {
		kind   numeralKind
		values func(string) (int64, bool)
	}{
		{arabic, arabicEnumValue},
		{romanKind, func(text string) (int64, bool) { return romanEnumValue(text, isUpper) }},
		{alphaKind, func(text string) (int64, bool) { return alphaEnumValue(text, isUpper) }},
	}
	for _, candidate := range candidates {
		values, ok := enumValues(texts, candidate.values)
		if ok && consecutive(values) {
			return typstString(first.open + patterns[candidate.kind] + first.close), strconv.FormatInt(values[0], 10), true
		}
	}
	return "", "", false
}

func enumValues(texts []string, value func(string) (int64, bool)) ([]int64, bool) {
	values := make([]int64, len(texts))
	for index, text := range texts {
		number, ok := value(text)
		if !ok {
			return nil, false
		}
		values[index] = number
	}
	return values, true
}

func arabicEnumValue(text string) (int64, bool) {
	found, ok := parseComponent(text)
	if !ok || found.kind != arabic {
		return 0, false
	}
	return found.value.number.Int64(), true
}

func romanEnumValue(text string, isUpper bool) (int64, bool) {
	rest := strings.ToUpper(text)
	if isUpper != (text == rest) || !romanPattern.MatchString(rest) {
		return 0, false
	}
	if found := romanValue(rest); found.valid {
		return found.number.Int64(), true
	}
	return 0, false
}

func alphaEnumValue(text string, isUpper bool) (int64, bool) {
	if len(text) != 1 {
		return 0, false
	}
	char := text[0]
	switch {
	case char >= 'A' && char <= 'Z':
		return int64(char - 'A' + 1), isUpper
	case char >= 'a' && char <= 'z':
		return int64(char - 'a' + 1), !isUpper
	}
	return 0, false
}

// explicitListLabel: a label form an unordered item can carry of its own: parenthesised,
// closed by ")" or by "." after a number. A bare letter or roman word ("A test …", "I
// think …") opening an item is its text, not a label.
func explicitListLabel(form *itemLabelForm) bool {
	if form.open == "(" && form.close == ")" {
		return true
	}
	if form.close == ")" {
		return true
	}
	return form.close == "." && (form.kind == arabic || form.kind == roman || form.kind == lowerRoman)
}

// mathBulletSkip: the marked offset just past an item's first span when that span is a
// formula printing the list's own marker ($•$ Oracle…): the marker the list prints, so
// the span is not printed again beside it (papers5/1289). False for any other first span.
func (e *exporter) mathBulletSkip(first *paperdoc.Node, base int) (int, bool) {
	offset := base
	for _, span := range dropText(first.Content, base) {
		if span.Type == "text" && strip(ptrText(span.Text)) == "" {
			offset += size(ptrText(span.Text))
			continue
		}
		if span.Type != "math" || !isBulletText(strip(e.mathText(span))) {
			return 0, false
		}
		return offset + 1, true
	}
	return 0, false
}

func isBulletText(text string) bool {
	switch text {
	case "•", "·", "∙", "◦", "▪", "–", "-", "*", "∗":
		return true
	}
	return false
}

// listItem: the item's content without its printed label, and that label's form. An
// unordered item may carry an explicit label of its own (explicitListLabel) or print the
// list's marker as a formula span: either is the item's label, not its text. A math
// label ($(i=1)$ …) stays in the body: it is the item's label, so no bullet prints.
func (e *exporter) listItem(item *paperdoc.Node, ordered, explicit bool) (string, *itemLabelForm, string, bool, bool) {
	parts := e.nodesOf(item)
	if len(parts) == 0 || parts[0].Type != "paragraph" {
		return e.children(item), nil, "", false, false
	}
	first, rest := parts[0], parts[1:]
	text := marked(first)
	// A theorem's head opening this item is not part of the item's own text.
	base := e.headSkips[first.ID]
	if base > 0 {
		text = string([]rune(text)[base:])
	}
	displayFollows := len(rest) > 0 && rest[0].Type == "display_math"
	match, label, labelText := itemLabelMatch(text, ordered, explicit, displayFollows)
	skip := base
	mathBullet := false
	mathLabel := false
	if match != nil && (label != nil || !ordered) {
		skip += runeOffset(text, match[1])
	} else if !ordered {
		if bulletSkip, ok := e.mathBulletSkip(first, base); ok {
			skip, mathBullet = bulletSkip, true
		} else if explicit && labelText == "" && e.mathLabel(first, base) {
			mathLabel = true
		}
	}
	// The item's text opens its content block in #list/#enum (and after a printed bullet in
	// a markerless list): protect it before any anchors, which would put it mid-line.
	lead := joinPresent(" ", e.anchors(item), e.anchors(first), protectStart(strip(e.inline(first.Content, first.ID, skip))))
	outputs := []string{lead}
	for _, child := range rest {
		outputs = append(outputs, e.renderNode(child.ID))
	}
	return joinPresent("\n\n", outputs...), label, labelText, mathBullet, mathLabel
}

// itemLabelMatch: an item text's label match: an ordered item's numbered label, or an
// unordered item's explicit label of its own (labelText the label as printed).
func itemLabelMatch(text string, ordered, explicit, displayFollows bool) ([]int, *itemLabelForm, string) {
	pattern := bullet
	if ordered {
		pattern = itemLabel
	}
	match := pattern.FindStringSubmatchIndex(text)
	if match == nil && !ordered && explicit && displayFollows {
		// An item opening with a display prints its marker as a paragraph of its own
		// (papers2/0441: "•" then the display): no following space or text in that
		// paragraph for the bullet pattern to take, so the marker would print again
		// beside the list's own. The paragraph alone is still the item's marker.
		// Only an unordered item whose next block is that display takes this branch:
		// a lone "-" paragraph with no display after it is the item's text.
		match = bulletAlone.FindStringIndex(text)
	}
	var label *itemLabelForm
	if ordered && match != nil {
		label = labelForm(text, match)
	}
	labelText := ""
	if !ordered && match == nil && explicit {
		if found := itemLabel.FindStringSubmatchIndex(text); found != nil {
			if form := labelForm(text, found); form != nil && explicitListLabel(form) {
				match, label = found, form
				labelText = strip(text[found[0]:found[1]])
			}
		} else if found := alnumLabel.FindStringIndex(text); found != nil {
			match = []int{found[0], found[1]}
			labelText = strip(text[found[0]:found[1]])
		}
	}
	return match, label, labelText
}

// mathLabel: the item opens with a math label of its own: a parenthesised short formula
// ($(i=1)$ …) or parentheses in text around one (($(i=3)$ …), read in the characters the
// item prints, with body text after it. A body opening with a longer parenthesised
// formula ("$(x+y)$ is …") is its text, not a label.
func (e *exporter) mathLabel(first *paperdoc.Node, base int) bool {
	significant := []*paperdoc.Span{}
	for _, span := range dropText(first.Content, base) {
		if span.Type == "text" && strip(ptrText(span.Text)) == "" {
			continue
		}
		significant = append(significant, span)
	}
	if len(significant) == 0 {
		return false
	}
	shown := significant[:min(3, len(significant))]
	if !slices.ContainsFunc(shown, func(span *paperdoc.Span) bool { return span.Type == "math" }) {
		return false
	}
	combined := e.textWithMath(shown)
	match := mathLabelPattern.FindStringSubmatch(combined)
	if match == nil {
		return false
	}
	if strip(combined[len(match[0]):]) == "" && len(significant) <= len(shown) {
		return false
	}
	return isMathLabelInner(match[1])
}

var mathLabelPattern = regexp.MustCompile(`\A\(([^()]*)\)[ \t]`)

// bulletAlone: an unordered item's first paragraph holding the list's marker and
// nothing else: the marker of an item that opens with a display (papers2/0441).
// The class is isBulletText's set, ∗ included.
var bulletAlone = regexp.MustCompile(`\A[ \t\n\v\f\r]*[•·∙◦▪–\-*∗][ \t\n\v\f\r]*\z`)

// isMathLabelInner: a label's inside as printed: one letter or digit, a roman or arabic
// numeral, or a short equation ("i=1").
func isMathLabelInner(inner string) bool {
	inner = strings.ReplaceAll(inner, " ", "")
	if inner == "" || len([]rune(inner)) > 12 {
		return false
	}
	if left, right, found := strings.Cut(inner, "="); found {
		side := func(value string) bool {
			if value == "" {
				return false
			}
			for _, char := range value {
				if char != '_' && !isDigit(char) && !(char >= 'a' && char <= 'z') && !(char >= 'A' && char <= 'Z') && !letterOrNumber(char) {
					return false
				}
			}
			return true
		}
		return side(left) && side(right)
	}
	if len([]rune(inner)) == 1 {
		return true
	}
	if _, ok := parseComponent(inner); ok {
		return true
	}
	return false
}

func labelForm(text string, match []int) *itemLabelForm {
	found, ok := parseComponent(text[match[4]:match[5]])
	if !ok {
		return nil
	}
	form := &itemLabelForm{open: text[match[2]:match[3]], kind: found.kind, value: found.value, text: text[match[4]:match[5]]}
	if match[6] >= 0 {
		form.close = text[match[6]:match[7]]
	}
	return form
}

// ---- floats and tables ----

// wideFloatOptions: in a two-column setup, a float whose widest recorded element (an
// image's or a grid's width_sp) is wider than a column is a wide float (figure*/table*):
// it spans both columns at the top of its page, as LaTeX set it. "" in a one-column
// setup or for a column-wide float, which stays in the flow where it was written.
func (e *exporter) wideFloatOptions(node *paperdoc.Node) string {
	if e.page.columns <= 1 {
		return ""
	}
	column := e.page.columnWidthPt()
	widest, stack, images := e.floatImageStats(node, column)
	// Images that, stacked at the column width, fill the text height cannot be a column float: LaTeX set
	// them in rows across the page (papers2/0349's six panels stacked past the page bottom).
	if widest > column*1.25 || (images >= 2 && stack > 0.6*(e.page.height-e.page.top-e.page.bottom)) || e.wideByCaption(node) {
		return ", placement: top, scope: \"parent\""
	}
	// A column float that fills a good part of the column floats to where it fits, as LaTeX floated it: an
	// unbreakable block set in the flow past the column's remaining height ran off the page (papers2/0349 Fig. 4).
	if images >= 1 && stack > 0.4*(e.page.height-e.page.top-e.page.bottom) {
		return ", placement: auto"
	}
	return ""
}

// parentFloated reports whether a float that spans the columns (wideFloatOptions: it is set
// with placement: top, scope: "parent") is near the table being set, within a page's worth of
// recorded float height (parentNeighbours): across a breakable table, Typst 0.15.1's PDF tag builder fails ("parent group",
// papers5/1210), so such a table is set whole instead (tablefit.go). The scope is the tables
// among the floats around it, not the whole document: one wide float flooded with a breakable
// table far from it must not take every table of the paper with it (its recorded page data
// cannot say where Typst sets the table, so distance is counted in the floats between them).
// A table outside any float is scoped the same way from its own block: a wide float a page's
// worth of recorded float heights away is no neighbour and it breaks as LaTeX broke it.
func (e *exporter) parentFloated() bool {
	in := ""
	if e.tableFloat != nil {
		in = e.tableFloat.ID
	}
	return e.parentFloatedIn(in, "")
}

// parentFloatedIn: parentFloated for a table in a float whose body is being written, in, or at
// the top level for a table in the block anchor. An anchorless top-level table is never
// parent-floated.
func (e *exporter) parentFloatedIn(in, anchor string) bool {
	key := in + "\x00" + anchor
	if e.parentFloat != nil && e.parentFloatIn == key {
		return *e.parentFloat
	}
	found := e.parentFloatedAt(in, anchor)
	e.parentFloat, e.parentFloatIn = &found, key
	return found
}

// parentFloatedAt: parentFloatedIn uncached.
func (e *exporter) parentFloatedAt(in, anchor string) bool {
	return len(e.parentNeighbours(in, anchor)) > 0
}

// floatItem is one float of the body in reading order: its id, whether it is set across the
// columns, and whether a table could stand inside it.
type floatItem struct {
	block  string
	parent bool
	table  bool
}

// floatOrder: the body's floats in reading order, and the one whose body is being written (nil
// at the top level, where a table of its own is no float's body). A breakable table is set whole
// for a parent float near the float it stands in: only a table inside a float is written like
// this (wholeTable), a top-level one has no page-break tag to tag. A float's ids missing from the
// node map (a hand-built page) carry no body, so they cannot hold a table.
func (e *exporter) floatOrder() ([]floatItem, *floatItem) {
	items := []floatItem{}
	e.walk(e.document.Root, func(node *paperdoc.Node) {
		if node.Type != "figure_float" && node.Type != "table_float" {
			return
		}
		// A table can stand in a figure's body (a float wrapping a tabular); the tag failure
		// is the parent float's, so any parent float beside the table counts as the near
		// neighbour, holding a grid or only images (papers5/1210). The table flag records
		// whether the float itself holds a table (holdsTable), for its own-float case.
		table := node.Type == "table_float" || e.holdsTable(node)
		items = append(items, floatItem{block: node.ID, parent: strings.Contains(e.wideFloatOptions(node), "parent"), table: table})
	})
	if e.tableFloat == nil || e.tableFloat.ID == "" {
		return items, nil
	}
	for at := range items {
		if items[at].block == e.tableFloat.ID {
			return items, &items[at]
		}
	}
	return items, nil
}

// present: every id is in the node map (else nodesOf's lookup would fail on a hand-built page).
func (e *exporter) present(ids []string) bool {
	for _, id := range ids {
		if e.nodes[id] == nil {
			return false
		}
	}
	return true
}

// holdsTable: a float's body holds a table (a figure wrapping a tabular, as papers5/1210's wide
// float does): some span at or under the float carries a grid. A float holding only images or
// text does not hold a table, however well its ids are known.
func (e *exporter) holdsTable(node *paperdoc.Node) bool {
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
			if found := e.nodes[child]; found != nil {
				stack = append(stack, found)
			}
		}
	}
	return false
}

// stack to at the column width, and how many images have a height.
func (e *exporter) floatImageStats(node *paperdoc.Node, column float64) (float64, float64, int) {
	widest, stack, images := 0.0, 0.0, 0
	var walk func(id string, depth int)
	walk = func(id string, depth int) {
		child := e.nodes[id]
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
					stack += geometry.SPToBP(float64(*span.HeightSP)) * min(1, column/width)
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

func (e *exporter) float(node *paperdoc.Node) string {
	parts := e.nodesOf(node)
	var caption *paperdoc.Node
	for _, part := range slices.Backward(parts) {
		if part.Type == "float_caption" {
			caption = part
			break
		}
	}
	if caption == nil {
		return e.uncaptionedFloat(node, parts)
	}
	if len(caption.Children) == 0 {
		lookupFail("index 0 outside of array bounds: 0...0")
	}
	textNode := e.node(caption.Children[0])
	text := marked(textNode)
	match := floatCaptionHead(caption, textNode, text)
	if match == nil {
		if len(caption.Children) == 1 {
			return e.unnumberedCaptionFloat(node, parts, caption, textNode)
		}
		return e.children(node)
	}
	supplement, number, separator := text[match[2]:match[3]], text[match[4]:match[5]], text[match[6]:match[7]]
	kind := e.floatKind(node)
	// An algorithm float's body paragraphs are its lines (defect 6): joined by forced breaks
	// they stay lines, where the plain join would run them together as one paragraph. The
	// body renders once only: a second render would find every label of its lines claimed.
	savedWide := e.wideNow
	e.wideNow = strings.Contains(e.wideFloatOptions(node), "parent")
	// The caption whole, head included: written inside the body only where recorded frame
	// rules stand around it (floatFigure); rendered there once, in place.
	fullCaption := func() string { return e.floatCaptionWhole(caption, textNode) }
	figure, captionPosition, captionInBody := e.floatFigure(node, parts, caption, supplement, fullCaption)
	e.wideNow = savedWide
	options := e.floatStyle(kind, supplement, separator)
	series := e.seriesFor(kind)
	directive := series.next(number)
	lines := e.floatDirectives(kind, directive)
	if directive.override != nil {
		options += ", numbering: _ => " + typstString(*directive.override)
	} else if e.scopeDepth > 0 {
		// A later float's rule can be hoisted before this block. Bind the current
		// pattern to the figure so its caption and references use its own counter style.
		options += ", numbering: " + series.numbering(*series.mode)
	}
	options += e.wideFloatOptions(node)
	label := e.ownLabel(node)
	for _, owner := range []*paperdoc.Node{caption, textNode} {
		if names := e.labelsByTarget[owner.ID]; label == "" && len(names) > 0 {
			label = names[0]
		}
	}
	if label != "" {
		e.labelNumbers[label] = number
	}
	// A caption's text may stand in the paragraphs after its head's: IEEEtran sets the
	// head ("TABLE I") in one paragraph and the caption in the next, and the text after
	// the head is the rest of the caption, not nothing.
	captionText := ""
	if !captionInBody {
		captionText = e.floatCaptionText(caption, textNode, runeOffset(text, match[1]))
	}
	if kind == "table" && e.longFloatBody(parts) {
		lines = append(lines, e.longTableDirectives(parts)...)
	}
	lines = append(lines, e.floatElement(figure, captionText, captionPosition, captionInBody, kind, options, label, &number))
	// The float's other labels (a second \label in the caption) are link targets after it.
	names := slices.Concat(e.labelsByTarget[node.ID], e.labelsByTarget[caption.ID], e.labelsByTarget[textNode.ID])
	if extra := e.anchorsOf(names, label); extra != "" {
		lines = append(lines, extra)
	}
	return strings.Join(lines, "\n")
}

// floatElement: the #figure element: the caption as the figure's own (at its position)
// unless it was written inside the body between frame rules, where the figure carries
// none and its references still print through supplement and numbering.
func (e *exporter) floatElement(figure, captionText, captionPosition string, captionInBody bool, kind, options, label string, number *string) string {
	if captionInBody {
		return "#figure(\n  " + figure + ",\n  kind: " + kind + options + ",\n)" +
			e.labelSuffix(label, true, number)
	}
	captionArg := "[" + captionText + "]"
	if captionPosition != "" {
		captionArg = "figure.caption(position: " + captionPosition + ")" + captionArg
	}
	return "#figure(\n  " + figure + ",\n  caption: " + captionArg + ",\n  kind: " + kind + options + ",\n)" +
		e.labelSuffix(label, true, number)
}

// floatCaptionText: a caption's paragraphs as inline text, its first paragraph after
// skip characters (its printed head, for the figure's own caption). A caption's text may
// stand in the paragraphs after its head's: IEEEtran sets the head ("TABLE I") in one
// paragraph and the caption in the next, and the text after the head is the rest of the
// caption, not nothing.
func (e *exporter) floatCaptionText(caption, textNode *paperdoc.Node, skip int) string {
	return e.nested(func() string {
		parts := []string{strip(e.inline(textNode.Content, textNode.ID, skip))}
		for _, id := range caption.Children[1:] {
			child := e.node(id)
			parts = append(parts, strip(e.inline(child.Content, child.ID, 0)))
		}
		// The caption opens its content block (caption: [...]): protect its start, unless
		// a printed head ("Figure 1:") already stands there.
		return protectStart(joinPresent(" ", parts...))
	})
}

// floatCaptionWhole: the caption whole, head included, as written between frame rules:
// its recorded ink is kept, as in the body around it.
func (e *exporter) floatCaptionWhole(caption, textNode *paperdoc.Node) string {
	previous := e.colorText
	e.colorText = true
	defer func() { e.colorText = previous }()
	return e.floatCaptionText(caption, textNode, 0)
}

// captionAbove: the caption comes before the float's first content part (a table's
// \caption before its tabular, papers/0060): its position is above the body. A part
// holding only rules (an algorithm's frame) is no content.
func captionAbove(parts []*paperdoc.Node, captionID string) bool {
	seenCaption := false
	for _, part := range parts {
		if part.ID == captionID {
			seenCaption = true
			continue
		}
		if part.Type != "paragraph" {
			return seenCaption
		}
		if slices.ContainsFunc(part.Content, func(span *paperdoc.Span) bool {
			return span.Type != "rule" && (span.Type != "text" || strip(ptrText(span.Text)) != "")
		}) {
			return seenCaption
		}
	}
	return false
}

// floatFigure: the figure's body and, for an algorithm with lines, the caption position its
// children's order gives ("" for the default). fullCaption renders the caption whole (its
// printed head included); it is called only when the caption stands between recorded frame
// rules, where it is written inside the body in the order the model records (a ruled float:
// rule, caption, rule, lines, rule) and the figure carries no caption of its own -- its
// references still print through the figure's supplement and numbering.
func (e *exporter) floatFigure(node *paperdoc.Node, parts []*paperdoc.Node, caption *paperdoc.Node, supplement string, fullCaption func() string) (string, string, bool) {
	if !strings.HasPrefix(strings.ToLower(supplement), "algorithm") {
		body := e.floatBodyOf(node, parts, caption.ID)
		if captionAbove(parts, caption.ID) {
			return body, "top", false
		}
		return body, "", false
	}
	if segments := e.algorithmSegments(parts, caption); segments != nil {
		above := algorithmCaptionAbove(parts, caption.ID)
		beforeCaption := false
		for _, segment := range segments {
			if segment.caption {
				break
			}
			if segment.rule != nil {
				beforeCaption = true
			}
		}
		inBody := above && beforeCaption
		figure := e.algorithmSegmentsBody(segments, inBody, fullCaption)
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
	figure := e.algorithmFloatBody(parts, caption.ID)
	switch {
	case figure == "[]":
		return figure, "", false
	case algorithmCaptionAbove(parts, caption.ID):
		return figure, "top", false
	}
	return figure, "bottom", false
}

func (e *exporter) floatKind(node *paperdoc.Node) string {
	if node.Type == "table_float" {
		return "table"
	}
	return "image"
}

// floatBodyOf is floatBody for a float's body: while it is written e.tableFloat is the float (when it
// is a table float), so a breakable table under it knows the caption it must leave room for and the
// page span LaTeX gave it (wholeTable, tablefit.go).
func (e *exporter) floatBodyOf(node *paperdoc.Node, parts []*paperdoc.Node, skipID string) string {
	outer := e.tableFloat
	if node != nil && node.Type == "table_float" {
		e.tableFloat = node
	}
	defer func() { e.tableFloat = outer }()
	e.floatDepth++
	defer func() { e.floatDepth-- }()
	body := e.nested(func() string {
		outputs := []string{}
		for index := 0; index < len(parts); {
			if skipID != "" && parts[index].ID == skipID {
				index++
				continue
			}
			if blocks, consumed, ok := e.miniPanelBlocks(parts, index, skipID); ok {
				outputs = append(outputs, blocks...)
				index += consumed
				continue
			}
			if rows, consumed, ok := e.panelRows(parts, index, skipID); ok {
				for _, row := range rows {
					outputs = append(outputs, e.panelGrid(row))
				}
				index += consumed
				continue
			}
			if output := e.renderNode(parts[index].ID); output != "" {
				outputs = append(outputs, output)
			}
			index++
		}
		return strings.Join(outputs, "\n")
	})
	if body == "" {
		return "[]"
	}
	return "[" + body + "]"
}

// ---- subfigure panels ----

// panelGutterPt is the space between subfigure panels side by side.
const panelGutterPt = 6.0

// floatPanel is one panel of a subfigure row: its image at the width the model
// records, and the subcaption printed under it ("(a)" kept, a following caption
// paragraph where the model holds the subcaption apart). Typst sets an image as a
// block of its own, so panels written inline stacked one image per line (13 to
// 28 pages, papers4/1035); in a grid they stand side by side as LaTeX set them.
type floatPanel struct {
	node    *paperdoc.Node   // the paragraph holding the image
	spans   []*paperdoc.Span // a row paragraph's panel: its image and the spans of its subcaption; nil for a lone image
	caption *paperdoc.Node   // the subcaption paragraph after a lone image
	width   float64          // the image's fitted width, in points
	anchors bool             // carries its row paragraph's labels (its first panel)
}

// longFloatBody reports whether a float carries a table that may split
// across pages (tableBreakable): its figure then breaks as a longtable
// breaks, where an unbreakable figure holding a splitting table would pile
// the rows past the bottom margin.
func (e *exporter) longFloatBody(parts []*paperdoc.Node) bool {
	return e.floatTable(parts, tableBreakable)
}

// tallTablePt is the model height past which a table is, as LaTeX sets it, a
// float of its own page (about 60% of a text page): it starts a Typst page
// too, rather than opening as one orphan row at a page foot.
const tallTablePt = 390.0

// tallFloatBody reports whether a float carries a table taller than tallTablePt.
func (e *exporter) tallFloatBody(parts []*paperdoc.Node) bool {
	return e.floatTable(parts, func(grid *paperdoc.Grid) bool {
		total := tableModelHeight(grid)
		return total > tallTablePt
	})
}

// floatTable reports whether test holds for a grid of the float's parts, or
// of their children (a table set inside a cell block or a centered block).
func (e *exporter) floatTable(parts []*paperdoc.Node, test func(*paperdoc.Grid) bool) bool {
	for _, part := range parts {
		for _, span := range part.Content {
			if span != nil && span.Grid != nil && test(span.Grid) {
				return true
			}
		}
		for _, childID := range part.Children {
			child := e.node(childID)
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

// tableBreakable is the page-fit threshold on one grid: a table whose summed
// row heights (height plus depth of each row's tallest cell) pass 350pt may
// split like a longtable; a grid whose heights the model does not record keeps
// that freedom. Whatever fits a page stays whole (the caller wraps it
// unbreakable, as a LaTeX tabular never splits), and a breakable table draws
// its horizontal rules as cell bottom strokes on inserted-edge dummy rows so
// Typst prints each rule once wherever the split lands (see typstTableBody).
// The threshold stays well below a page of model height because a table
// printed in Typst runs much taller than its model height (nested cell
// tables, wider insets). Row count alone never makes a table breakable: a
// many-rowed but short table (288pt over 32 rows) fits a page whole in LaTeX,
// and splitting it in Typst only loses its rules at the break.
func tableBreakable(grid *paperdoc.Grid) bool {
	total := tableModelHeight(grid)
	return total == 0 || total > 350
}

// tableModelHeight is a grid's summed row heights (height plus depth of each
// row's tallest cell).
func tableModelHeight(grid *paperdoc.Grid) float64 {
	rows := map[int]float64{}
	for _, cell := range grid.Cells {
		row := reqInt(cell.Row, "row")
		height := spPoints(cell.Extra["height_sp"]) + spPoints(cell.Extra["depth_sp"])
		rows[row] = max(rows[row], height)
	}
	total := 0.0
	for _, height := range rows {
		total += height
	}
	return total
}

// unnumberedCaptionFloat is a float whose caption prints no number (Beamer's "Figure: text"): LaTeX
// still prints a figure, so it is one, numbered by none, and the caption keeps the text it printed.
func (e *exporter) unnumberedCaptionFloat(node *paperdoc.Node, parts []*paperdoc.Node, caption, textNode *paperdoc.Node) string {
	kind := e.floatKind(node)
	figure := e.floatBodyOf(node, parts, caption.ID)
	label := e.ownLabel(node)
	for _, owner := range []*paperdoc.Node{caption, textNode} {
		if names := e.labelsByTarget[owner.ID]; label == "" && len(names) > 0 {
			label = names[0]
		}
	}
	captionText := e.nested(func() string {
		parts := []string{strip(e.inline(textNode.Content, textNode.ID, 0))}
		for _, id := range caption.Children[1:] {
			child := e.node(id)
			parts = append(parts, strip(e.inline(child.Content, child.ID, 0)))
		}
		return joinPresent(" ", parts...)
	})
	suffix := e.labelSuffix(label, false, nil)
	names := slices.Concat(e.labelsByTarget[node.ID], e.labelsByTarget[caption.ID], e.labelsByTarget[textNode.ID])
	if extra := e.anchorsOf(names, label); extra != "" {
		suffix += "\n" + extra
	}
	captionArg := "[" + captionText + "]"
	if captionAbove(parts, caption.ID) {
		captionArg = "figure.caption(position: top)" + captionArg
	}
	out := "#figure(\n  " + figure + ",\n  caption: " + captionArg + ",\n  kind: " + kind + e.wideFloatOptions(node) + ", numbering: none,\n)" + suffix
	if kind == "table" && e.longFloatBody(parts) {
		out = e.scoped(longTableShow) + "\n" + out
	}
	return out
}

func (e *exporter) uncaptionedFloat(node *paperdoc.Node, parts []*paperdoc.Node) string {
	kind := e.floatKind(node)
	figure := e.floatBodyOf(node, parts, "")
	label := e.ownLabel(node)
	suffix := e.labelSuffix(label, false, nil)
	if extra := e.anchorsOf(e.labelsByTarget[node.ID], label); extra != "" {
		suffix += "\n" + extra
	}
	out := "#figure(\n  " + figure + ",\n  kind: " + kind + e.wideFloatOptions(node) + ", numbering: none,\n)" + suffix
	if kind == "table" && e.longFloatBody(parts) {
		out = e.scoped(longTableShow) + "\n" + out
	}
	return out
}

// floatStyle: the kind's first float sets its supplement and separator; a later float printing
// another word (an algorithm float among the figures) names its own: the figure's argument.
func (e *exporter) floatStyle(kind, supplement, separator string) string {
	index := slices.IndexFunc(e.floatStyles, func(style floatStyle) bool { return style.kind == kind })
	if index < 0 {
		e.floatStyles = append(e.floatStyles, floatStyle{kind, supplement, separator + " "})
		return ""
	}
	if e.floatStyles[index].supplement == supplement {
		return ""
	}
	return ", supplement: [" + escape(supplement) + "]"
}

// bareCaptionHead: a caption head with no separator after it, in captionHead's match layout
// with an empty separator: the caption's whole text, or its first span set in bold with text
// going on after a space ("Fig. 9" then the caption: Springer's and Elsevier's styles).
func bareCaptionHead(textNode *paperdoc.Node, text string) []int {
	// A caption that is its head alone (an empty \caption{}: "Figure 2", papers4/1108).
	if whole := boldHead.FindStringSubmatchIndex(text); whole != nil {
		return []int{0, len(text), whole[2], whole[3], whole[4], whole[5], whole[5], whole[5]}
	}
	spans := textNode.Content
	if len(spans) < 2 || spans[0].Type != "text" || spans[0].Style == nil || !strings.HasPrefix(ptrText(spans[0].Style.Series), "b") {
		return nil
	}
	head := reqStr(spans[0].Text, "text")
	match := boldHead.FindStringSubmatchIndex(head)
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

func (e *exporter) floatDirectives(kind string, directive seriesDirective) []string {
	lines := []string{}
	if directive.mode != nil {
		lines = append(lines, e.scoped("#show figure.where(kind: "+kind+"): set figure(numbering: "+
			e.seriesFor(kind).numbering(*directive.mode)+")"))
		if directive.mode.kind == "sectioned" {
			lines = append(lines, e.resetBySection("counter(figure.where(kind: "+kind+"))"))
		}
	}
	if directive.update != nil {
		lines = append(lines, "#counter(figure.where(kind: "+kind+")).update("+directive.update.String()+")")
	}
	return lines
}

// longTableDirectives are the lines before a breakable table's figure: a weak
// page break first for a tall table at the top level (a pagebreak is an error
// inside a container, and nested floats stay in flow), then the scoped rule
// that lets the figure break.
func (e *exporter) longTableDirectives(parts []*paperdoc.Node) []string {
	lines := []string{}
	topLevel := e.scopeDepth == 0 && e.tableDepth == 0 && e.theoremDepth == 0 && e.noteDepth == 0
	if topLevel && e.tallFloatBody(parts) {
		lines = append(lines, "#pagebreak(weak: true)")
	}
	return append(lines, e.scoped(longTableShow))
}

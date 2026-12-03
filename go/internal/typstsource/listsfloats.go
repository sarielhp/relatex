package typstsource

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

type itemLabelForm struct {
	open, close string
	kind        numeralKind
	value       value
}

func (e *exporter) list(node *paperdoc.Node) string {
	ordered := node.Type == "ordered_list"
	type rendered struct {
		body  string
		label *itemLabelForm
	}
	items := []rendered{}
	e.nestedList(func() []string {
		for _, item := range e.nodesOf(node) {
			body, label := e.listItem(item, ordered)
			items = append(items, rendered{body, label})
		}
		return nil
	})
	bodies := make([]string, len(items))
	for index, item := range items {
		bodies[index] = "[" + item.body + "]"
	}
	joined := strings.Join(bodies, ", ")
	if !ordered {
		return "#list(" + joined + ")"
	}
	pattern, start := `"1."`, "1"
	if len(items) > 0 && items[0].label != nil {
		first := items[0].label
		pattern = typstString(first.open + patterns[first.kind] + first.close)
		start = first.value.String()
	}
	return "#enum(numbering: " + pattern + ", start: " + start + ", " + joined + ")"
}

// listItem: the item's content without its printed label, and that label's form.
func (e *exporter) listItem(item *paperdoc.Node, ordered bool) (string, *itemLabelForm) {
	parts := e.nodesOf(item)
	if len(parts) == 0 || parts[0].Type != "paragraph" {
		return e.children(item), nil
	}
	first, rest := parts[0], parts[1:]
	text := marked(first)
	// A theorem's head opening this item is not part of the item's own text.
	base := e.headSkips[first.ID]
	if base > 0 {
		text = string([]rune(text)[base:])
	}
	pattern := bullet
	if ordered {
		pattern = itemLabel
	}
	match := pattern.FindStringSubmatchIndex(text)
	var label *itemLabelForm
	if ordered && match != nil {
		label = labelForm(text, match)
	}
	skip := base
	if match != nil && (label != nil || !ordered) {
		skip += runeOffset(text, match[1])
	}
	lead := joinPresent(" ", e.anchors(item), e.anchors(first), strip(e.inline(first.Content, first.ID, skip)))
	outputs := []string{lead}
	for _, child := range rest {
		outputs = append(outputs, e.renderNode(child.ID))
	}
	return joinPresent("\n\n", outputs...), label
}

func labelForm(text string, match []int) *itemLabelForm {
	found, ok := parseComponent(text[match[4]:match[5]])
	if !ok {
		return nil
	}
	form := &itemLabelForm{open: text[match[2]:match[3]], kind: found.kind, value: found.value}
	if match[6] >= 0 {
		form.close = text[match[6]:match[7]]
	}
	return form
}

// ---- floats and tables ----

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
	figure := e.floatBody(parts, caption.ID)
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
	label := e.ownLabel(node)
	for _, owner := range []*paperdoc.Node{caption, textNode} {
		if names := e.labelsByTarget[owner.ID]; label == "" && len(names) > 0 {
			label = names[0]
		}
	}
	if label != "" {
		e.labelNumbers[label] = number
	}
	captionText := e.nested(func() string {
		return strip(e.inline(textNode.Content, textNode.ID, runeOffset(text, match[1])))
	})
	lines = append(lines, "#figure(\n  "+figure+",\n  caption: ["+captionText+"],\n  kind: "+kind+options+",\n)"+
		e.labelSuffix(label, true, &number))
	// The float's other labels (a second \label in the caption) are link targets after it.
	names := slices.Concat(e.labelsByTarget[node.ID], e.labelsByTarget[caption.ID], e.labelsByTarget[textNode.ID])
	if extra := e.anchorsOf(names, label); extra != "" {
		lines = append(lines, extra)
	}
	return strings.Join(lines, "\n")
}

func (e *exporter) floatKind(node *paperdoc.Node) string {
	if node.Type == "table_float" {
		return "table"
	}
	return "image"
}

func (e *exporter) floatBody(parts []*paperdoc.Node, skipID string) string {
	e.floatDepth++
	defer func() { e.floatDepth-- }()
	body := e.nested(func() string {
		outputs := []string{}
		for _, part := range parts {
			if skipID != "" && part.ID == skipID {
				continue
			}
			if output := e.renderNode(part.ID); output != "" {
				outputs = append(outputs, output)
			}
		}
		return strings.Join(outputs, "\n")
	})
	if body == "" {
		return "[]"
	}
	return "[" + body + "]"
}

// unnumberedCaptionFloat is a float whose caption prints no number (Beamer's "Figure: text"): LaTeX
// still prints a figure, so it is one, numbered by none, and the caption keeps the text it printed.
func (e *exporter) unnumberedCaptionFloat(node *paperdoc.Node, parts []*paperdoc.Node, caption, textNode *paperdoc.Node) string {
	kind := e.floatKind(node)
	figure := e.floatBody(parts, caption.ID)
	label := e.ownLabel(node)
	for _, owner := range []*paperdoc.Node{caption, textNode} {
		if names := e.labelsByTarget[owner.ID]; label == "" && len(names) > 0 {
			label = names[0]
		}
	}
	captionText := e.nested(func() string {
		return strip(e.inline(textNode.Content, textNode.ID, 0))
	})
	suffix := e.labelSuffix(label, false, nil)
	names := slices.Concat(e.labelsByTarget[node.ID], e.labelsByTarget[caption.ID], e.labelsByTarget[textNode.ID])
	if extra := e.anchorsOf(names, label); extra != "" {
		suffix += "\n" + extra
	}
	return "#figure(\n  " + figure + ",\n  caption: [" + captionText + "],\n  kind: " + kind + ", numbering: none,\n)" + suffix
}

func (e *exporter) uncaptionedFloat(node *paperdoc.Node, parts []*paperdoc.Node) string {
	kind := e.floatKind(node)
	figure := e.floatBody(parts, "")
	label := e.ownLabel(node)
	suffix := e.labelSuffix(label, false, nil)
	if extra := e.anchorsOf(e.labelsByTarget[node.ID], label); extra != "" {
		suffix += "\n" + extra
	}
	return "#figure(\n  " + figure + ",\n  kind: " + kind + ", numbering: none,\n)" + suffix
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

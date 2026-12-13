package typstsource

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// proof is a #proof: the head the first paragraph opens with becomes its title, and the end mark the template's. A
// proof a heading interrupted is set in parts (its later parts continue the first): a later
// part has no head ("head: false") and every part but the last no end mark ("qed: false"): a mark such a part prints
// itself (a claim closed by hand before the heading) stays its text.
func (e *exporter) proof(node *paperdoc.Node) string {
	continued := node.Continues != nil
	first := node.ID
	if continued {
		first = *node.Continues
	}
	options := []string{}
	if last := e.lastProofPart(first); last != "" && last != node.ID {
		options = append(options, "qed: false")
	}
	parts := e.nodesOf(node)
	if continued {
		return e.splitTallProof(parts, []string{"head: false"}, options, func(nodes []*paperdoc.Node) string {
			return withoutEndMark(e.nested(func() string { return e.renderNodeSlice(idsOf(nodes)) }), options)
		})
	}
	if len(parts) == 0 {
		return "#proof" + proofOptions(options) + "[" + e.nested(func() string { return e.children(node) }) + "]"
	}
	headPart := parts[0]
	// The head may open the first item of a list that opens the proof (papers/0185):
	// the list is then the body, without the head its first item opens with.
	lead := e.headParagraph(headPart)
	if lead == nil || lead.Content == nil {
		return e.splitTallProof(parts, nil, options, func(nodes []*paperdoc.Node) string {
			return e.nested(func() string { return e.renderNodeSlice(idsOf(nodes)) })
		})
	}
	skip, headTitle, colonHead := proofHeadOf(lead)
	inList := lead != headPart
	if skip == 0 && headTitle == "" && !inList && (ownProofHead(lead) || colonHead) {
		// The body prints its own head (an italic or bold "Proof:" span): it replaces the
		// template's, as \begin{proof}[...] does.
		options = append([]string{"head: false"}, options...)
	}
	if inList && skip > 0 {
		if e.headSkips == nil {
			e.headSkips = map[string]int{}
		}
		e.headSkips[lead.ID] = skip
	}
	bodyParts := parts[1:]
	if inList {
		bodyParts = parts
	}
	// A \qedhere after the closing display (its own right-aligned mark paragraph,
	// papers4/1267): the mark goes on the display's line, not on its own below it.
	qedDisplay, qedMark, qedPart := e.proofQedhere(parts, options)
	if qedDisplay != "" {
		options = append(options, "qed: false")
	}
	outputs := e.proofOutputs(headPart, bodyParts, skip, inList, qedDisplay, qedMark, qedPart)
	body := withoutEndMark(joinPresent("\n\n", outputs...), options)
	if headTitle != "" && headTitle != "Proof" {
		options = append([]string{"title: [" + e.proofTitleMarkup(lead, headTitle) + "]"}, options...)
	}
	// A proof whose body carries a display taller than maxKeptRows is set in two
	// parts at that display: one breakable proof block holding the whole display
	// and the text after it trips Typst 0.15.1's PDF tag builder when a page
	// breaks inside the display (papers6/1525: a 21-row display, a footnote after
	// it). The second part continues the first, as a heading-interrupted proof
	// does; the end mark stays on the last part only. The head paragraph's own
	// output (outputs[0]) is not a node of bodyParts, so the first part's body is
	// written from outputs and the second's is written by the split's own walk
	// (proofHeadCount says how many of outputs the head takes).
	if at := e.tallDisplayAt(bodyParts); at >= 0 && qedPart == "" && !inList {
		return e.splitTallProofFrom(bodyParts, options, func([]*paperdoc.Node) string {
			return withoutEndMark(joinPresent("\n\n", outputs[at+proofHeadCount(inList):]...), options)
		}, withoutEndMark(joinPresent("\n\n", outputs[:at+proofHeadCount(inList)]...), withProofOption(options, "qed: false")))
	}
	return "#proof" + proofOptions(options) + "[" + body + "]"
}

// splitTallProofFrom: splitTallProof with the first part's body written by the caller (a part whose
// first body is not a slice of its nodes: proof's head paragraph, papers6/1525); the cut, the
// part options and the end-mark rule are splitTallProof's.
func (e *exporter) splitTallProofFrom(parts []*paperdoc.Node, options []string, renderSecond func([]*paperdoc.Node) string, firstBody string) string {
	at := e.tallDisplayAt(parts)
	if at < 0 {
		return "#proof" + proofOptions(options) + "[" + firstBody + renderSecond(nil) + "]"
	}
	first := "#proof" + proofOptions(withProofOption(options, "qed: false")) + "[" + firstBody + "]"
	second := "#proof" + proofOptions(withProofOption(options, "head: false")) + "[" + renderSecond(parts[at:]) + "]"
	return first + "\n\n" + second
}

// proofHeadCount: how many of proofOutputs' outputs the head paragraph takes.
func proofHeadCount(inList bool) int {
	if inList {
		return 0
	}
	return 1
}

// tallDisplayAt: the index in a proof's body parts of its first display taller
// than maxKeptRows rows (one that keepTogether leaves breakable), else -1. A
// display in the head paragraph's own list keeps proofOutputs' indices aligned
// with bodyParts here only when the head is not in a list item.
func (e *exporter) tallDisplayAt(bodyParts []*paperdoc.Node) int {
	for index, part := range bodyParts {
		if part.Type == "display_math" && e.displayRowsTall(part) {
			return index
		}
	}
	return -1
}

// displayRowsTall: a display taller than maxKeptRows rows, as keepTogether
// leaves breakable: an alignment group of more rows (each sibling display one
// row, papers6/1525's 21-row run), or one formula whose table holds more rows.
func (e *exporter) displayRowsTall(node *paperdoc.Node) bool {
	if group := e.alignmentGroup(node); len(group) > 1 {
		return len(group) > maxKeptRows
	}
	index := e.displayFormula(node.Content)
	if index < 0 {
		return false
	}
	math := e.node(reqStr(node.Content[index].Node, "node"))
	if math == nil {
		return false
	}
	return strings.Count(ptrText(math.MathML), "<mtr") > maxKeptRows
}

// splitTallProof: a proof part whose body carries a display taller than
// maxKeptRows is set in two #proof parts at that display, as a heading-
// interrupted proof is (see proof's main path): one breakable proof block
// holding the whole display trips Typst 0.15.1's PDF tag builder when a page
// breaks inside it (papers6/1525). prefixOptions are this part's own options
// (a continued part's "head: false"); render writes a slice of the part's
// nodes as the part's body (the end mark already stripped where the part
// strips it).
func (e *exporter) splitTallProof(parts []*paperdoc.Node, prefixOptions, options []string, render func([]*paperdoc.Node) string) string {
	joined := append(slices.Clone(prefixOptions), options...)
	at := e.tallDisplayAt(parts)
	if at < 0 {
		return "#proof" + proofOptions(joined) + "[" + render(parts) + "]"
	}
	firstOptions := withProofOption(joined, "qed: false")
	secondOptions := withProofOption(joined, "head: false")
	firstRender, secondRender := render(parts[:at]), render(parts[at:])
	first := "#proof" + proofOptions(firstOptions) + "[" + firstRender + "]"
	second := "#proof" + proofOptions(secondOptions) + "[" + secondRender + "]"
	return first + "\n\n" + second
}

// withProofOption: options with opt added unless it stands there already.
func withProofOption(options []string, opt string) []string {
	if slices.Contains(options, opt) {
		return options
	}
	return append(slices.Clone(options), opt)
}

// idsOf: the ids of nodes, in order.
func idsOf(nodes []*paperdoc.Node) []string {
	ids := make([]string, len(nodes))
	for index, node := range nodes {
		ids[index] = node.ID
	}
	return ids
}

// proofOutputs: a proof's body parts written: the head paragraph without its head
// (unless the head opens a list item, which the list strips), the \qedhere paragraph
// omitted and its mark pending on the display it follows.
func (e *exporter) proofOutputs(headPart *paperdoc.Node, bodyParts []*paperdoc.Node, skip int, inList bool, qedDisplay, qedMark, qedPart string) []string {
	return e.nestedList(func() []string {
		outputs := []string{}
		if !inList {
			// A label the head paragraph holds (a \label after the display it follows) is a link target here.
			outputs = append(outputs, joinPresent(" ", e.anchors(headPart), strip(e.inline(headPart.Content, headPart.ID, skip))))
		}
		for _, child := range bodyParts {
			if child.ID == qedPart {
				continue
			}
			if child.ID == qedDisplay {
				e.pendingQedMark = qedMark
			}
			output := e.renderNode(child.ID)
			if child.ID == qedDisplay && e.pendingQedMark != "" {
				// The display printed no equation to carry the mark: it keeps its own line.
				output = joinPresent("\n", output, "#align(right)["+e.pendingQedMark+"]")
				e.pendingQedMark = ""
			}
			outputs = append(outputs, output)
		}
		return outputs
	})
}

// proofTitleMarkup: a proof title as markup; a title holding a span (the reference of
// "Proof of Theorem \ref{t}") is set from its spans, not from its text alone.
func (e *exporter) proofTitleMarkup(lead *paperdoc.Node, title string) string {
	if !strings.Contains(title, marker) {
		return escape(title)
	}
	text := marked(lead)
	start := runeOffset(text, strings.Index(text, title))
	return strip(e.inline(takeText(lead.Content, start+size(title)), lead.ID, start))
}

// proofHeadOf: the marked characters a proof's head takes from its lead paragraph and
// the title it prints ("" for the template's own "Proof"). A head ending in a colon and
// naming its target ("Proof of Proposition 3.1:", papers3/0773) is the body's own head:
// the third result suppresses the template's head and the body keeps its colon, as
// LaTeX prints it. The head's target may be a reference span: its marker stands where
// its text stands in the marked characters, with no space before it when the span's
// own text carries the leading space ("Proof of" + the reference " Theorem 1.12",
// papers3/0580), and a numbered target's dots ("1.12") are its own, not the head's stop.
func proofHeadOf(lead *paperdoc.Node) (int, string, bool) {
	text := marked(lead)
	// A stop before a digit is a number's dot ("Theorem 1.12" with no stop after it), not the head's.
	match := proofHead.FindStringSubmatchIndex(text)
	if match != nil && (match[5] == len(text) || text[match[5]] < '0' || text[match[5]] > '9') {
		title := text[match[2]:match[3]]
		if text[match[4]:match[5]] != ":" {
			return runeOffset(text, match[1]), title, false
		}
		if strings.HasPrefix(title, "Proof of") && size(title) <= 60 {
			return 0, "", true
		}
	}
	if skip, title, ok := proofHeadSpan(lead); ok {
		return skip, title, false
	}
	return 0, "", false
}

// proofQedhere: a proof's trailing \qedhere (a mark-only paragraph after its closing
// display): the display's id, the mark as markup and the mark paragraph's id, all ""
// when the proof has none or its template mark is already off (a part continued later).
func (e *exporter) proofQedhere(parts []*paperdoc.Node, options []string) (string, string, string) {
	if slices.Contains(options, "qed: false") || len(parts) < 2 {
		return "", "", ""
	}
	mark, ok := e.qedhereMark(parts[len(parts)-1])
	if !ok || parts[len(parts)-2].Type != "display_math" {
		return "", "", ""
	}
	return parts[len(parts)-2].ID, mark, parts[len(parts)-1].ID
}

// qedhereMark: a paragraph holding only the end mark (\qedhere's right-aligned □ after
// a display): the mark as markup for the display's line, and whether it is one.
func (e *exporter) qedhereMark(node *paperdoc.Node) (string, bool) {
	if node.Type != "paragraph" || (node.Align != nil && *node.Align != "right") {
		return "", false
	}
	mark := qedMarkSpan(node)
	if mark == nil {
		return "", false
	}
	if mark.Image != nil {
		return e.image(mark.Image), true
	}
	text := strip(ptrText(mark.Text))
	if mark.Type == "math" {
		text = strip(e.mathText(mark))
	}
	if text == "" && ptrText(mark.Name) == "qed_open_square" {
		text = "□"
	}
	switch text {
	case "□":
		return "#sym.square.stroked", true
	case "∎":
		return "#sym.qed", true
	case "QED", "[QED]":
		return escape(text), true
	}
	return "", false
}

// qedMarkSpan: the one span holding a paragraph's whole content, nil when it holds
// more than one span with content (or a span of any other kind).
func qedMarkSpan(node *paperdoc.Node) *paperdoc.Span {
	var mark *paperdoc.Span
	for _, span := range node.Content {
		var content bool
		switch span.Type {
		case "text":
			content = strip(ptrText(span.Text)) != ""
		case "symbol":
			content = span.Image != nil || strip(ptrText(span.Text)) != "" || ptrText(span.Name) != ""
		case "math":
			content = true
		default:
			return nil
		}
		if !content {
			continue
		}
		if mark != nil {
			return nil
		}
		mark = span
	}
	return mark
}

// takeQedMark: the pending \qedhere mark, taken.
func (e *exporter) takeQedMark() string {
	mark := e.pendingQedMark
	e.pendingQedMark = ""
	return mark
}

// qedEquation: a block equation with the \qedhere mark at the right margin on its line,
// as amsthm sets it: the mark is placed beside the equation (out of its flow, centred on
// its height), so it is not a part of the formula. A numbered equation's mark stands left
// of its printed tag.
func qedEquation(element, mark string, printed *string, tagsLeft bool) string {
	placed := "#place(right + horizon)[" + mark + "]"
	// With the number at the right the mark stands a gap left of it; with the number at
	// the left (eqnumbers.go) the mark keeps the right margin, opposite the tag.
	if printed != nil && !tagsLeft {
		// Measured: the mark stands a gap left of the printed tag's width.
		placed = "#context place(right + horizon, dx: -(measure[" + escape(*printed) + "].width + 0.8em))[" + mark + "]"
	}
	return "#block(width: 100%)[" + placed + "\n" + element + "]"
}

// withQedMark: the equation element with a pending \qedhere mark on its line, at the
// right (a grid row: the equation centred, the mark at the margin, as LaTeX sets it).
func (e *exporter) withQedMark(element string) string {
	if e.pendingQedMark == "" {
		return element
	}
	mark := e.pendingQedMark
	e.pendingQedMark = ""
	return "#grid(columns: (1fr, auto), align: (center + bottom, right + bottom), [" + element + "], [" + mark + "])"
}

// proofHeadSpan: the marked offset just past a head span of its own, and the head it
// prints: the first span with text is exactly "Proof" (its full stop, if any, the pattern
// above would have read), or an italic span of its own ending in a full stop — an
// optional proof head, which replaces "Proof" (papers4/1081: \begin{proof}[Safety]
// prints "Safety."). A body follows the span in a later span. The offset counts marked
// characters: a text span by its runes, any other span by one.
func proofHeadSpan(head *paperdoc.Node) (int, string, bool) {
	offset := 0
	for index, span := range head.Content {
		if span.Type != "text" {
			if offset == 0 && index == 0 {
				return 0, "", false
			}
			offset++
			continue
		}
		text := ptrText(span.Text)
		trimmed := strip(text)
		if trimmed == "" {
			offset += size(text)
			continue
		}
		title := "Proof"
		if trimmed != "Proof" {
			if !isItalicSpan(span) || !isProofTitle(trimmed) {
				return 0, "", false
			}
			title = strings.TrimSuffix(trimmed, ".")
		}
		for _, later := range head.Content[index+1:] {
			if later.Type != "text" || strip(ptrText(later.Text)) != "" {
				return offset + size(text), title, true
			}
		}
		return 0, "", false
	}
	return 0, "", false
}

// ownProofHead: the first span with text is an italic or bold span opening with "Proof:":
// the body's own head, with its colon, which the template's "Proof." must not precede.
func ownProofHead(head *paperdoc.Node) bool {
	for _, span := range head.Content {
		if span.Type != "text" {
			return false
		}
		text := strip(ptrText(span.Text))
		if text == "" {
			continue
		}
		if !strings.HasPrefix(text, "Proof:") || span.Style == nil {
			return false
		}
		series := ptrText(span.Style.Series)
		return isItalicSpan(span) || series == "bx" || series == "b" || series == "sb"
	}
	return false
}

func isItalicSpan(span *paperdoc.Span) bool {
	if span.Style == nil {
		return false
	}
	shape := ptrText(span.Style.Shape)
	return shape == "it" || shape == "sl"
}

// isProofTitle: a head span's trimmed text as a proof head: a short phrase ending in one
// full stop, with no other full stop in it ("Safety.", "Lock-freedom.").
func isProofTitle(text string) bool {
	if !strings.HasSuffix(text, ".") || len([]rune(text)) > 60 {
		return false
	}
	if strings.Contains(text[:len(text)-1], ".") {
		return false
	}
	words := fields(text)
	return len(words) >= 1 && len(words) <= 8
}

// withoutEndMark drops the printed end mark the template sets again; a part without the template's mark keeps it.
// The mark may stand inside a styled wrapper the rendering closed after it (#text[… □]):
// the wrapper's closing brackets stay, the mark before them goes (papers6/0785).
func withoutEndMark(body string, options []string) string {
	if slices.Contains(options, "qed: false") {
		return body
	}
	return proofEnd.ReplaceAllString(body, "$1")
}

func proofOptions(options []string) string {
	if len(options) == 0 {
		return ""
	}
	return "(" + strings.Join(options, ", ") + ")"
}

// lastProofPart is the id of the last part of the proof whose first part is first (the document's last node that
// continues it, in reading order), "" for a proof in one part.
func (e *exporter) lastProofPart(first string) string {
	if e.proofParts == nil {
		e.proofParts = map[string]string{}
		e.walk(e.document.Root, func(node *paperdoc.Node) {
			if node.Continues != nil {
				e.proofParts[*node.Continues] = node.ID
			}
		})
	}
	return e.proofParts[first]
}

// Package theorems renders the Typst writer's theorems and proofs.
package theorems

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

// Proof is a #proof: the head the first paragraph opens with becomes its title, and the end mark the template's. A
// proof a heading interrupted is set in parts (its later parts continue the first): a later
// part has no head ("head: false") and every part but the last no end mark ("qed: false"): a mark such a part prints
// itself (a claim closed by hand before the heading) stays its text.
func Proof(ctx *core.Ctx, env core.Env, node *paperdoc.Node) string {
	continued := node.Continues != nil
	first := node.ID
	if continued {
		first = *node.Continues
	}
	options := []string{}
	if last := lastProofPart(ctx, first); last != "" && last != node.ID {
		options = append(options, "qed: false")
	} else if filledMark(node) {
		options = append(options, "mark: sym.square.filled")
	}
	parts := ctx.ChildNodes(node)
	if end := markedEnd(parts); end < len(parts) {
		proof := *node
		proof.Children = idsOf(parts[:end])
		return markup.JoinPresent("\n\n", Proof(ctx, env, &proof), ctx.Renderer().RenderNodes(ctx, idsOf(parts[end:]), env))
	}
	if continued {
		return splitTallProof(ctx, env, parts, []string{"head: false"}, options, func(nodes []*paperdoc.Node) string {
			return ctx.Scope.Nested(func() string { return ctx.Renderer().RenderNodes(ctx, idsOf(nodes), env) })
		})
	}
	if len(parts) == 0 {
		return proofBlock(options, ctx.Scope.Nested(func() string { return ctx.Renderer().RenderNodes(ctx, node.Children, env) }))
	}
	if before, rest := floatsBeforeHead(parts); before > 0 {
		return markup.JoinPresent("\n\n", ctx.Renderer().RenderNodes(ctx, idsOf(parts[:before]), env), proofFrom(ctx, env, node, rest, options))
	}
	return proofFrom(ctx, env, node, parts, options)
}

// markedEnd is where a proof ends whose last paragraph prints the end mark: floats behind it stand after the proof, as printed. The number
// of its parts otherwise.
func markedEnd(parts []*paperdoc.Node) int {
	end := len(parts)
	for end > 0 && (parts[end-1].Type == "figure_float" || parts[end-1].Type == "table_float") {
		end--
	}
	if end == 0 || parts[end-1].Type != "paragraph" {
		return len(parts)
	}
	content := parts[end-1].Content
	for _, span := range slices.Backward(content) {
		text := strtext.Strip(strtext.PtrText(span.Text))
		if strings.HasPrefix(strtext.PtrText(span.Name), "qed") || text == "□" || text == "∎" {
			return end
		}
		if span.Type != "text" || text != "" {
			break
		}
	}
	return len(parts)
}

// floatsBeforeHead counts the floats before the head of a proof, a page break having set them at the top of the page the
// proof begins on: they stand before the proof, as printed (books/0003, Figure 18.12). The rest is the proof.
func floatsBeforeHead(parts []*paperdoc.Node) (int, []*paperdoc.Node) {
	at := slices.IndexFunc(parts, func(part *paperdoc.Node) bool { return part.Type != "figure_float" && part.Type != "table_float" })
	if at < 0 {
		return 0, parts
	}
	return at, parts[at:]
}

// proofFrom is a proof whose parts begin with the one its head opens.
func proofFrom(ctx *core.Ctx, env core.Env, node *paperdoc.Node, parts []*paperdoc.Node, options []string) string {
	headPart := parts[0]
	// The head may open the first item of a list that opens the proof (papers/0185):
	// the list is then the body, without the head its first item opens with.
	lead := headParagraph(ctx, headPart)
	if lead == nil || lead.Content == nil {
		return splitTallProof(ctx, env, parts, nil, options, func(nodes []*paperdoc.Node) string {
			return ctx.Scope.Nested(func() string { return ctx.Renderer().RenderNodes(ctx, idsOf(nodes), env) })
		})
	}
	skip, headTitle, colonHead := ProofHeadOf(lead)
	if skip == 0 && headTitle == "" && !colonHead && !ownProofHead(lead) {
		skip, headTitle, _ = printedProofHead(node, lead)
	}
	inList := lead != headPart
	if skip == 0 && headTitle == "" && !inList && (ownProofHead(lead) || colonHead) {
		// The body prints its own head (an italic or bold "Proof:" span): it replaces the
		// template's, as \begin{proof}[...] does.
		options = append([]string{"head: false"}, options...)
	}
	if inList && skip > 0 {
		if theoremsOf(ctx).headSkips == nil {
			theoremsOf(ctx).headSkips = map[string]int{}
		}
		theoremsOf(ctx).headSkips[lead.ID] = skip
	}
	bodyParts := parts[1:]
	if inList {
		bodyParts = parts
	}
	// A \qedhere after the closing display (its own right-aligned mark paragraph,
	// papers4/1267): the mark goes on the display's line, not on its own below it.
	qedDisplay, qedMark, qedPart := proofQedhere(ctx, parts, options)
	if qedDisplay != "" {
		options = append(options, "qed: false")
	}
	outputs := proofOutputs(ctx, env, headPart, bodyParts, skip, inList, qedDisplay, qedMark, qedPart)
	if headTitle != "" && headTitle != "Proof" {
		options = append([]string{"title: [" + proofTitleMarkup(ctx, env, lead, headTitle) + "]"}, options...)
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
	if at := tallDisplayAt(ctx, env, bodyParts); at >= 0 && qedPart == "" && !inList {
		return splitTallProofFrom(ctx, env, bodyParts, options, func([]*paperdoc.Node) string {
			return markup.JoinPresent("\n\n", outputs[at+proofHeadCount(inList):]...)
		}, markup.JoinPresent("\n\n", outputs[:at+proofHeadCount(inList)]...))
	}
	return proofBlock(options, markup.JoinPresent("\n\n", outputs...))
}

// splitTallProofFrom: splitTallProof with the first part's body written by the caller (a part whose
// first body is not a slice of its nodes: proof's head paragraph, papers6/1525); the cut, the
// part options and the end-mark rule are splitTallProof's.
func splitTallProofFrom(ctx *core.Ctx, env core.Env, parts []*paperdoc.Node, options []string, renderSecond func([]*paperdoc.Node) string, firstBody string) string {
	at := tallDisplayAt(ctx, env, parts)
	if at < 0 {
		return proofBlock(options, firstBody+renderSecond(nil))
	}
	first := proofBlock(withProofOption(options, "qed: false"), firstBody)
	second := proofBlock(withProofOption(options, "head: false"), renderSecond(parts[at:]))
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
func tallDisplayAt(ctx *core.Ctx, env core.Env, bodyParts []*paperdoc.Node) int {
	for index, part := range bodyParts {
		if part.Type == "display_math" && displayRowsTall(ctx, env, part) {
			return index
		}
	}
	return -1
}

// displayRowsTall: a display that may break across pages, as keepTogether and keepMerged
// leave it: an alignment group of more than maxKeptRows rows (each sibling display one row,
// papers6/1525's 21-row run) or one keepMerged breaks (core.Ctx.DisplayBreaks),
// or one formula whose table holds more rows.
func displayRowsTall(ctx *core.Ctx, env core.Env, node *paperdoc.Node) bool {
	if ctx.DisplayBreaks(env, node) {
		return true
	}
	if group := ctx.AlignmentGroup(node); len(group) > 1 {
		return len(group) > markup.MaxKeptRows
	}
	index := ctx.DisplayFormula(node.Content)
	if index < 0 {
		return false
	}
	math := ctx.Node(markup.ReqStr(node.Content[index].Node, "node"))
	if math == nil {
		return false
	}
	return strings.Count(strtext.PtrText(math.MathML), "<mtr") > markup.MaxKeptRows
}

// splitTallProof: a proof part whose body carries a display taller than
// maxKeptRows is set in two #proof parts at that display, as a heading-
// interrupted proof is (see proof's main path): one breakable proof block
// holding the whole display trips Typst 0.15.1's PDF tag builder when a page
// breaks inside it (papers6/1525). prefixOptions are this part's own options
// (a continued part's "head: false"); render writes a slice of the part's
// nodes as the part's body.
func splitTallProof(ctx *core.Ctx, env core.Env, parts []*paperdoc.Node, prefixOptions, options []string, render func([]*paperdoc.Node) string) string {
	joined := append(slices.Clone(prefixOptions), options...)
	at := tallDisplayAt(ctx, env, parts)
	if at < 0 {
		return proofBlock(joined, render(parts))
	}
	first := proofBlock(withProofOption(joined, "qed: false"), render(parts[:at]))
	second := proofBlock(withProofOption(joined, "head: false"), render(parts[at:]))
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
func proofOutputs(ctx *core.Ctx, env core.Env, headPart *paperdoc.Node, bodyParts []*paperdoc.Node, skip int, inList bool, qedDisplay, qedMark, qedPart string) []string {
	return ctx.Scope.NestedList(func() []string {
		outputs := []string{}
		if !inList {
			// A label the head paragraph holds (a \label after the display it follows) is a link target here.
			outputs = append(outputs, markup.JoinPresent(" ", ctx.Labels.Anchors(headPart.ID), strtext.Strip(ctx.Inline(headPart.Content, headPart.ID, skip, env))))
		}
		for _, child := range bodyParts {
			if child.ID == qedPart {
				continue
			}
			if child.ID == qedDisplay {
				ctx.Qed.Set(qedMark)
			}
			output := ctx.Render(child.ID, env)
			if child.ID == qedDisplay && ctx.Qed.Pending() != "" {
				// The display printed no equation to carry the mark: it keeps its own line.
				output = markup.JoinPresent("\n", output, "#align(right)["+ctx.Qed.Pending()+"]")
				ctx.Qed.Set("")
			}
			outputs = append(outputs, output)
		}
		return outputs
	})
}

// proofTitleMarkup: a proof title as markup; a title holding a span (the reference of
// "Proof of Theorem \ref{t}") is set from its spans, not from its text alone.
func proofTitleMarkup(ctx *core.Ctx, env core.Env, lead *paperdoc.Node, title string) string {
	if !strings.Contains(title, markup.Marker) {
		return strtext.ProtectStart(strtext.Escape(title))
	}
	text := markup.Marked(lead)
	start := strtext.RuneOffset(text, strings.Index(text, title))
	return strtext.ProtectStart(strtext.Strip(ctx.Inline(markup.TakeText(lead.Content, start+strtext.Size(title)), lead.ID, start, env)))
}

// ProofHeadOf returns the marked characters a proof's head takes from its lead paragraph and
// the title it prints ("" for the template's own "Proof"). A head ending in a colon and
// naming its target ("Proof of Proposition 3.1:", papers3/0773) is the body's own head:
// the third result suppresses the template's head and the body keeps its colon, as
// LaTeX prints it. The head's target may be a reference span: its marker stands where
// its text stands in the marked characters, with no space before it when the span's
// own text carries the leading space ("Proof of" + the reference " Theorem 1.12",
// papers3/0580), and a numbered target's dots ("1.12") are its own, not the head's stop.
func ProofHeadOf(lead *paperdoc.Node) (int, string, bool) {
	text := markup.Marked(lead)
	// A stop before a digit is a number's dot ("Theorem 1.12" with no stop after it), not the head's.
	match := markup.ProofHead.FindStringSubmatchIndex(text)
	if match != nil && (match[5] == len(text) || text[match[5]] < '0' || text[match[5]] > '9') {
		title := text[match[2]:match[3]]
		if text[match[4]:match[5]] != ":" {
			return strtext.RuneOffset(text, match[1]), title, false
		}
		if strings.HasPrefix(title, "Proof of") && strtext.Size(title) <= 60 {
			return 0, "", true
		}
	}
	if skip, title, ok := ProofHeadSpan(lead); ok {
		return skip, title, false
	}
	return 0, "", false
}

// printedProofHead: the head the collector saw the proof print (its semantics' printed_head: the \item label
// amsthm's \proof sets, \proofname or \begin{proof}'s optional argument with its stop) where the lead paragraph
// opens with it and the text's own reading (ProofHeadOf) found none: the marked characters it takes and its title
// without the stop (the case 20261215-proof-head: \begin{proof}[\textbf{Proof sketch}], a bold head ProofHeadSpan
// does not read). A printed head the paragraph does not open with is not used.
func printedProofHead(node, lead *paperdoc.Node) (int, string, bool) {
	if node.Semantics == nil || node.Semantics.PrintedHead == nil || !node.Semantics.KindIs("proof") {
		return 0, "", false
	}
	text := markup.Marked(lead)
	start, end, found := paperdoc.PrintedHeadSpan(text, *node.Semantics.PrintedHead, []rune(markup.Marker)[0])
	if !found || strtext.Strip(text[:start]) != "" {
		return 0, "", false
	}
	title := strings.TrimSuffix(strtext.Strip(text[start:end]), ".")
	if strtext.Strip(title) == "" {
		return 0, "", false
	}
	return strtext.RuneOffset(text, end), title, true
}

// proofQedhere: a proof's trailing \qedhere (a mark-only paragraph after its closing
// display): the display's id, the mark as markup and the mark paragraph's id, all ""
// when the proof has none or its template mark is already off (a part continued later).
func proofQedhere(ctx *core.Ctx, parts []*paperdoc.Node, options []string) (string, string, string) {
	if slices.Contains(options, "qed: false") || len(parts) < 2 {
		return "", "", ""
	}
	mark, ok := qedhereMark(ctx, parts[len(parts)-1])
	if !ok || parts[len(parts)-2].Type != "display_math" {
		return "", "", ""
	}
	return parts[len(parts)-2].ID, mark, parts[len(parts)-1].ID
}

// qedhereMark: a paragraph holding only the end mark (\qedhere's right-aligned □ after
// a display): the mark as markup for the display's line, and whether it is one.
func qedhereMark(ctx *core.Ctx, node *paperdoc.Node) (string, bool) {
	if node.Type != "paragraph" || (node.Align != nil && *node.Align != "right") {
		return "", false
	}
	mark := qedMarkSpan(node)
	if mark == nil {
		return "", false
	}
	if mark.Image != nil {
		return ctx.Renderer().Image(ctx, mark.Image), true
	}
	text := strtext.Strip(strtext.PtrText(mark.Text))
	if mark.Type == "math" {
		// A mark the paper set as a formula ($\Box$) stays one, as the other proofs of the paper print it.
		text = strtext.Strip(ctx.MathText(mark))
		return "$" + text + "$", text == "□" || text == "∎"
	}
	if text == "" && strtext.PtrText(mark.Name) == "qed_open_square" {
		text = "□"
	}
	switch text {
	case "□":
		return "#sym.square.stroked", true
	case "∎":
		return "#sym.qed", true
	case "QED", "[QED]":
		return strtext.Escape(text), true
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
			content = strtext.Strip(strtext.PtrText(span.Text)) != ""
		case "symbol":
			content = span.Image != nil || strtext.Strip(strtext.PtrText(span.Text)) != "" || strtext.PtrText(span.Name) != ""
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

// TakeQedMark takes the pending \qedhere mark.
func TakeQedMark(ctx *core.Ctx) string {
	mark := ctx.Qed.Pending()
	ctx.Qed.Set("")
	return mark
}

// QedEquation renders a block equation with the \qedhere mark at the right margin on its line,
// as amsthm sets it: the mark is placed beside the equation (out of its flow, centred on
// its height), so it is not a part of the formula, and after it, as it is read. A numbered
// equation's mark stands left of its printed tag. The helper of the preamble measures the
// equation: over one as wide as the text the mark printed on its last sign (papers6/1032), so
// there it stands on the line below.
func QedEquation(element, mark string, printed *string, tagsLeft bool) string {
	tag := ""
	// With the number at the left (eqnumbers.go) the mark keeps the right margin, opposite the tag.
	if printed != nil && !tagsLeft {
		tag = ", tag: [" + strtext.Escape(*printed) + "]"
	}
	return "#ltd-end-marked([" + element + "], [" + mark + "]" + tag + ")"
}

// WithQedMark renders the equation element with a pending \qedhere mark on its line, at the
// right (a grid row: the equation centred, the mark at the margin, as LaTeX sets it).
func WithQedMark(ctx *core.Ctx, element string) string {
	if ctx.Qed.Pending() == "" {
		return element
	}
	mark := ctx.Qed.Pending()
	ctx.Qed.Set("")
	return "#grid(columns: (1fr, auto), align: (center + bottom, right + bottom), [" + element + "], [" + mark + "])"
}

// ProofHeadSpan returns the marked offset just past a head span of its own, and the head it
// prints: the first span with text is exactly "Proof" (its full stop, if any, the pattern
// above would have read), or an italic span of its own ending in a full stop — an
// optional proof head, which replaces "Proof" (papers4/1081: \begin{proof}[Safety]
// prints "Safety."). A body follows the span in a later span. The offset counts marked
// characters: a text span by its runes, any other span by one.
func ProofHeadSpan(head *paperdoc.Node) (int, string, bool) {
	offset := 0
	for index, span := range head.Content {
		if span.Type != "text" {
			if offset == 0 && index == 0 {
				return 0, "", false
			}
			offset++
			continue
		}
		text := strtext.PtrText(span.Text)
		trimmed := strtext.Strip(text)
		if trimmed == "" {
			offset += strtext.Size(text)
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
			if later.Type != "text" || strtext.Strip(strtext.PtrText(later.Text)) != "" {
				return offset + strtext.Size(text), title, true
			}
		}
		return 0, "", false
	}
	return 0, "", false
}

// proofOwnHeadPattern matches a styled proof head replacing the template's "Proof.":
// "Proof:", numbered "Proof 1:" (IEEEtran, papers6/1525), or parenthesised
// "Proof (continued)." / "Proof (continued):" (Beamer, slides/0005).
var proofOwnHeadPattern = regexp.MustCompile(`\AProof(?: [0-9]+| \([^()]{1,40}\))?:|\AProof \([^()]{1,40}\)\.`)

// ownProofHead: the first span with text is an italic or bold span opening with the body's
// own proof head ("Proof:", IEEEtran's "Proof 1:", Beamer's "Proof (continued)."), which
// the template's "Proof." must not precede.
func ownProofHead(head *paperdoc.Node) bool {
	for _, span := range head.Content {
		if span.Type != "text" {
			return false
		}
		text := strtext.Strip(strtext.PtrText(span.Text))
		if text == "" {
			continue
		}
		if span.Style == nil || !proofOwnHeadPattern.MatchString(text) {
			return false
		}
		series := strtext.PtrText(span.Style.Series)
		return isItalicSpan(span) || series == "bx" || series == "b" || series == "sb"
	}
	return false
}

func isItalicSpan(span *paperdoc.Span) bool {
	if span.Style == nil {
		return false
	}
	shape := strtext.PtrText(span.Style.Shape)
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
	words := strtext.Fields(text)
	return len(words) >= 1 && len(words) <= 8
}

// filledMark reports whether the document records that a proof's end mark is a black square drawn as a rule, as IEEEtran's is
// (papers2/0477); the mark itself has no text.
func filledMark(node *paperdoc.Node) bool {
	if node.Semantics == nil {
		return false
	}
	filled, _ := node.Semantics.Extra["qed_filled"].(bool)
	return filled
}

// proofBlock is one #proof: the end mark its body prints is taken from the body and set by the template, at the right
// margin as LaTeX's \hfill sets it. The template's own mark is an open square; another one is its option. A part
// without the template's mark ("qed: false") keeps what it prints. A line break before the mark ends the body then, and would escape the
// closing bracket (papers6/0764).
func proofBlock(options []string, body string) string {
	if !slices.Contains(options, "qed: false") {
		var mark string
		body, mark = TakeEndMark(body)
		drawn := slices.ContainsFunc(options, func(option string) bool { return strings.HasPrefix(option, "mark: ") })
		if mark != "" && mark != "□" && !drawn {
			options = append(slices.Clone(options), "mark: ["+mark+"]")
		}
	}
	return "#proof" + proofOptions(options) + "[" + strtext.DropTrailingBreaks(body) + "]"
}

// emptyMarkLine is the right-aligned paragraph that held the end mark alone.
var emptyMarkLine = regexp.MustCompile(`\n*#align\(right\)\[\s*\]\z`)

// TakeEndMark parts a proof's body from the end mark it closes with ("" when it prints none). The mark may stand inside
// a wrapper the rendering closed after it (#text[… □]): the wrapper's closing brackets stay, the mark before them goes
// (papers6/0785).
func TakeEndMark(body string) (string, string) {
	match := markup.ProofEnd.FindStringSubmatchIndex(body)
	if match == nil || match[4] >= 0 && !markShaped(body[match[4]:match[5]], body[match[6]:match[7]]) {
		return body, ""
	}
	return emptyMarkLine.ReplaceAllString(body[:match[0]]+body[match[8]:match[9]], ""), body[match[2]:match[3]]
}

// markShaped tells an end mark drawn as a rule, about as wide as it is high, from a line.
func markShaped(width, height string) bool {
	wide, wideErr := strconv.ParseFloat(width, 64)
	high, highErr := strconv.ParseFloat(height, 64)
	return wideErr == nil && highErr == nil && wide <= 2*high && high <= 2*wide
}

func proofOptions(options []string) string {
	if len(options) == 0 {
		return ""
	}
	return "(" + strings.Join(options, ", ") + ")"
}

// lastProofPart is the id of the last part of the proof whose first part is first (the document's last node that
// continues it, in reading order), "" for a proof in one part.
func lastProofPart(ctx *core.Ctx, first string) string {
	if theoremsOf(ctx).proofParts == nil {
		theoremsOf(ctx).proofParts = map[string]string{}
		ctx.Walk(ctx.Doc.Document.Root, func(node *paperdoc.Node) {
			if node.Continues != nil {
				theoremsOf(ctx).proofParts[*node.Continues] = node.ID
			}
		})
	}
	return theoremsOf(ctx).proofParts[first]
}

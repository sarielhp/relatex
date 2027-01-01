package paperdoc

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// Hand-written proofs (decision 177, plans/proof-marks.md phase 5). Some authors write a proof without an
// environment: a paragraph opened by a styled "Proof." heading, ended some paragraphs later by a QED-like mark
// typed at its end. Such a run of paragraphs becomes a proof when both ends are found among the children of
// one section (or the document), with only paragraphs, displayed formulas and lists between them. The heading must be set apart
// from the text after it (bold, italic, slanted or small capitals); the mark keeps headings such as
// "Proof of concept." out.

var (
	proofHeading = regexp.MustCompile(`(?i)\A\s*(proof|sketch of (the )?proof|proof sketch|proof idea|outline of (the )?proof|` +
		`beweis|preuve|démonstration|demonstration|dimostrazione|demostración|demostracion)` +
		`(\s+(of|of the|for|des|de la|du|von|di|del)\s+[^.:]{1,80}|\s*\([^)]{1,80}\))?\s*[.:]\s*\z`)
	qedMarks      = "∎□■◻◼▢☐"
	proofSiblings = map[string]bool{"paragraph": true, "display_math": true, "unordered_list": true, "ordered_list": true, "description_list": true,
		"figure_float": true}
	// maxProofParagraphs bounds how far a heading looks for its end mark.
	maxProofParagraphs = 40
)

// inferProofs wraps each hand-written proof in a proof node and returns how many it found.
func (b *builder) inferProofs(root string) int {
	b.closeProofs(root)
	found := 0
	var visit func(id string)
	visit = func(id string) {
		node := b.node(id)
		if node.Type != "document" && node.Type != "section" {
			return
		}
		rebuilt, count := b.proofRuns(node.Children, visit)
		node.Children = rebuilt
		found += count
	}
	visit(root)
	return found
}

// closeProofs takes the end mark of a proof into it. The code behind \end{proof} of a hand-made environment prints the mark: at the end of
// the last words it is in their paragraph, but behind a display or a list it begins a paragraph of its own, behind the end of the proof
// (papers/0157).
func (b *builder) closeProofs(id string) {
	node := b.nodes[id]
	if node == nil {
		return
	}
	kept := make([]string, 0, len(node.Children))
	for _, child := range node.Children {
		if last := len(kept) - 1; last >= 0 && b.markAlone(b.nodes[child]) && b.openProof(b.nodes[kept[last]]) {
			proof := b.nodes[kept[last]]
			proof.Children = append(slices.Clone(proof.Children), child)
			continue
		}
		kept = append(kept, child)
	}
	node.Children = kept
	for _, child := range node.Children {
		b.closeProofs(child)
	}
}

// openProof: a proof whose last block is a display or a list, so that no mark ends it.
func (b *builder) openProof(node *Node) bool {
	if node == nil || node.Type != "proof" || len(node.Children) == 0 {
		return false
	}
	last := b.nodes[node.Children[len(node.Children)-1]]
	return last != nil && last.Type != "paragraph" && proofSiblings[last.Type]
}

// markAlone: a paragraph of nothing but an end mark.
func (b *builder) markAlone(node *Node) bool {
	if node == nil || node.Type != "paragraph" {
		return false
	}
	marks := slices.DeleteFunc(slices.Clone(node.Content), BlankSpan)
	if len(marks) != 1 || !b.endsWithMark(marks) {
		return false
	}
	switch mark := marks[0]; mark.Type {
	case "text":
		return utf8.RuneCountInString(strings.TrimSpace(textOf(mark.Text))) == 1
	case "symbol":
		return strings.HasPrefix(textOf(mark.Name), "qed")
	}
	return true
}

// proofRuns rebuilds a run of siblings with each hand-written proof wrapped, a proof nested in another (a
// claim proved inside a lemma's proof) inside its own, and returns how many it wrapped.
func (b *builder) proofRuns(children []string, visit func(string)) ([]string, int) {
	rebuilt, found := []string{}, 0
	for index := 0; index < len(children); index++ {
		child := children[index]
		if end := b.proofEnd(children, index); end >= 0 {
			inner, count := b.proofRuns(children[index+1:end+1], visit)
			rebuilt = append(rebuilt, b.storeProof(append([]string{child}, inner...), child))
			found += 1 + count
			index = end
			continue
		}
		visit(child)
		rebuilt = append(rebuilt, child)
	}
	return rebuilt, found
}

// proofEnd is the index of the sibling whose end mark closes the proof a heading at start opens, or -1.
func (b *builder) proofEnd(children []string, start int) int {
	first := b.node(children[start])
	if first.Type != "paragraph" || !proofOpening(first.Content) {
		return -1
	}
	for index := start; index < len(children) && index-start < maxProofParagraphs; index++ {
		node := b.node(children[index])
		if !proofSiblings[node.Type] || (index > start && runInHeading(node)) {
			return -1
		}
		// A proof headed inside this one ends first; the search goes on after its mark.
		if index > start && node.Type == "paragraph" && proofOpening(node.Content) {
			inner := b.proofEnd(children, index)
			if inner < 0 {
				return -1
			}
			index = inner
			continue
		}
		if node.Type == "paragraph" && b.endsWithMark(node.Content) {
			return index
		}
	}
	return -1
}

// runInHeading: the paragraph opens with a sectioning heading set run-in. A heading that declares a proof
// (\paragraph{\bf Proof.}) opens one (papers4/1041; the author, 2026-11-14), but no proof runs across a later one:
// that heading belongs to its section. The heading's own paragraph carries its title's span count (withTitle); the
// paragraphs after it share its semantics without one and are ordinary (papers2/0232, whose subsections are run-in).
func runInHeading(node *Node) bool {
	return node.Semantics != nil && node.Semantics.TitleSpans != nil && node.Semantics.KindIs("heading")
}

func (b *builder) storeProof(members []string, first string) string {
	id := b.uid("inferred_proof", first)
	b.store(id, "proof", slices.Clone(members), "main/inferred_proof:"+first)
	return id
}

// proofOpening: the paragraph's leading run of one style (a cross-reference inside it counts as part of it)
// reads as a proof heading, and that style is bold, italic, slanted or small capitals. The heading may be the
// whole paragraph (a display follows), and its colon may sit just after the styled run ({\em Proof of
// Lemma~\ref{x}}:).
func proofOpening(content []*Span) bool {
	var heading strings.Builder
	style := (*Style)(nil)
	for _, span := range content {
		if span.Type == "reference" && style != nil {
			heading.WriteString("X")
			continue
		}
		if span.Type != "text" || (style != nil && !sameFace(span.Style, style)) {
			heading.WriteString(trailingStop(heading.String(), span))
			break
		}
		style = span.Style
		heading.WriteString(textOf(span.Text))
	}
	return style != nil && emphasized(style) && proofHeading.MatchString(heading.String())
}

// trailingStop is the "." or ":" opening the text after a heading run that has none of its own.
func trailingStop(heading string, span *Span) string {
	const blank = " \u00a0"
	trimmed := strings.TrimRight(heading, blank)
	if span.Type != "text" || strings.HasSuffix(trimmed, ".") || strings.HasSuffix(trimmed, ":") {
		return ""
	}
	text := strings.TrimLeft(textOf(span.Text), blank)
	if strings.HasPrefix(text, ".") || strings.HasPrefix(text, ":") {
		return text[:1]
	}
	return ""
}

func sameFace(a, b *Style) bool {
	return a != nil && b != nil && equalText(a.Series, b.Series) && equalText(a.Shape, b.Shape)
}

// equalText: both absent, or both the same text.
func equalText(a, b *string) bool {
	return (a == nil) == (b == nil) && textOf(a) == textOf(b)
}

func emphasized(style *Style) bool {
	series, shape := textOf(style.Series), textOf(style.Shape)
	return strings.Contains(series, "b") || shape == "it" || shape == "sl" || shape == "sc"
}

// endsWithMark: the paragraph's last item is a QED-like mark: a QED symbol, a text ending in one of the
// tombstone signs, a formula that is only one of them, or a small square rule.
func (b *builder) endsWithMark(content []*Span) bool {
	for _, span := range slices.Backward(content) {
		switch span.Type {
		case "symbol":
			return true
		case "text":
			text := strings.TrimRight(textOf(span.Text), "  \t")
			if text == "" {
				continue
			}
			last, _ := utf8.DecodeLastRuneInString(text)
			return strings.ContainsRune(qedMarks, last)
		case "math":
			return b.markFormula(span)
		case "rule":
			return squareRule(span)
		default:
			return false
		}
	}
	return false
}

var mathTokenText = regexp.MustCompile(`<(mi|mo|mtext)[^>]*>([^<]*)</(mi|mo|mtext)>`)
var mathTokens = regexp.MustCompile(`<(mi|mo|mn|mtext|ms|mspace|mglyph)\b`)

// markFormula: a formula whose only token is one tombstone sign ($\Box$, $\blacksquare$).
func (b *builder) markFormula(span *Span) bool {
	node, ok := b.nodes[textOf(span.Node)]
	if !ok {
		return false
	}
	mathml := textOf(node.MathML)
	tokens := mathTokens.FindAllString(mathml, -1)
	match := mathTokenText.FindStringSubmatch(mathml)
	if len(tokens) != 1 || match == nil {
		return false
	}
	text := strings.TrimSpace(match[2])
	return utf8.RuneCountInString(text) == 1 && strings.Contains(qedMarks, text)
}

// squareRule: a painted rule about as wide as high and no larger than a capital letter (\rule{1ex}{1ex}).
func squareRule(span *Span) bool {
	width, height, depth := float64(intOr(span.WidthSP)), float64(intOr(span.HeightSP)), float64(intOr(span.DepthSP))
	tall := height + depth
	return width > 0 && tall > 0 && width <= 12*65536 && tall <= 12*65536 && width <= 1.5*tall && tall <= 1.5*width
}

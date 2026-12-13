package typstsource

import (
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// ---- theorems and proofs ----

func (e *exporter) nodesOf(node *paperdoc.Node) []*paperdoc.Node {
	result := make([]*paperdoc.Node, len(node.Children))
	for index, id := range node.Children {
		result[index] = e.node(id)
	}
	return result
}

func (e *exporter) theorem(node *paperdoc.Node) string {
	if output, ok := e.beamerBlock(node); ok {
		return output
	}
	parts := e.nodesOf(node)
	index := slices.IndexFunc(parts, func(part *paperdoc.Node) bool {
		_, ok := e.theoremHead(node, e.headParagraph(part))
		return ok
	})
	if index < 0 {
		return e.children(node)
	}
	first, rest := parts[index], parts[index+1:]
	lead := e.headParagraph(first)
	head, _ := e.theoremHead(node, lead)
	if lead != first {
		// The head opens the first item of a list that opens the theorem: the list is the body, without the head.
		if e.headSkips == nil {
			e.headSkips = map[string]int{}
		}
		e.headSkips[lead.ID] = head.skip
		first, rest = nil, parts[index:]
	}
	label := e.elementLabel(node, head.number)
	// A run-in heading TeX set inside the theorem's first paragraph is printed before it.
	outputs := []string{}
	for _, part := range parts[:index] {
		if output := e.renderNode(part.ID); output != "" {
			outputs = append(outputs, output)
		}
	}
	outputs = append(outputs, e.theoremCall(node, first, rest, head, label))
	return strings.Join(outputs, "\n\n")
}

func (e *exporter) theoremCall(node, first *paperdoc.Node, rest []*paperdoc.Node, head theoremHead, label string) string {
	helper := e.theoremHelper(node, head)
	series := e.seriesFor(helper.kind)
	env := ""
	if node.Semantics != nil {
		env = ptrText(node.Semantics.Environment)
	}
	isRestated := env == "document" || (head.number != nil && series.seen(*head.number))
	directive := seriesDirective{}
	if head.number != nil && !isRestated {
		directive = series.next(*head.number)
	}
	lines := e.theoremDirectives(helper, directive)
	if label != "" && head.number != nil {
		e.labelNumbers[label] = *head.number
	}
	e.theoremDepth++
	body := e.uprightBody(helper.italic, func() string {
		return e.nested(func() string {
			parts := []string{}
			if text := e.theoremTargets(node, first, head, label); text != "" {
				parts = append(parts, text)
			}
			for _, child := range rest {
				if output := e.renderNode(child.ID); output != "" {
					parts = append(parts, output)
				}
			}
			return strings.Join(parts, "\n\n")
		})
	})
	e.theoremDepth--
	suffix := e.labelSuffix(label, head.number != nil, head.number)
	args := theoremArguments(head, directive, isRestated)
	// A restatement that carries a label is referred to: it needs a numbering to be referred to.
	if isRestated && head.number != nil && strings.Contains(suffix, "<") {
		args = append(args, "referable: true")
	}
	call := "#" + helper.name
	if len(args) > 0 {
		call += "(" + strings.Join(args, ", ") + ")"
	}
	lines = append(lines, call+"["+body+"]"+suffix)
	return strings.Join(lines, "\n")
}

// theoremTargets: the theorem's and its head paragraph's link targets at the body's start.
func (e *exporter) theoremTargets(node, first *paperdoc.Node, head theoremHead, label string) string {
	targets := e.labelsByTarget[node.ID]
	if first != nil {
		targets = slices.Concat(targets, e.labelsByTarget[first.ID])
	}
	text := e.anchorsOf(targets, label)
	if first != nil {
		text = joinPresent(" ", text, strip(e.inline(first.Content, first.ID, head.skip)))
	}
	return text
}

// uprightBody: a theorem helper sets its body in italics: the class's italics are not the
// author's markup.
func (e *exporter) uprightBody(active bool, render func() string) string {
	saved := e.upright
	e.upright = active || saved
	defer func() { e.upright = saved }()
	return render()
}

func theoremArguments(head theoremHead, directive seriesDirective, isRestated bool) []string {
	args := []string{}
	if head.lead != "" {
		args = append(args, "lead: "+typstString(head.lead))
	}
	if head.title != nil {
		args = append(args, "title: ["+*head.title+"]")
	}
	if head.number == nil {
		args = append(args, "number: none")
	}
	if directive.override != nil {
		args = append(args, "number: "+typstString(*directive.override))
	}
	// A restatement shows its theorem's number again without counting.
	if isRestated {
		args = append(args, "number: "+typstString(ptrText(head.number))+", restated: true")
	}
	return args
}

// elementLabel: the element's label: its own, or one set on a block inside it that prints
// its number.
func (e *exporter) elementLabel(node *paperdoc.Node, number *string) string {
	if own := e.ownLabel(node); own != "" {
		return own
	}
	found := ""
	e.walk(node.ID, func(inner *paperdoc.Node) {
		if found != "" || number == nil {
			return
		}
		for _, name := range e.labelsByTarget[inner.ID] {
			if e.labelNumber(name) == *number {
				found = name
				return
			}
		}
	})
	if found != "" {
		e.claimedLabels[found] = true
	}
	return found
}

// theoremHead is "Theorem 1.3 (Key)." as supplement, number, note, and the characters it
// takes.
type theoremHead struct {
	supplement string
	number     *string
	title      *string
	skip       int
	italic     bool
	// lead is what a head printing its number first opens with ("3.2."): the number as printed.
	lead string
	// end is the byte offset in the paragraph's text where the head ends, its trailing white space aside.
	end int
}

func (e *exporter) theoremHead(node, first *paperdoc.Node) (theoremHead, bool) {
	if first == nil || first.Type != "paragraph" {
		return theoremHead{}, false
	}
	text := marked(first)
	if node.Semantics != nil && node.Semantics.PrintedHead != nil {
		return e.printedTheoremHead(node, first, text, *node.Semantics.PrintedHead)
	}
	return e.derivedTheoremHead(node, first, text)
}

// printedTheoremHead is the head the collector saw the theorem print (the head switch, collector step 7): none for a
// head observed empty; where the paragraph opens with it, its name, number and note as the head pattern reads them in
// it, past an ornament ("▶"), and the body after it. The derived head stands where it ends where the printed one does
// (the same head), and where the paragraph does not open with the printed head (another part of the theorem, a head
// the text cannot place): a disagreement is reported by the reconcile stage (collector.printed_theorem_head).
func (e *exporter) printedTheoremHead(node, first *paperdoc.Node, text, printed string) (theoremHead, bool) {
	if printed == "" {
		return e.derivedOrTranslatedHead(node, first, text)
	}
	derived, derivedOK := e.derivedTheoremHead(node, first, text)
	start, end, found := paperdoc.PrintedHeadSpan(text, printed, []rune(marker)[0])
	if !found || (derivedOK && derived.end == end) {
		return derived, derivedOK
	}
	return e.printedPatternHead(node, first, text, printed, start, end, derived, derivedOK)
}

// derivedOrTranslatedHead is the head of a theorem the collector observed with no printed head.
func (e *exporter) derivedOrTranslatedHead(node, first *paperdoc.Node, text string) (theoremHead, bool) {
	// A translated name (beamer's deftranslation) set as a lone word paragraph is read as the head.
	if match := translatedHeadMatch(node, text, ptrText(node.Semantics.Title)); match != nil && node.Semantics.Title != nil {
		return e.headFromMatch(first, text, match), true
	}
	if match := e.bodyTextHeadMatch(node, text); match != nil {
		return e.headFromMatch(first, text, match), true
	}
	return theoremHead{}, false
}

// printedPatternHead reads the head pattern inside a printed head span that disagrees with the derived head.
func (e *exporter) printedPatternHead(node, first *paperdoc.Node, text, printed string, start, end int,
	derived theoremHead, derivedOK bool) (theoremHead, bool) {
	open := start + paperdoc.HeadOrnamentEnd(text[start:end])
	window := text[open:end]
	title := printedHeadTitle(node, window)
	match, lead := resolveHeadMatch(title, window)
	if title == "" || match == nil {
		return e.unmatchedPrintedHead(node, first, text, printed, start, end, title, derived, derivedOK)
	}
	for index := range match {
		if match[index] >= 0 {
			match[index] += open
		}
	}
	match[1] = headBody(text, end)
	result := e.headFromMatch(first, text, match)
	result.lead = lead
	return result, true
}

// printedHeadTitle is the recorded name, else the printed window's first word.
func printedHeadTitle(node *paperdoc.Node, window string) string {
	if node.Semantics != nil {
		if title := ptrText(node.Semantics.Title); title != "" {
			return title
		}
	}
	title, _ := theoremWord(window)
	return title
}

// resolveHeadMatch reads the head pattern for title, falling back to its first word or its leading number.
func resolveHeadMatch(title, window string) ([]int, string) {
	match := paperdoc.TheoremHeadPattern(title).FindStringSubmatchIndex(window)
	if word, ok := theoremWord(window); match == nil && ok && word != title {
		// The recorded name is longer than the printed one (an environment's own name after the printed word).
		match = paperdoc.TheoremHeadPattern(word).FindStringSubmatchIndex(window)
	}
	if match == nil && title != "" {
		return numberFirstMatch(title, window)
	}
	return match, ""
}

// unmatchedPrintedHead is the head when no pattern reads the printed span: a printed name head for an
// unnumbered theorem, else the derived head.
func (e *exporter) unmatchedPrintedHead(node, first *paperdoc.Node, text, printed string, start, end int,
	title string, derived theoremHead, derivedOK bool) (theoremHead, bool) {
	if !derivedOK && title != "" && node.Semantics != nil && node.Semantics.Numbered != nil && !*node.Semantics.Numbered {
		return e.printedNameHead(first, text, printed, start, end), true
	}
	return derived, derivedOK
}

// headBody is where the head's body starts: past the white space after end.
func headBody(text string, end int) int {
	return end + len(text[end:]) - len(strings.TrimLeft(text[end:], " \t\n\v\f\r"))
}

// printedNameHead is the head of an unnumbered theorem whose name holds math ("Well ordering property of N."): the
// name's pattern cannot read the formula in the paragraph's text, so the head is the printed span itself, its closing
// full stop dropped, the supplement the printed name.
func (e *exporter) printedNameHead(first *paperdoc.Node, text, printed string, start, end int) theoremHead {
	body := end + len(text[end:]) - len(strings.TrimLeft(text[end:], " \t\n\v\f\r"))
	head := e.headFromMatch(first, text, []int{start, body, start, end, -1, -1, -1, -1, -1, -1})
	head.supplement = strings.TrimSuffix(strings.Join(strings.Fields(printed), " "), ".")
	return head
}

// numberFirstMatch reads a head printing its number first as a TheoremHeadPattern match (title group 1, number group 2,
// the note groups) and the head's opening as printed (the number with its punctuation, "3.2.").
func numberFirstMatch(title, text string) ([]int, string) {
	found := paperdoc.NumberFirstHeadPattern(title).FindStringSubmatchIndex(text)
	if found == nil {
		return nil, ""
	}
	lead := strings.TrimSpace(text[found[2]:found[4]])
	return []int{found[0], found[1], found[4], found[5], found[2], found[3], found[6], found[7], found[8], found[9]}, lead
}

// headParagraph is the paragraph a theorem's head opens in: the part itself, or the first paragraph of the first item
// of a list (the head TeX prints with the list's first label).
func (e *exporter) headParagraph(part *paperdoc.Node) *paperdoc.Node {
	if part == nil || (part.Type != "ordered_list" && part.Type != "unordered_list" && part.Type != "description_list") || len(part.Children) == 0 {
		return part
	}
	item := e.node(part.Children[0])
	if item.Type != "list_item" || len(item.Children) == 0 {
		return part
	}
	if inner := e.node(item.Children[0]); inner.Type == "paragraph" {
		return inner
	}
	return part
}

// theoremTitle is the theorem's recorded name, else the first word of text (theoremWord).
func theoremTitle(node *paperdoc.Node, text string) (string, bool) {
	if node.Semantics != nil && node.Semantics.Title != nil {
		return *node.Semantics.Title, true
	}
	return theoremWord(text)
}

// derivedTheoremHead (frozen legacy reading, for theorems without a printed head): the head pattern on the
// paragraph's text with the theorem's name or its first word.
func (e *exporter) derivedTheoremHead(node, first *paperdoc.Node, text string) (theoremHead, bool) {
	title, ok := theoremTitle(node, text)
	if !ok {
		return theoremHead{}, false
	}
	match := paperdoc.TheoremHeadPattern(title).FindStringSubmatchIndex(text)
	if match == nil {
		match = translatedHeadMatch(node, text, title)
	}
	if match == nil {
		return theoremHead{}, false
	}
	return e.headFromMatch(first, text, match), true
}

// translatedHeadMatch reads the head of a theorem whose printed name is not its recorded one (beamer's
// deftranslation: "Esempio (Note)" for example "Example"): only a paragraph that is the head alone, its first word
// and an optional note, so a body paragraph is never taken for a head.
func translatedHeadMatch(node *paperdoc.Node, text, title string) []int {
	word, ok := theoremWord(text)
	if !ok || word == title || len(strings.Fields(word)) > 2 || node.Semantics == nil || node.Semantics.BeamerBlock != nil {
		return nil
	}
	match := paperdoc.TheoremHeadPattern(word).FindStringSubmatchIndex(text)
	if match == nil || match[4] >= 0 || strings.TrimSpace(text[match[1]:]) != "" ||
		strings.HasSuffix(strings.TrimSpace(text[:match[1]]), ".") {
		return nil
	}
	return match
}

// headFromMatch is the head a head-pattern match in the paragraph's text reads: its groups and the characters it
// takes (match[1]).
func (e *exporter) headFromMatch(first *paperdoc.Node, text string, match []int) theoremHead {
	head := theoremHead{supplement: text[match[2]:match[3]], skip: runeOffset(text, match[1]),
		end: len(strings.TrimRight(text[:match[1]], " \t\n\v\f\r"))}
	if match[4] >= 0 {
		number := text[match[4]:match[5]]
		head.number = &number
	}
	group := 3
	if match[6] < 0 {
		group = 4
	}
	if start := match[2*group]; start >= 0 {
		noted := text[start:match[2*group+1]]
		spans := takeText(dropText(first.Content, runeOffset(text, start)), size(noted))
		titled := strip(e.inline(spans, first.ID, 0))
		head.title = &titled
	}
	for _, span := range first.Content {
		if span.Type == "text" && span.Style != nil {
			shape := ptrText(span.Style.Shape)
			head.italic = head.italic || shape == "it" || shape == "sl"
		}
	}
	return head
}

// theoremWord is text[/\A\s*(\p{L}[\p{L} ]*?)(?=\s+[\dA-Z]|\s*[.(]|\z)/, 1].
func theoremWord(text string) (string, bool) {
	runes := []rune(text)
	start := leadingSpace(runes)
	if start >= len(runes) || !unicode.IsLetter(runes[start]) {
		return "", false
	}
	for end := start + 1; ; end++ {
		if theoremWordEnds(runes, end) {
			return string(runes[start:end]), true
		}
		if end >= len(runes) || !(unicode.IsLetter(runes[end]) || runes[end] == ' ') {
			return "", false
		}
	}
}

func theoremWordEnds(runes []rune, at int) bool {
	if at == len(runes) {
		return true
	}
	spaces := at
	for spaces < len(runes) && isSpace(runes[spaces]) {
		spaces++
	}
	if spaces == len(runes) {
		return false
	}
	next := runes[spaces]
	if spaces > at && (isDigit(next) || (next >= 'A' && next <= 'Z')) {
		return true
	}
	return next == '.' || next == '('
}

func counterKey(s *paperdoc.Semantics) string {
	if s == nil || s.Counter == nil {
		return "\x00nil"
	}
	return *s.Counter
}

// theoremCounter: environments sharing a LaTeX counter register share a kind; a thm-restate
// restatement (set under a dummy counter) joins the kind of its counter's name.
func (e *exporter) theoremCounter(semantics *paperdoc.Semantics) (string, bool) {
	if !e.registersReady {
		e.counterRegister = map[string]string{}
		for _, id := range e.sortedIDs() {
			own := e.node(id).Semantics
			if own == nil || !own.KindIs("theorem") || slices.Contains(restated, ptrText(own.Environment)) {
				continue
			}
			key := counterKey(own)
			if _, has := e.counterRegister[key]; !has {
				if reg, ok := semanticsCounterRegister(own); ok {
					e.counterRegister[key] = reg
				}
			}
		}
		e.registersReady = true
	}
	if semantics == nil {
		return "", false
	}
	if slices.Contains(restated, ptrText(semantics.Environment)) {
		if found, ok := e.counterRegister[counterKey(semantics)]; ok {
			return found, true
		}
		return semanticsCounterRegister(semantics)
	}
	if reg, ok := semanticsCounterRegister(semantics); ok {
		return reg, true
	}
	if semantics.Counter != nil {
		return *semantics.Counter, true
	}
	return "", false
}

// helper is a theorem helper: one Typst name per environment, supplement and kind.
type helper struct {
	key        string
	name       string
	kind       string
	supplement string
	italic     bool
	defined    bool
	used       bool
}

func (e *exporter) theoremHelper(node *paperdoc.Node, head theoremHead) *helper {
	semantics := node.Semantics
	kind := "ltd-thm-" + downcase(head.supplement)
	if counter, ok := e.theoremCounter(semantics); ok {
		kind = "ltd-thm-" + counter
	}
	var env *string
	if semantics != nil {
		env = semantics.Environment
		if slices.Contains(restated, ptrText(semantics.Environment)) {
			env = semantics.Counter
		}
	}
	name := head.supplement
	if env != nil {
		name = *env
	}
	name = nonIdentifier.ReplaceAllString(downcase(name), "")
	if slices.Contains(reserved, name) || name == "" || isDigit([]rune(name)[0]) {
		name = "env-" + name
	}
	key := name + "\x00" + head.supplement + "\x00" + kind
	for _, existing := range e.theoremKinds {
		if existing.key == key {
			return existing
		}
	}
	created := e.newHelper(key, name, kind, head)
	e.theoremKinds = append(e.theoremKinds, created)
	return created
}

func (e *exporter) newHelper(key, name, kind string, head theoremHead) *helper {
	taken := []string{}
	for _, existing := range e.theoremKinds {
		taken = append(taken, existing.name)
	}
	base := name
	for suffix := 2; slices.Contains(taken, name); suffix++ {
		name = fmt.Sprintf("%s%d", base, suffix)
	}
	return &helper{key: key, name: name, kind: kind, supplement: head.supplement, italic: head.italic}
}

// theoremDirectives: a helper is defined where it is first used, and every helper of a kind
// again where the kind's numbering pattern changes: environments sharing a LaTeX counter
// share it.
func (e *exporter) theoremDirectives(current *helper, directive seriesDirective) []string {
	kind := current.kind
	reset := ""
	if directive.mode != nil {
		e.kindNumbering[kind] = e.seriesFor(kind).numbering(*directive.mode)
		if directive.mode.kind == "sectioned" {
			reset = e.resetBySection("counter(figure.where(kind: " + typstString(kind) + "))")
		}
		for _, other := range e.theoremKinds {
			if other.kind == kind {
				other.defined = false
			}
		}
	}
	lines := []string{}
	for _, other := range e.theoremKinds {
		if other.kind == kind && !other.defined && (other == current || other.used) {
			lines = append(lines, e.scoped(e.theoremDefinition(other)))
		}
	}
	current.used = true
	if reset != "" {
		lines = append(lines, reset)
	}
	if directive.update != nil {
		lines = append(lines, "#counter(figure.where(kind: "+typstString(kind)+")).update("+directive.update.String()+")")
	}
	return lines
}

func (e *exporter) theoremDefinition(current *helper) string {
	current.defined = true
	style := ", body-style: it => it"
	if current.italic {
		style = ""
	}
	numbering, ok := e.kindNumbering[current.kind]
	if !ok {
		numbering = `"1"`
	}
	return "#let " + current.name + " = ltd-theorem(" + typstString(current.kind) + ", [" + escape(current.supplement) + "], " +
		"numbering: " + numbering + style + ")"
}

func (e *exporter) nestedList(render func() []string) []string {
	e.scopeDepth++
	defer func() { e.scopeDepth-- }()
	return render()
}

// ---- lists ----

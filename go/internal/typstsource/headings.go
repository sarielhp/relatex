package typstsource

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// Headings of the source-faithful writer (TypstSourceHeadings): which blocks are headings,
// their levels and numbers, and how references print them.

// probe is TypstSourceHeadings::PROBE: verification only (typst eval --input ltd-probe=1):
// each label's rendered number, as a reference prints it.
const probe = `#let ltd-probe(name) = if sys.inputs.at("ltd-probe", default: none) != none {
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
	texSpace      = regexp.MustCompile(`\\[,;: ]|~|\x{00A0}`)
	appendixStart = regexp.MustCompile(`\A[ \t\n\v\f\r]*Appendix[ \t\n\v\f\r]`)
	hasDigit      = regexp.MustCompile(`[0-9]`)
	labelParts    = regexp.MustCompile(`[. ]`)
	trailingStop  = regexp.MustCompile(`\\?\.\z`)
)

// headMatch is a match of HEAD_NUMBER: \A\s*(?:Appendix\s+)?(NUMERAL(?:\.NUMERAL)*)([.:])?
// (?=\s|\p{Lu}|\z)\s*, with NUMERAL (?:\d+|[IVXLC]+|[A-Za-z]). Offsets are characters.
type headMatch struct {
	end       int
	number    string
	separator string
	hasSep    bool
}

// matchHead runs the pattern with Ruby's backtracking order; levels bounds the numeral
// chain's parts (0: unbounded).
func matchHead(text string, levels int) (headMatch, bool) {
	runes := []rune(text)
	start := leadingSpace(runes)
	starts := []int{}
	if strings.HasPrefix(string(runes[start:]), "Appendix") {
		after := start + len("Appendix")
		spaces := after
		for spaces < len(runes) && isSpace(runes[spaces]) {
			spaces++
		}
		if spaces > after {
			starts = append(starts, spaces)
		}
	}
	starts = append(starts, start)
	for _, chainStart := range starts {
		if match, ok := matchChain(runes, chainStart, levels); ok {
			return match, true
		}
	}
	return headMatch{}, false
}

func matchChain(runes []rune, start, levels int) (headMatch, bool) {
	for _, end := range chainEnds(runes, start, 1, levels) {
		separators := []int{}
		if end < len(runes) && (runes[end] == '.' || runes[end] == ':') {
			separators = append(separators, end+1)
		}
		separators = append(separators, end)
		for _, after := range separators {
			if after < len(runes) && !isSpace(runes[after]) && !unicode.IsUpper(runes[after]) {
				continue
			}
			final := after
			for final < len(runes) && isSpace(runes[final]) {
				final++
			}
			match := headMatch{end: final, number: string(runes[start:end]), hasSep: after > end}
			if match.hasSep {
				match.separator = string(runes[end])
			}
			return match, true
		}
	}
	return headMatch{}, false
}

// chainEnds: the ends of NUMERAL(?:\.NUMERAL)* from start, in preference order.
func chainEnds(runes []rune, start, parts, levels int) []int {
	ends := []int{}
	for _, end := range numeralEnds(runes, start) {
		if (levels == 0 || parts < levels) && end < len(runes) && runes[end] == '.' {
			ends = append(ends, chainEnds(runes, end+1, parts+1, levels)...)
		}
		ends = append(ends, end)
	}
	return ends
}

// numeralEnds: the ends of NUMERAL at start, in preference order (\d+, then [IVXLC]+, then
// one letter).
func numeralEnds(runes []rune, start int) []int {
	ends := []int{}
	run := func(test func(rune) bool) {
		end := start
		for end < len(runes) && test(runes[end]) {
			end++
		}
		for ; end > start; end-- {
			ends = append(ends, end)
		}
	}
	run(isDigit)
	run(func(char rune) bool { return strings.ContainsRune("IVXLC", char) })
	if start < len(runes) && (runes[start] >= 'A' && runes[start] <= 'Z' || runes[start] >= 'a' && runes[start] <= 'z') {
		ends = append(ends, start+1)
	}
	return ends
}

// headingInfo is a heading's level, printed number and where its title starts.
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
func (e *exporter) planHeadings() map[string]headingDirective {
	e.headingInfo = map[string]*headingInfo{}
	order := []string{}
	e.walk(e.document.Root, func(node *paperdoc.Node) {
		if info := e.headingOf(node); info != nil {
			e.headingInfo[node.ID] = info
			order = append(order, node.ID)
		}
	})
	entries := make([]headingEntry, len(order))
	for index, id := range order {
		info := e.headingInfo[id]
		entries[index] = headingEntry{level: info.level, printed: info.printed, prefix: info.prefix}
	}
	plan := planHeadings(entries)
	result := map[string]headingDirective{}
	for index, id := range order {
		result[id] = plan[index]
	}
	return result
}

func (e *exporter) walk(id string, visit func(*paperdoc.Node)) {
	node := e.node(id)
	visit(node)
	for _, child := range node.Children {
		e.walk(child, visit)
	}
}

func (e *exporter) headingOf(node *paperdoc.Node) *headingInfo {
	runin := (node.Semantics != nil && node.Semantics.Runin != nil && *node.Semantics.Runin) || e.strayHeading(node)
	if !e.headingBlock(node, runin) {
		return nil
	}
	text := marked(node)
	levels := 0
	if node.Semantics != nil && node.Semantics.Level != nil {
		levels = int(*node.Semantics.Level)
	}
	match, matched := matchHead(text, levels)
	if levels < 0 {
		matched = false
	}
	var number *string
	if printed, observed := e.printedHeadingNumber(node); observed {
		number = printedHeadNumber(printed, match, matched)
	} else if matched {
		number = e.headingNumber(node, match)
	}
	info := &headingInfo{level: e.headingLevel(node, number), number: number, runin: runin}
	info.skip = size(lead(text))
	if number != nil {
		printed := *number + match.separator
		info.printed = &printed
		info.skip = match.end
		if appendixStart.MatchString(string([]rune(text)[:match.end])) {
			info.prefix = "Appendix "
		}
	}
	info.titleEnd = size(text)
	if runin {
		info.titleEnd = e.runinTitleEnd(node, text, info.skip)
	}
	return info
}

// headingBlock: lines before the first section the reading typed as headings (affiliations)
// are front matter. When the collector recorded the paper's sectioning commands, only those
// are headings; a class that prints its title block inside the first section's context
// (AASTeX) leaves several heading blocks on one heading, of which the last is the heading.
func (e *exporter) headingBlock(node *paperdoc.Node, runin bool) bool {
	if node.Type != "heading" {
		return node.Type == "paragraph" && runin
	}
	if slices.Contains(e.frontBlocks, node.ID) {
		return false
	}
	if !e.sectioningKnown() {
		return true
	}
	if !e.headingSemantics(node) {
		return false
	}
	entity, hasEntity := semanticsEntity(node.Semantics)
	return !hasEntity || e.lastHeadingBlock(entity) == node.ID
}

func (e *exporter) sectioningKnown() bool {
	if e.sectioning == nil {
		known := false
		for _, id := range e.sortedIDs() {
			node := e.node(id)
			known = known || (node.Semantics != nil && node.Semantics.KindIs("heading"))
		}
		e.sectioning = &known
	}
	return *e.sectioning
}

func (e *exporter) lastHeadingBlock(entity string) string {
	if e.lastHeadings == nil {
		e.lastHeadings = map[string]string{}
		for _, id := range e.document.BlockOrder {
			node := e.node(id)
			if found, ok := semanticsEntity(node.Semantics); node.Type == "heading" && ok {
				e.lastHeadings[found] = id
			}
		}
	}
	return e.lastHeadings[entity]
}

func (e *exporter) parentOf(node *paperdoc.Node) *paperdoc.Node {
	parent, ok := e.parents[node.ID]
	if !ok {
		return nil
	}
	return e.nodes[parent]
}

func (e *exporter) headingSemantics(node *paperdoc.Node) bool {
	if node.Semantics != nil && node.Semantics.KindIs("heading") {
		return true
	}
	parent := e.parentOf(node)
	return parent != nil && parent.Semantics != nil && parent.Semantics.KindIs("heading")
}

// strayHeading: amsart sets a run-in heading followed by a theorem inside the theorem's first
// paragraph: a short, partly bold, numbered paragraph ahead of the theorem's head.
func (e *exporter) strayHeading(node *paperdoc.Node) bool {
	parent := e.parentOf(node)
	if node.Type != "paragraph" || parent == nil || parent.Type != "theorem" {
		return false
	}
	if len(parent.Children) == 0 || parent.Children[0] != node.ID {
		return false
	}
	if _, ok := e.theoremHead(parent, node); ok {
		return false
	}
	bold := false
	for _, span := range node.Content {
		if span.Type != "text" {
			return false
		}
		bold = bold || (span.Style != nil && strings.HasPrefix(ptrText(span.Style.Series), "b"))
	}
	text := plain(node)
	_, numbered := matchHead(text, 0)
	return bold && size(text) < 120 && numbered
}

// printedHeadingNumber is the number the collector saw the heading print (the semantics' printed_number of the
// heading or of the section it opens: the heading-number switch, collector step 7), "" for a heading observed
// unnumbered; false where the probe did not observe it, and the text is read with headingNumber, the frozen legacy
// reading.
func (e *exporter) printedHeadingNumber(node *paperdoc.Node) (string, bool) {
	for _, owner := range []*paperdoc.Node{node, e.parentOf(node)} {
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
func printedHeadNumber(printed string, match headMatch, matched bool) *string {
	if _, ok := parseNumber(printed); !ok || !matched || match.number != printed {
		return nil
	}
	return &printed
}

// headingNumber (frozen legacy reading, for headings without a printed number): a leading numeral is the heading's
// number when it has a digit, a dot after it, or a label that prints it ("A Note" is a title, "A. Proofs" a
// numbered appendix).
func (e *exporter) headingNumber(node *paperdoc.Node, match headMatch) *string {
	candidate := match.number
	if _, ok := parseNumber(candidate); !ok {
		return nil
	}
	labelled := false
	for _, name := range e.labelsByTarget[node.ID] {
		labelled = labelled || e.labelNumber(name) == candidate
	}
	if hasDigit.MatchString(candidate) || match.hasSep || labelled {
		return &candidate
	}
	return nil
}

func (e *exporter) headingLevel(node *paperdoc.Node, number *string) int {
	if node.Semantics != nil && node.Semantics.Level != nil {
		return int(*node.Semantics.Level)
	}
	if parent := e.parentOf(node); parent != nil && parent.Semantics != nil && parent.Semantics.Level != nil {
		return int(*parent.Semantics.Level)
	}
	if number != nil {
		return len(rubySplit(*number))
	}
	return 1
}

// runinTitleEnd: a run-in heading's title ends where its bold run ends, or at its first full
// stop.
func (e *exporter) runinTitleEnd(node *paperdoc.Node, text string, skip int) int {
	bold := 0
	for _, span := range node.Content {
		if span.Type != "text" || span.Style == nil || !strings.HasPrefix(ptrText(span.Style.Series), "b") {
			break
		}
		bold += size(ptrText(span.Text))
	}
	if bold > skip {
		return bold
	}
	runes := []rune(text)
	for at := skip; at < len(runes); at++ {
		if runes[at] == '.' && (at+1 == len(runes) || isSpace(runes[at+1])) {
			return at + 1
		}
	}
	return len(runes)
}

func (e *exporter) heading(node *paperdoc.Node) string {
	info := e.headingInfo[node.ID]
	directive := e.headingPlan[node.ID]
	lines := e.headingDirectives(directive)
	if info.level == 1 {
		e.sectionReset(info)
	}
	label := e.ownLabel(node)
	if label != "" && info.number != nil {
		e.recordHeadingReference(info, label)
	}
	lines = append(lines, e.headingLine(info, directive, e.headingTitle(node, info), label))
	// The heading's other labels (\label{sec:a}\label{sec:b}) follow it as link targets.
	if anchors := e.anchors(node); anchors != "" {
		lines = append(lines, anchors)
	}
	if info.runin {
		if rest := strip(e.inline(node.Content, node.ID, info.titleEnd)); rest != "" {
			lines = append(lines, protectStart(rest))
		}
	}
	return strings.Join(lines, "\n")
}

func (e *exporter) headingDirectives(directive headingDirective) []string {
	lines := []string{}
	if directive.numbering != "" {
		lines = append(lines, e.scoped("#set heading(numbering: "+directive.numbering+")"))
		segment := "main"
		if directive.hasSegment {
			segment = directive.segment
		}
		e.segment = &segment
		lines = append(lines, "#ltd-segment.update("+typstString(segment)+")")
	}
	if directive.update != nil {
		values := make([]string, len(directive.update))
		for index, item := range directive.update {
			values[index] = item.String()
		}
		lines = append(lines, "#counter(heading).update(("+strings.Join(values, ", ")+",))")
	}
	return lines
}

// headingTitle: the class's heading style (bold, small caps) and printed full stop are not
// the author's.
func (e *exporter) headingTitle(node *paperdoc.Node, info *headingInfo) string {
	spans := takeText(dropText(node.Content, info.skip), info.titleEnd-info.skip)
	unstyled := make([]*paperdoc.Span, len(spans))
	for index, span := range spans {
		copied := *span
		copied.Style = nil
		unstyled[index] = &copied
	}
	return trailingStop.ReplaceAllString(strip(e.inline(unstyled, node.ID, 0)), "")
}

func (e *exporter) headingLine(info *headingInfo, directive headingDirective, title, label string) string {
	if directive.shifted != nil && info.printed != nil {
		return e.shiftedHeadingLine(info, directive, title, label)
	}
	if directive.unnumbered && e.headingNumberingActive() {
		return fmt.Sprintf("#heading(level: %d, numbering: none)[%s]%s", info.level, title, e.labelSuffix(label, false, nil))
	}
	return strings.Repeat("=", info.level) + " " + title + e.labelSuffix(label, e.headingLabel(label, info), nil)
}

// shiftedHeadingLine is a heading whose printed number ends in 0 (a section set with
// \setcounter{section}{-1}). Typst's heading counter cannot be negative, so the heading carries
// the number LaTeX printed as its own numbering, and the counter is set to the printed values
// right after it: what follows (equation 0.1, the next section 1) counts from them. A
// reference to it prints the same number.
func (e *exporter) shiftedHeadingLine(info *headingInfo, directive headingDirective, title, label string) string {
	printed := strip(*info.printed)
	values := make([]string, len(directive.shifted))
	for index, item := range directive.shifted {
		values[index] = item.String()
	}
	line := fmt.Sprintf("#heading(level: %d, numbering: _ => %s)[%s]", info.level, typstString(printed), title)
	suffix := e.labelSuffix(label, e.headingLabel(label, info), nil)
	if suffix != "" {
		e.shiftedLabels[e.labels[label]] = typstString(printed)
	}
	return line + suffix + "\n#counter(heading).update((" + strings.Join(values, ", ") + ",))"
}

// headingLabel: a heading's \ref may print more than the heading (REVTeX's II A for A.), but
// its last numeral is the heading's own; a label that ends otherwise belongs to something
// else.
func (e *exporter) headingLabel(label string, info *headingInfo) bool {
	if label == "" || info.number == nil {
		return true
	}
	latex := texSpace.ReplaceAllString(e.labelNumber(label), " ")
	parts := []string{}
	for _, part := range labelParts.Split(latex, -1) {
		if part != "" {
			parts = append(parts, part)
		}
	}
	own := rubySplit(*info.number)
	if len(parts) == 0 || len(own) == 0 {
		return len(parts) == 0 && len(own) == 0
	}
	return parts[len(parts)-1] == own[len(own)-1]
}

// recordHeadingReference: the \ref form of a labelled heading, per level and segment: a
// leading word (elsarticle's "Appendix A"), numerals and separators.
func (e *exporter) recordHeadingReference(info *headingInfo, label string) {
	latex := strip(squeeze(texSpace.ReplaceAllString(e.labelNumber(label), " "), ' '))
	word := referenceWord(latex)
	tokens := splitKeeping(strings.TrimPrefix(latex, word))
	parts := []formatPart{}
	unknown := false
	for index := 0; index < len(tokens); index += 2 {
		found, ok := parseComponent(tokens[index])
		if index == 0 {
			found = e.romanLetter(found, tokens[0])
		}
		unknown = unknown || !ok
		part := formatPart{kind: found.kind}
		if index+1 < len(tokens) {
			separator := tokens[index+1]
			part.separator = &separator
		}
		parts = append(parts, part)
	}
	e.labelNumbers[label] = latex
	if latex == "" {
		e.labelNumbers[label] = *info.number
	}
	if unknown || len(parts) > info.level {
		return
	}
	segment := "main"
	if e.segment != nil {
		segment = *e.segment
	}
	key := headingKey{info.level, segment}
	if _, ok := e.headingFormats[key]; !ok {
		e.headingFormats[key] = headingFormat{prefix: word, parts: parts, rooted: e.topSection != nil}
	}
}

// romanLetter: the first numeral of a reference to a roman section, V among I to IV, is roman.
func (e *exporter) romanLetter(found component, text string) component {
	if found.kind != upper || !e.sectionIsRoman() {
		return found
	}
	if numeral := romanValue(text); numeral.valid && numeral.equal(e.topSection.value) {
		return component{value: numeral, kind: roman}
	}
	return found
}

// referenceWord is latex[/\A((?![IVXLC]+\s)\p{L}{2,}\s+)(?=\S)/, 1].
func referenceWord(latex string) string {
	runes := []rune(latex)
	romans := 0
	for romans < len(runes) && strings.ContainsRune("IVXLC", runes[romans]) {
		romans++
	}
	if romans > 0 && romans < len(runes) && isSpace(runes[romans]) {
		return ""
	}
	letters := 0
	for letters < len(runes) && unicode.IsLetter(runes[letters]) {
		letters++
	}
	spaces := letters
	for spaces < len(runes) && isSpace(runes[spaces]) {
		spaces++
	}
	if letters < 2 || spaces == letters || spaces == len(runes) {
		return ""
	}
	return string(runes[:spaces])
}

// splitKeeping is String#split(/([. ])/): the separators kept, trailing empty fields dropped.
func splitKeeping(text string) []string {
	tokens := []string{}
	current := []rune{}
	for _, char := range text {
		if char == '.' || char == ' ' {
			tokens = append(tokens, string(current), string(char))
			current = []rune{}
			continue
		}
		current = append(current, char)
	}
	tokens = append(tokens, string(current))
	for len(tokens) > 0 && tokens[len(tokens)-1] == "" {
		tokens = tokens[:len(tokens)-1]
	}
	return tokens
}

func (e *exporter) headingNumberingActive() bool {
	for _, directive := range e.headingPlan {
		if directive.numbering != "" {
			return true
		}
	}
	return false
}

// sectionReset: a new top-level section: section-relative series start again.
func (e *exporter) sectionReset(info *headingInfo) {
	e.currentSection = info.number
	e.topSection = e.resolveTopSection(info.number)
	e.equations.setSection(info.number)
	e.equations.romanSection = e.sectionIsRoman()
	for _, kind := range e.seriesOrder {
		e.series[kind].setSection(info.number)
		e.series[kind].romanSection = e.sectionIsRoman()
	}
}

// resolveTopSection parses a top-level heading's printed number, reading a lone V, X, L or C that follows
// the previous roman section as roman (planHeadings does the same for the counter).
func (e *exporter) resolveTopSection(printed *string) *component {
	if printed == nil {
		return nil
	}
	components, ok := parseNumber(trailingDot.ReplaceAllString(*printed, ""))
	if !ok {
		return nil
	}
	first := romanContinued(components, e.topSection)[0]
	return &first
}

func (e *exporter) sectionIsRoman() bool { return e.topSection != nil && e.topSection.kind == roman }

// headingReferences: how a reference prints a heading's number: LaTeX's \ref form, else the
// heading's own number without its prefix and trailing dot or colon.
func (e *exporter) headingReferences() string {
	keys := make([]headingKey, 0, len(e.headingFormats))
	for key := range e.headingFormats {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(a, b int) bool {
		if keys[a].segment != keys[b].segment {
			return keys[a].segment < keys[b].segment
		}
		return keys[a].level < keys[b].level
	})
	cases := []string{}
	if len(e.shiftedLabels) > 0 {
		// A heading printed with a 0 carries its own number (shiftedHeadingLine): its counter holds more.
		names := slices.Sorted(maps.Keys(e.shiftedLabels))
		entries := make([]string, len(names))
		for index, name := range names {
			entries[index] = typstString(name) + ": " + e.shiftedLabels[name]
		}
		cases = append(cases, `if el.has("label") and str(el.label) in (`+strings.Join(entries, ", ")+
			`,) { (`+strings.Join(entries, ", ")+`,).at(str(el.label)) }`)
	}
	for _, key := range keys {
		format := e.headingFormats[key]
		cases = append(cases, fmt.Sprintf("if n.len() == %d and segment == %s { %s }", key.level, typstString(key.segment),
			strings.Join(referencePieces(format, key.level), " + ")))
	}
	cases = append(cases, `{ let shown = numbering(el.numbering, ..n); `+
		`if type(shown) == str { shown.trim(regex("[.:]"), at: end).trim("Appendix ", at: start) } else { shown } }`)
	return "#let ltd-heading-ref(el) = { let n = counter(heading).at(el.location()); let segment = ltd-segment.at(el.location()); " +
		strings.Join(cases, " else ") + " }\n" +
		"#show ref: it => if it.element != none and it.element.func() == heading and it.element.numbering != none {\n" +
		"  link(it.element.location(), if it.supplement in (none, auto) { ltd-heading-ref(it.element) } else [#it.supplement #ltd-heading-ref(it.element)])\n" +
		"} else { it }"
}

// counterPosition: the counter component the index-th printed part shows: the last parts of the level's
// counter (a section at level 2 prints one part), or the top level for a short number below one.
func counterPosition(format headingFormat, level, index int) int {
	if format.rooted && index == 0 && len(format.parts) > 1 {
		return 0
	}
	return level - len(format.parts) + index
}

// referencePieces: a reference's prefix word and numerals.
func referencePieces(format headingFormat, level int) []string {
	parts := format.parts
	pieces := []string{}
	if format.prefix != "" {
		pieces = append(pieces, typstString(format.prefix))
	}
	for index, part := range parts {
		numeral := fmt.Sprintf("numbering(%s, n.at(%d))", typstString(patterns[part.kind]), counterPosition(format, level, index))
		if part.separator != nil {
			numeral += " + " + typstString(*part.separator)
		}
		pieces = append(pieces, numeral)
	}
	return pieces
}

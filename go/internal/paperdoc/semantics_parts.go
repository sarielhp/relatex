package paperdoc

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// NoteKind classifies a document note node across writers without string sentinels.
type NoteKind string

// Supported NoteKind values (mirrors schemas/paper-document-node.schema.json).
const (
	NoteKindFootnote  NoteKind = "footnote"
	NoteKindEndnote   NoteKind = "endnote"
	NoteKindMarginpar NoteKind = "marginpar"
	NoteKindTitleNote NoteKind = "title_note"
	NoteKindBibnote   NoteKind = "bibnote"
)

// Valid reports whether k is one of the recognized NoteKind constants.
func (k NoteKind) Valid() bool {
	switch k {
	case NoteKindFootnote, NoteKindEndnote, NoteKindMarginpar, NoteKindTitleNote, NoteKindBibnote:
		return true
	default:
		return false
	}
}

// InferNoteKind derives a note's kind when the reading did not supply an explicit note_kind.
func InferNoteKind(number string, isTitleNote bool) NoteKind {
	switch {
	case number == string(NoteKindMarginpar):
		return NoteKindMarginpar
	case isTitleNote:
		return NoteKindTitleNote
	default:
		return NoteKindFootnote
	}
}

// ResolvedNoteKind returns the node's typed NoteKind, falling back to the legacy "marginpar"
// number sentinel when reading older document.json files that lack semantics.note_kind.
func (node *Node) ResolvedNoteKind() NoteKind {
	if node == nil {
		return ""
	}
	if node.Semantics != nil && node.Semantics.NoteKind.Valid() {
		return node.Semantics.NoteKind
	}
	if node.Number != nil && *node.Number == string(NoteKindMarginpar) {
		return NoteKindMarginpar
	}
	if node.Type == "note" {
		return NoteKindFootnote
	}
	return ""
}

// IsMarginpar reports whether the node is a margin note (\marginpar), checking typed NoteKind
// first and falling back to the legacy number sentinel.
func (node *Node) IsMarginpar() bool {
	return node.ResolvedNoteKind() == NoteKindMarginpar
}

// HeadingParts holds a heading's pre-split prefix (e.g. "Appendix "), number, separator ("." or ":"),
// and title text. Computed once in paperdoc and shared across writers.
type HeadingParts struct {
	Prefix    string
	Number    string
	Separator string
	Title     string
}

func (p *HeadingParts) clone() *HeadingParts {
	if p == nil {
		return nil
	}
	return new(*p)
}

// Map serializes HeadingParts to its JSON object, omitting empty fields.
func (p *HeadingParts) Map() map[string]any {
	m := map[string]any{}
	if p.Prefix != "" {
		m["prefix"] = p.Prefix
	}
	if p.Number != "" {
		m["number"] = p.Number
	}
	if p.Separator != "" {
		m["separator"] = p.Separator
	}
	if p.Title != "" {
		m["title"] = p.Title
	}
	return m
}

// HeadingPartsFromMap decodes a HeadingParts JSON object.
func HeadingPartsFromMap(m map[string]any) *HeadingParts {
	if len(m) == 0 {
		return nil
	}
	g := newFields(m)
	return &HeadingParts{
		Prefix:    g.str("prefix"),
		Number:    g.str("number"),
		Separator: g.str("separator"),
		Title:     g.str("title"),
	}
}

// CaptionParts holds a float caption's pre-split head (e.g. "Figure 1"), separator (":" or "."),
// and body text. Computed once in paperdoc and shared across writers.
type CaptionParts struct {
	Head      string
	Separator string
	Body      string
}

func (p *CaptionParts) clone() *CaptionParts {
	if p == nil {
		return nil
	}
	return new(*p)
}

// Map serializes CaptionParts to its JSON object, omitting empty fields.
func (p *CaptionParts) Map() map[string]any {
	m := map[string]any{}
	if p.Head != "" {
		m["head"] = p.Head
	}
	if p.Separator != "" {
		m["separator"] = p.Separator
	}
	if p.Body != "" {
		m["body"] = p.Body
	}
	return m
}

// CaptionPartsFromMap decodes a CaptionParts JSON object.
func CaptionPartsFromMap(m map[string]any) *CaptionParts {
	if len(m) == 0 {
		return nil
	}
	g := newFields(m)
	return &CaptionParts{
		Head:      g.str("head"),
		Separator: g.str("separator"),
		Body:      g.str("body"),
	}
}

// HeadingMatch is a match of HEAD_NUMBER: \A\s*(?:Appendix\s+)?(NUMERAL(?:\.NUMERAL)*)([.:])?
// (?=\s|\p{Lu}|\z)\s*, with NUMERAL (?:\d+|[IVXLC]+|[A-Za-z]). Offsets are rune indices.
type HeadingMatch struct {
	End       int
	Number    string
	Separator string
	Prefix    string
	HasSep    bool
}

var (
	headingAppendixStart = regexp.MustCompile(`\A[ \t\n\v\f\r]*Appendix[ \t\n\v\f\r]`)
	captionHeadPattern   = regexp.MustCompile(`\A[ \t\n\v\f\r]*(\p{L}+\.?)[ \t\n\v\f\r]+([\p{L}\p{N}][\p{L}\p{N}.]*?)[ \t\n\v\f\r]*([:.])[ \t\n\v\f\r]*`)
)

const asciiSpaces = " \t\n\v\f\r"

func isASCIISpace(r rune) bool {
	return r == ' ' || r == '\t' || r == '\n' || r == '\v' || r == '\f' || r == '\r'
}

func leadingASCIISpace(runes []rune) int {
	index := 0
	for index < len(runes) && isASCIISpace(runes[index]) {
		index++
	}
	return index
}

// MatchHeadingHead parses a heading's leading prefix, numeral chain, and separator with the
// canonical backtracking order. levels bounds the numeral chain's parts (0: unbounded).
func MatchHeadingHead(text string, levels int) (HeadingMatch, bool) {
	runes := []rune(text)
	start := leadingASCIISpace(runes)
	starts := []int{}
	if strings.HasPrefix(string(runes[start:]), "Appendix") {
		after := start + len("Appendix")
		spaces := after
		for spaces < len(runes) && isASCIISpace(runes[spaces]) {
			spaces++
		}
		if spaces > after {
			starts = append(starts, spaces)
		}
	}
	starts = append(starts, start)
	for _, chainStart := range starts {
		if match, ok := matchHeadingChain(runes, chainStart, levels); ok {
			if headingAppendixStart.MatchString(string(runes[:match.End])) {
				match.Prefix = "Appendix "
			}
			return match, true
		}
	}
	return HeadingMatch{}, false
}

func matchHeadingChain(runes []rune, start, levels int) (HeadingMatch, bool) {
	for _, end := range headingChainEnds(runes, start, 1, levels) {
		separators := []int{}
		if end < len(runes) && (runes[end] == '.' || runes[end] == ':') {
			separators = append(separators, end+1)
		}
		separators = append(separators, end)
		for _, after := range separators {
			if after < len(runes) && !isASCIISpace(runes[after]) && !unicode.IsUpper(runes[after]) || after == end && opensCapitals(runes, end) {
				continue
			}
			final := after
			for final < len(runes) && isASCIISpace(runes[final]) {
				final++
			}
			match := HeadingMatch{End: final, Number: string(runes[start:end]), HasSep: after > end}
			if match.HasSep {
				match.Separator = string(runes[end])
			}
			return match, true
		}
	}
	return HeadingMatch{}, false
}

// opensCapitals: a number that ends in a letter is the first letter of a word in capitals, the A of "APPENDIX A" (books/0014).
func opensCapitals(runes []rune, end int) bool {
	return end+1 < len(runes) && unicode.IsLetter(runes[end-1]) && unicode.IsUpper(runes[end]) && unicode.IsUpper(runes[end+1])
}

func headingChainEnds(runes []rune, start, parts, levels int) []int {
	ends := []int{}
	for _, end := range headingNumeralEnds(runes, start) {
		if (levels == 0 || parts < levels) && end < len(runes) && runes[end] == '.' {
			ends = append(ends, headingChainEnds(runes, end+1, parts+1, levels)...)
		}
		ends = append(ends, end)
	}
	return ends
}

func headingNumeralEnds(runes []rune, start int) []int {
	ends := []int{}
	collect := func(test func(rune) bool) {
		end := start
		for end < len(runes) && test(runes[end]) {
			end++
		}
		for ; end > start; end-- {
			ends = append(ends, end)
		}
	}
	collect(func(r rune) bool { return r >= '0' && r <= '9' })
	collect(func(r rune) bool { return strings.ContainsRune("IVXLC", r) })
	if start < len(runes) && (runes[start] >= 'A' && runes[start] <= 'Z' || runes[start] >= 'a' && runes[start] <= 'z') {
		ends = append(ends, start+1)
	}
	return ends
}

// ParseHeadingParts splits a heading's text into prefix, number, separator, and title. When
// printed is non-nil, the collector's observed printed_number is authoritative: an empty
// printed_number marks the heading unnumbered, and a non-empty number ending in a letter is
// not separated from a word it may open unless the text carries a separator or space.
func ParseHeadingParts(text string, levels int, printed *string) HeadingParts {
	trimmed := strings.TrimSpace(text)
	if printed != nil {
		if *printed == "" {
			return HeadingParts{Title: trimmed}
		}
		if parts, ok := parsePrintedHeadingParts(text, levels, *printed); ok {
			return parts
		}
		return HeadingParts{Number: *printed, Title: trimmed}
	}
	if levels < 0 {
		return HeadingParts{Title: trimmed}
	}
	match, ok := MatchHeadingHead(text, levels)
	if !ok {
		return HeadingParts{Title: trimmed}
	}
	runes := []rune(text)
	return HeadingParts{
		Prefix:    match.Prefix,
		Number:    match.Number,
		Separator: match.Separator,
		Title:     strings.TrimSpace(string(runes[match.End:])),
	}
}

func parsePrintedHeadingParts(text string, levels int, printed string) (HeadingParts, bool) {
	if levels >= 0 {
		if match, ok := MatchHeadingHead(text, levels); ok && match.Number == printed {
			runes := []rune(text)
			return HeadingParts{
				Prefix:    match.Prefix,
				Number:    match.Number,
				Separator: match.Separator,
				Title:     strings.TrimSpace(string(runes[match.End:])),
			}, true
		}
	}
	last, _ := utf8.DecodeLastRuneInString(printed)
	if unicode.IsLetter(last) {
		return HeadingParts{}, false
	}
	trimmed := strings.TrimLeft(text, asciiSpaces)
	for _, sep := range []string{".", ""} {
		prefix := printed + sep
		if rest, found := strings.CutPrefix(trimmed, prefix); found {
			return HeadingParts{
				Number:    printed,
				Separator: sep,
				Title:     strings.TrimSpace(rest),
			}, true
		}
	}
	return HeadingParts{}, false
}

// CaptionSpan holds the byte offsets of a matched caption head in captionHead's layout:
// [Start, After, Start, SuppEnd, NumStart, End, SepStart, SepEnd].
type CaptionSpan struct {
	Start, After      int
	SuppEnd, NumStart int
	End               int
	SepStart, SepEnd  int
}

// MatchInts returns the span in regexp.FindStringSubmatchIndex layout.
func (s CaptionSpan) MatchInts() []int {
	return []int{s.Start, s.After, s.Start, s.SuppEnd, s.NumStart, s.End, s.SepStart, s.SepEnd}
}

// SplitPrintedHead returns the byte offsets (in text, with head starting at start) where the
// supplement ends and the number begins: at the head's last space, or at the first digit of a
// head set without one ("Fig.1"); numStart is -1 when neither exists.
func SplitPrintedHead(head string, start int) (suppEnd, numStart int) {
	if cut := strings.LastIndexFunc(head, unicode.IsSpace); cut >= 0 {
		_, width := utf8.DecodeRuneInString(head[cut:])
		return start + len(strings.TrimRightFunc(head[:cut], unicode.IsSpace)), start + cut + width
	}
	digit := strings.IndexFunc(head, unicode.IsDigit)
	if digit <= 0 {
		return start, -1
	}
	return start + digit, start + digit
}

// MatchPrintedCaptionHead locates printed inside text (skipping leadingRuleBytes drawn rules
// that each map to a marker rune) and returns its CaptionSpan offsets.
func MatchPrintedCaptionHead(text, printed string, marker rune, leadingRuleBytes int) (CaptionSpan, bool) {
	if printed == "" || leadingRuleBytes < 0 || leadingRuleBytes > len(text) {
		return CaptionSpan{}, false
	}
	start, end, found := PrintedHeadSpan(text[leadingRuleBytes:], printed, marker)
	if !found {
		return CaptionSpan{}, false
	}
	start, end = start+leadingRuleBytes, end+leadingRuleBytes
	return spanFromPrintedBounds(text, start, end)
}

func spanFromPrintedBounds(text string, start, end int) (CaptionSpan, bool) {
	head := text[start:end]
	suppEnd, numStart := SplitPrintedHead(head, start)
	if numStart < 0 || numStart >= end || suppEnd == start {
		return CaptionSpan{}, false
	}
	after := end + len(text[end:]) - len(strings.TrimLeft(text[end:], asciiSpaces))
	sepStart, sepEnd := end, end
	if after < len(text) && (text[after] == ':' || text[after] == '.') {
		sepStart, sepEnd = after, after+1
		after = sepEnd + len(text[sepEnd:]) - len(strings.TrimLeft(text[sepEnd:], asciiSpaces))
	}
	return CaptionSpan{
		Start: start, After: after,
		SuppEnd: suppEnd, NumStart: numStart, End: end,
		SepStart: sepStart, SepEnd: sepEnd,
	}, true
}

// CaptionHeadText returns a caption's head text, preferring typed Semantics.CaptionParts.Head
// and falling back to Semantics.PrintedHead for legacy document.json files.
func CaptionHeadText(caption *Node) (string, bool) {
	if caption == nil || caption.Semantics == nil {
		return "", false
	}
	if caption.Semantics.CaptionParts != nil {
		return caption.Semantics.CaptionParts.Head, true
	}
	if caption.Semantics.PrintedHead != nil {
		return *caption.Semantics.PrintedHead, true
	}
	return "", false
}

// ParseCaptionParts splits a caption's text and optional printed head into Head, Separator, Body.
func ParseCaptionParts(text, printed string, marker rune, leadingRuleBytes int) *CaptionParts {
	if printed != "" {
		if span, ok := MatchPrintedCaptionHead(text, printed, marker, leadingRuleBytes); ok {
			return &CaptionParts{
				Head:      strings.TrimSpace(text[span.Start:span.End]),
				Separator: text[span.SepStart:span.SepEnd],
				Body:      strings.TrimSpace(text[span.After:]),
			}
		}
		return &CaptionParts{Head: strings.TrimSpace(printed)}
	}
	if match := captionHeadPattern.FindStringSubmatchIndex(text); match != nil {
		return &CaptionParts{
			Head:      strings.TrimSpace(text[match[2]:match[5]]),
			Separator: text[match[6]:match[7]],
			Body:      strings.TrimSpace(text[match[1]:]),
		}
	}
	return nil
}

// applySemanticsParts computes HeadingParts and CaptionParts once on nodes that already carry
// collector semantics. It never creates Semantics on untyped nodes so writers checking for
// collector sectioning (sectioningKnown) observe the exact same presence signal.
func applySemanticsParts(doc *Document) {
	if doc == nil {
		return
	}
	for _, node := range doc.Nodes {
		if node == nil || node.Semantics == nil {
			continue
		}
		switch {
		case node.Type == "heading" && node.Semantics.KindIs("heading"):
			levels := 0
			if node.Semantics.Level != nil {
				levels = int(*node.Semantics.Level)
			}
			parts := ParseHeadingParts(plainSpansText(node.Content), levels, node.Semantics.PrintedNumber)
			node.Semantics.HeadingParts = &parts
		case node.Type == "float_caption" && node.Semantics.KindIs("caption"):
			if parts := captionPartsForNode(doc, node); parts != nil {
				node.Semantics.CaptionParts = parts
			}
		}
	}
}

func captionPartsForNode(doc *Document, caption *Node) *CaptionParts {
	if caption.Semantics.PrintedHead != nil && *caption.Semantics.PrintedHead == "" {
		return &CaptionParts{}
	}
	printed := ""
	if caption.Semantics.PrintedHead != nil {
		printed = *caption.Semantics.PrintedHead
	}
	text, rules := firstCaptionBlockText(doc, caption)
	return ParseCaptionParts(text, printed, '\uE000', rules*utf8.RuneLen('\uE000'))
}

func firstCaptionBlockText(doc *Document, caption *Node) (string, int) {
	for _, childID := range caption.Children {
		child := doc.Nodes[childID]
		if child == nil || child.Type != "paragraph" {
			continue
		}
		return markedSpansText(child.Content), LeadingRuleSpans(child.Content)
	}
	return "", 0
}

func plainSpansText(spans []*Span) string {
	var b strings.Builder
	for _, span := range spans {
		if span != nil && span.Type == "text" && span.Text != nil {
			b.WriteString(*span.Text)
		}
	}
	return b.String()
}

func markedSpansText(spans []*Span) string {
	var b strings.Builder
	for _, span := range spans {
		if span == nil {
			continue
		}
		if span.Type == "text" && span.Text != nil {
			b.WriteString(*span.Text)
		} else {
			b.WriteRune('\uE000')
		}
	}
	return b.String()
}

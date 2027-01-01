// Package numbering reproduces the numbers LaTeX printed for headings, equations, theorems,
// figures, tables and notes.
package numbering

import (
	"errors"
	"fmt"
	"maps"
	"math/big"
	"regexp"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/typstsource/text"
)

// Numbering (TypstSourceNumbering) reproduces the numbers LaTeX printed. Each series
// (headings, equations, a theorem counter, figures, tables) follows Typst's own counter and
// numbering pattern; where the counter would differ from the printed number the writer
// updates it, and a number no pattern produces (1a, *) is set on its element.

// NumeralKind is the kind of numeral a component prints.
type NumeralKind string

const (
	// Arabic is decimal numbering ("1").
	Arabic NumeralKind = "arabic"
	// Upper is upper-case alphabetic numbering ("A").
	Upper NumeralKind = "upper"
	// LowerAlpha is lower-case alphabetic numbering ("a").
	LowerAlpha NumeralKind = "lower"
	// Roman is upper-case roman numbering ("I").
	Roman NumeralKind = "roman"
	// LowerRoman is lower-case roman numbering ("i").
	LowerRoman NumeralKind = "lower_roman"
)

// Patterns is TypstSourceNumbering::PATTERN.
var Patterns = map[NumeralKind]string{Arabic: "1", Upper: "A", LowerAlpha: "a", Roman: "I", LowerRoman: "i"}

// romanSymbols and romanAmounts are the roman numerals' symbols, largest first.
var (
	romanSymbols = []string{"M", "CM", "D", "CD", "C", "XC", "L", "XL", "X", "IX", "V", "IV", "I"}
	romanAmounts = []int64{1000, 900, 500, 400, 100, 90, 50, 40, 10, 9, 5, 4, 1}
)

// Value is a component's value; Ruby's nil (an invalid roman numeral) is Valid == false.
type Value struct {
	Number *big.Int
	Valid  bool
}

func intValue(number int64) Value { return Value{Number: big.NewInt(number), Valid: true} }

// Equal reports whether two values are equal, including both invalid.
func (v Value) Equal(other Value) bool {
	if !v.Valid || !other.Valid {
		return v.Valid == other.Valid
	}
	return v.Number.Cmp(other.Number) == 0
}

func (v Value) String() string {
	if !v.Valid {
		return ""
	}
	return v.Number.String()
}

func (v Value) plus(amount int64) Value {
	if !v.Valid {
		panic(errors.New("undefined method '+' for nil"))
	}
	return Value{Number: new(big.Int).Add(v.Number, big.NewInt(amount)), Valid: true}
}

// Component is one printed component: its value and the kind of numeral.
type Component struct {
	Value Value
	Kind  NumeralKind
}

var (
	digitsPattern = regexp.MustCompile(`\A[0-9]+\z`)
	// RomanPattern matches an upper-case roman numeral.
	RomanPattern      = regexp.MustCompile(`\A[IVXLC]+\z`)
	lowerRomanPattern = regexp.MustCompile(`\A[ivxl]+\z`)
)

// ParseComponent is TypstSourceNumbering.component.
func ParseComponent(text string) (Component, bool) {
	switch {
	case digitsPattern.MatchString(text):
		if len(text) > 1 && text[0] == '0' {
			return Component{}, false // Typst counts 1, not 01
		}
		number, _ := new(big.Int).SetString(text, 10)
		return Component{Value: Value{Number: number, Valid: true}, Kind: Arabic}, true
	case (RomanPattern.MatchString(text) && len(text) > 1) || text == "I":
		if value := RomanValue(text); value.Valid {
			return Component{Value: value, Kind: Roman}, true
		}
	case lowerRomanPattern.MatchString(text) && len(text) > 1:
		if value := RomanValue(strings.ToUpper(text)); value.Valid {
			return Component{Value: value, Kind: LowerRoman}, true
		}
	case len(text) == 1 && text[0] >= 'A' && text[0] <= 'Z':
		return Component{Value: intValue(int64(text[0]) - 64), Kind: Upper}, true
	case len(text) == 1 && text[0] >= 'a' && text[0] <= 'z':
		return Component{Value: intValue(int64(text[0]) - 96), Kind: LowerAlpha}, true
	}
	return Component{}, false
}

// RomanValue is TypstSourceNumbering.roman: nil (invalid) when symbols remain.
func RomanValue(text string) Value {
	total := int64(0)
	rest := text
	for index, symbol := range romanSymbols {
		for strings.HasPrefix(rest, symbol) {
			total += romanAmounts[index]
			rest = strings.TrimPrefix(rest, symbol)
		}
	}
	if rest != "" {
		return Value{}
	}
	return intValue(total)
}

// stripRuby is String#strip.
func stripRuby(input string) string { return text.Strip(input) }

// RubySplit is String#split(separator): trailing empty fields are dropped.
func RubySplit(text string) []string {
	parts := strings.Split(text, ".")
	for len(parts) > 0 && parts[len(parts)-1] == "" {
		parts = parts[:len(parts)-1]
	}
	return parts
}

// ParseNumber is TypstSourceNumbering.parse: "2.3" or "A.1" as components; false when any
// part is no numeral (1a, *).
func ParseNumber(text string) ([]Component, bool) {
	return parseComponents(RubySplit(stripRuby(text)))
}

func parseComponents(parts []string) ([]Component, bool) {
	if len(parts) == 0 || slices.Contains(parts, "") {
		return nil, false
	}
	components := []Component{}
	for _, part := range parts {
		found, ok := ParseComponent(part)
		if !ok {
			return nil, false
		}
		components = append(components, found)
	}
	return components, true
}

func numberPattern(components []Component) string {
	parts := make([]string, len(components))
	for index, part := range components {
		parts[index] = Patterns[part.Kind]
	}
	return strings.Join(parts, ".")
}

// Mode is a series' numbering mode: [:plain, pattern] or [:sectioned, "A|1"].
type Mode struct {
	Kind    string
	Pattern string
}

// SeriesDirective is what the next element of a series needs.
type SeriesDirective struct {
	Mode     *Mode
	Update   *Value
	Override *string
}

// Series is TypstSourceNumbering::Series: a numbered series of one kind of element. Wrap is
// the printed form around the number ("(%s)" for equations); Section the printed number of
// the enclosing top-level section.
type Series struct {
	Wrap    string
	Value   Value
	Mode    *Mode
	Section *string
	// romanSection: the section's numeral is roman (its V is five, not the letter V).
	RomanSection bool
	Printed      []string
}

// NewSeries makes an empty series wrapped by wrap.
func NewSeries(wrap string) *Series { return &Series{Wrap: wrap, Value: intValue(0)} }

// SetSection is Series#section!: a new top-level section; a section-relative series starts
// again.
func (s *Series) SetSection(printed *string) {
	s.Section = printed
	if s.Mode != nil && s.Mode.Kind == "sectioned" {
		s.Value = intValue(0)
	}
}

// Seen is Series#seen?: a number this series printed before (a restated theorem).
func (s *Series) Seen(printed string) bool { return slices.Contains(s.Printed, stripRuby(printed)) }

// Next is the directives for the next element printed with printed. The number 0 stands on its element as it is: the counter would have to
// stand at -1 before it, which Typst has not.
func (s *Series) Next(printed string) SeriesDirective {
	if inner, ok := s.unwrap(printed); ok && !s.exactTag(printed) && inner[len(inner)-1].Value.Equal(intValue(0)) && s.modeFor(inner) != nil {
		s.Printed = append(s.Printed, stripRuby(printed))
		s.Value = s.Value.plus(1)
		return SeriesDirective{Override: &printed}
	}
	return s.NextNote(printed)
}

// NextNote is Next for a footnote, which steps its counter itself (footnotes).
func (s *Series) NextNote(printed string) SeriesDirective {
	s.Printed = append(s.Printed, stripRuby(printed))
	inner, ok := s.unwrap(printed)
	var found *Mode
	if ok && !s.exactTag(printed) {
		found = s.modeFor(inner)
	}
	s.Value = s.Value.plus(1)
	if found == nil {
		override := printed
		return SeriesDirective{Override: &override}
	}
	result := SeriesDirective{}
	if s.Mode == nil || *found != *s.Mode {
		// Going section-relative does not restart the Typst counter (only the headings after this point
		// do, ltd-reset): it keeps counting, and the update below puts it right.
		result.Mode = found
		s.Mode = found
	}
	expected := inner[len(inner)-1].Value
	if !expected.Equal(s.Value) {
		update := expected.plus(-1)
		result.Update = &update
		s.Value = expected
	}
	return result
}

// exactTag: a wrapped series' tag whose whole text no plain pattern produces either
// ("(P)", "(4NLS)", "(†)"): it is set on its element as recorded, parentheses included,
// never through the counter pattern (which would print a different letter or number).
func (s *Series) exactTag(printed string) bool {
	if s.Wrap != "(%s)" {
		return false
	}
	inner, ok := s.unwrap(printed)
	if !ok || len(inner) != 1 {
		return false
	}
	pattern := numberPattern(inner)
	if !(pattern == "1" || pattern == "A" || pattern == "a") {
		return false
	}
	if s.Mode == nil {
		// No pattern is established yet: a letter tag is exact (it would otherwise
		// become the series pattern), a number counts on.
		return pattern != "1"
	}
	// A tag continuing the established pattern ("(2)" in a "(1)" series) stays on the
	// counter; only a different numeral kind is exact.
	return pattern != string(s.Mode.Pattern[len(s.Mode.Pattern)-1])
}

// Numbering is Series#numbering: a pattern string, or a function of the section counter.
func (s *Series) Numbering(current Mode) string {
	wrapped := strings.Replace(s.Wrap, "%s", current.Pattern, 1)
	if current.Kind == "plain" {
		return text.TypstString(wrapped)
	}
	sectionPattern, own, _ := strings.Cut(current.Pattern, "|")
	before, after, _ := strings.Cut(s.Wrap, "%s")
	parts := []string{}
	if before != "" {
		parts = append(parts, text.TypstString(before))
	}
	parts = append(parts, "numbering("+text.TypstString(sectionPattern)+", counter(heading).get().first())", `"."`,
		"numbering("+text.TypstString(own)+", n)")
	if after != "" {
		parts = append(parts, text.TypstString(after))
	}
	return "n => " + strings.Join(parts, " + ")
}

func (s *Series) unwrap(printed string) ([]Component, bool) {
	before, after, _ := strings.Cut(s.Wrap, "%s")
	content := stripRuby(printed)
	if !strings.HasPrefix(content, before) || !strings.HasSuffix(content, after) || text.Size(content) <= text.Size(before)+text.Size(after) {
		return nil, false
	}
	runes := []rune(content)
	parts := RubySplit(stripRuby(string(runes[text.Size(before) : len(runes)-text.Size(after)])))
	components, ok := parseComponents(parts)
	if ok && s.Mode != nil {
		last := len(parts) - 1
		components[last] = s.continuedLetter(parts[last], components[last])
	}
	return components, ok
}

// A single letter can have two values. Prefer the established series when the
// letter is its next ordinal, as in IX, X, XI or H, I, J.
func (s *Series) continuedLetter(text string, parsed Component) Component {
	if len(text) != 1 {
		return parsed
	}
	// The last pattern character numbers the series itself, also in a sectioned pattern.
	pattern := s.Mode.Pattern[len(s.Mode.Pattern)-1]
	var candidate Component
	switch {
	case pattern == 'I' && parsed.Kind == Upper:
		candidate = Component{RomanValue(text), Roman}
	case pattern == 'i' && parsed.Kind == LowerAlpha:
		candidate = Component{RomanValue(strings.ToUpper(text)), LowerRoman}
	case pattern == 'A' && text == "I":
		candidate = Component{intValue('I' - 'A' + 1), Upper}
	default:
		return parsed
	}
	if candidate.Value.Equal(s.Value.plus(1)) {
		return candidate
	}
	return parsed
}

func (s *Series) modeFor(components []Component) *Mode {
	if len(components) == 1 {
		return &Mode{Kind: "plain", Pattern: numberPattern(components)}
	}
	if len(components) != 2 || s.Section == nil || !components[0].Value.Equal(s.sectionValue()) {
		return nil
	}
	if s.RomanSection && components[0].Kind == Upper {
		components[0].Kind = Roman
	}
	return &Mode{Kind: "sectioned", Pattern: Patterns[components[0].Kind] + "|" + Patterns[components[1].Kind]}
}

// sectionValue is Series#section_value (an invalid value: Ruby's nil).
func (s *Series) sectionValue() Value {
	parsed, ok := ParseNumber(*s.Section)
	if !ok || len(parsed) != 1 {
		return Value{}
	}
	return parsed[0].Value
}

// HeadingEntry is one heading the plan covers: level, printed number, prefix.
type HeadingEntry struct {
	Level   int
	Printed *string
	Prefix  string
	// runin: set in its paragraph's line, no heading element steps the counter.
	Runin bool
}

// HeadingDirective is a heading's plan: unnumbered, or a numbering at a segment's start and
// a counter update.
type HeadingDirective struct {
	Unnumbered bool
	// shifted: the heading prints a number whose last numeral is 0, which no Typst counter holds; it
	// carries its own numbering and the counter is then set to these values.
	Shifted    []Value
	Numbering  string
	Segment    string
	HasSegment bool
	Update     []Value
}

type parsedHeading struct {
	level      int
	components []Component
	dot        string
	prefix     string
	runin      bool
}

// TrailingDot matches the trailing dot or colon of a printed heading number.
var TrailingDot = regexp.MustCompile(`[.:]\z`)

// PlanHeadings is TypstSourceNumbering::Headings.plan: one counter with a component per
// level. A heading prints its full number (1.2), or only its own level's numeral (REVTeX's
// II, A). One numbering per segment (the main matter, an appendix in letters), counter
// updates where Typst's count would differ from the printed number.
func PlanHeadings(headings []HeadingEntry) []HeadingDirective {
	var top *Component
	parsed := make([]*parsedHeading, len(headings))
	entries := []parsedHeading{}
	for index, heading := range headings {
		if heading.Printed == nil {
			continue
		}
		components, ok := ParseNumber(TrailingDot.ReplaceAllString(*heading.Printed, ""))
		if !ok {
			continue
		}
		components = RomanContinued(components, top)
		if heading.Level == 1 {
			first := components[0]
			top = &first
		}
		entry := parsedHeading{heading.Level, components, TrailingDot.FindString(*heading.Printed), heading.Prefix, heading.Runin}
		parsed[index] = &entry
		entries = append(entries, entry)
	}
	topLevel := shallowest(entries)
	segments := segmentFormats(entries)
	state := []Value{}
	segment := NumeralKind("")
	// currentKinds: the numeral kinds the current segment's format recorded per level,
	// set when a segment switches (segmentDirective) and read by startsSegment's
	// short-form rule; nil until the first switch records them.
	var currentKinds map[int][]NumeralKind
	result := make([]HeadingDirective, len(parsed))
	for index, entry := range parsed {
		if entry == nil {
			result[index] = HeadingDirective{Unnumbered: true}
			continue
		}
		var directive HeadingDirective
		directive, segment, currentKinds = segmentDirective(*entry, segment, topLevel, segments, currentKinds)
		// A level first seen in this segment records its kinds for the short-form rule.
		if segment != "" {
			currentKinds = recordLevelKinds(currentKinds, *entry)
		}
		if entry.runin {
			directive.Update, state = entry.runinUpdate(state)
			result[index] = directive
			continue
		}
		var stepped HeadingDirective
		stepped, state = entry.steppedDirective(state)
		directive.Update, directive.Shifted = stepped.Update, stepped.Shifted
		result[index] = directive
	}
	return result
}

// recordLevelKinds records a level's numeral kinds in the current segment's kind map (the
// first component only for a short form) unless the level is already recorded there.
func recordLevelKinds(recorded map[int][]NumeralKind, entry parsedHeading) map[int][]NumeralKind {
	if recorded == nil {
		recorded = map[int][]NumeralKind{}
	}
	if _, known := recorded[entry.level]; known {
		return recorded
	}
	kinds := make([]NumeralKind, len(entry.components))
	for index, part := range entry.components {
		kinds[index] = part.Kind
	}
	recorded[entry.level] = kinds
	return recorded
}

// segmentDirective: the numbering a segment-starting heading switches to, and the segment.
// A short-form heading (its own numeral only) that starts a segment — startsSegment's
// kind-change rule — switches to a numbering built for its own entry: the segment under
// its first component's kind already holds this level's old kind (the main matter's
// subsection), so its numbering would print the old kind again. The new segment is that
// format with this level's kinds replaced by the entry's, recorded for what follows.
func segmentDirective(entry parsedHeading, segment NumeralKind, topLevel int, segments map[NumeralKind]*segmentFormat, recorded map[int][]NumeralKind) (HeadingDirective, NumeralKind, map[int][]NumeralKind) {
	directive := HeadingDirective{}
	if startsSegment(entry, segment, topLevel, recorded) {
		key := entry.components[0].Kind
		short := len(entry.components) < entry.level-topLevel+1
		if key != segment || short {
			segment = key
			format := switchedFormat(segments[segment], entry, short)
			segments[segment] = format
			directive.Numbering = format.Numbering()
			directive.Segment, directive.HasSegment = string(segment), true
			recorded = format.levels
		}
	}
	return directive, segment, recorded
}

// switchedFormat is the format a segment switch numbers by: the first-pass format, with the entry's own
// level kinds when the heading is a short form. No first-pass format means that pass judged this entry
// inside the previous segment, so the segment is made of the entry alone.
func switchedFormat(format *segmentFormat, entry parsedHeading, short bool) *segmentFormat {
	if format == nil {
		format = &segmentFormat{levels: map[int][]NumeralKind{}, dot: entry.dot, prefixes: map[int]string{}}
		short = true
	}
	if short {
		return format.withLevel(entry)
	}
	return format
}

// levelsOrNil is the format's recorded kinds, nil for a segment not yet seen (the first
// pass of segmentFormats, where no recorded kinds exist to leave).
func (f *segmentFormat) levelsOrNil() map[int][]NumeralKind {
	if f == nil {
		return nil
	}
	return f.levels
}

// withLevel is the format with one level's shown kinds replaced by the entry's: the
// short-form segment switch above, where the recorded format under this first
// component's kind still holds the old level's kinds.
func (f *segmentFormat) withLevel(entry parsedHeading) *segmentFormat {
	kinds := make([]NumeralKind, len(entry.components))
	for index, part := range entry.components {
		kinds[index] = part.Kind
	}
	levels := make(map[int][]NumeralKind, len(f.levels)+1)
	maps.Copy(levels, f.levels)
	levels[entry.level] = kinds
	order := slices.Clone(f.order)
	if _, known := f.levels[entry.level]; !known {
		order = append(order, entry.level)
	}
	prefixes := make(map[int]string, len(f.prefixes)+1)
	maps.Copy(prefixes, f.prefixes)
	if _, known := prefixes[entry.level]; !known {
		prefixes[entry.level] = entry.prefix
	}
	return &segmentFormat{levels: levels, order: order, dot: f.dot, prefixes: prefixes}
}

// runinUpdate: no heading element steps the counter for a run-in heading
// (papers5/1213, papers2/0476): set it to the printed number itself, ahead of
// the title's line; the new counter state is that number.
func (entry *parsedHeading) runinUpdate(state []Value) ([]Value, []Value) {
	expected := expectedState(state, entry)
	if sameValues(expected, state) {
		return nil, expected
	}
	return expected, expected
}

// steppedDirective: an element heading steps the counter, then an update puts
// it right where the printed number differs from the count (or carries a
// shifted number ending in 0, which no counter holds).
func (entry *parsedHeading) steppedDirective(state []Value) (HeadingDirective, []Value) {
	directive := HeadingDirective{}
	state = stepState(state, entry.level)
	expected := expectedState(state, entry)
	if !sameValues(expected, state) {
		update := append(slices.Clone(expected[:len(expected)-1]), expected[len(expected)-1].plus(-1))
		if expected[len(expected)-1].Number != nil && expected[len(expected)-1].Number.Sign() == 0 {
			directive.Shifted = expected
		} else {
			directive.Update = update
		}
		state = expected
	}
	return directive, state
}

// shallowest is the top level of the numbered headings: 1, or 2 where the class sets its sections
// below a title heading (llncs, papers6/0261).
func shallowest(entries []parsedHeading) int {
	top := 0
	for _, entry := range entries {
		if top == 0 || entry.level < top {
			top = entry.level
		}
	}
	return top
}

// startsSegment: a heading may start a segment (the main matter, an appendix in letters): a
// top-level one, the first, one deeper that prints its whole chain (counting from the top
// level) in another kind, or one whose own numeral kind leaves the kind its level recorded
// in the current segment (recorded, nil in the first pass's opening). The last is an
// appendix whose top heading is unnumbered ("Appendix D:" set without its letter,
// papers4/1126): its subsections print "1.", "2." where the main matter's lettered ones
// printed "A.", "B.", and their subsubsections "a.", "b." — short forms the whole-chain
// rule cannot see, so without it the segment never switches and Typst prints the main
// matter's kinds. A book's appendix chapter set as a paragraph ("Appendix A") above an
// unnumbered title leaves its sections (A.1) to start the segment (the whole-chain rule).
func startsSegment(entry parsedHeading, segment NumeralKind, topLevel int, recorded map[int][]NumeralKind) bool {
	if entry.level == topLevel || segment == "" {
		return true
	}
	if len(entry.components) == entry.level-topLevel+1 && entry.components[0].Kind != segment {
		return true
	}
	kinds, known := recorded[entry.level]
	// A lone letter below sections numbered 5.1 is a short form too: an appendix whose subsections print
	// "A", "B" under an unnumbered "Appendices" title (papers6/1124 printed them "6.3").
	sameShape := len(entry.components) == 1 || len(kinds) == len(entry.components)
	return known && sameShape && kinds[len(kinds)-1] != entry.components[len(entry.components)-1].Kind
}

// stepState: Typst steps a level: deeper levels go, missing ones are 0, this one counts up.
func stepState(state []Value, level int) []Value {
	if len(state) > level {
		state = state[:level]
	}
	state = slices.Clone(state)
	for len(state) < level {
		state = append(state, intValue(0))
	}
	state[level-1] = state[level-1].plus(1)
	return state
}

func expectedState(state []Value, entry *parsedHeading) []Value {
	shown := make([]Value, len(entry.components))
	for index, part := range entry.components {
		shown[index] = part.Value
	}
	if len(shown) >= entry.level {
		return shown[len(shown)-entry.level:]
	}
	// A heading deeper than any before it (a level-4 run-in under a section the counter
	// has only reached level 2 of, papers4/0877): the missing ancestors are 0, as
	// stepState pads them; slicing the short state itself panics.
	head := make([]Value, 0, entry.level-len(shown))
	for index := 0; index < entry.level-len(shown); index++ {
		if index < len(state) {
			head = append(head, state[index])
		} else {
			head = append(head, intValue(0))
		}
	}
	return append(head, shown...)
}

func sameValues(left, right []Value) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if !left[index].Equal(right[index]) {
			return false
		}
	}
	return true
}

// RomanContinued reads a lone V, X, L or C after roman section IV, IX, ... as the next roman (or, in the
// number of one of its subsections, V.1, the same)
// numeral, not a letter.
func RomanContinued(components []Component, top *Component) []Component {
	first := components[0]
	if top == nil || top.Kind != Roman || first.Kind != Upper {
		return components
	}
	letter := string(rune(first.Value.Number.Int64() + 64))
	next := Value{}
	if slices.Contains([]string{"V", "X", "L", "C"}, letter) {
		next = RomanValue(letter)
	}
	if !next.Valid || !(next.Equal(top.Value.plus(1)) || next.Equal(top.Value)) {
		return components
	}
	return append([]Component{{Value: next, Kind: Roman}}, components[1:]...)
}

// segmentFormat is one segment's format: level => kinds shown, the trailing dot or colon, and
// each level's prefix.
type segmentFormat struct {
	levels   map[int][]NumeralKind
	order    []int
	dot      string
	prefixes map[int]string
}

func segmentFormats(entries []parsedHeading) map[NumeralKind]*segmentFormat {
	formats := map[NumeralKind]*segmentFormat{}
	topLevel := shallowest(entries)
	segment := NumeralKind("")
	for _, entry := range entries {
		if startsSegment(entry, segment, topLevel, formats[segment].levelsOrNil()) {
			segment = entry.components[0].Kind
		}
		format, ok := formats[segment]
		if !ok {
			format = &segmentFormat{levels: map[int][]NumeralKind{}, dot: entry.dot, prefixes: map[int]string{}}
			formats[segment] = format
		}
		if _, known := format.levels[entry.level]; !known {
			kinds := make([]NumeralKind, len(entry.components))
			for index, part := range entry.components {
				kinds[index] = part.Kind
			}
			format.levels[entry.level] = kinds
			format.order = append(format.order, entry.level)
		}
		if _, known := format.prefixes[entry.level]; !known {
			format.prefixes[entry.level] = entry.prefix
		}
	}
	return formats
}

// numbering is Headings.numbering: a pattern string when every level shows its whole chain
// (1.2.1), else a function that shows each level's own numerals.
func (f *segmentFormat) Numbering() string {
	deepest := slices.Max(f.order)
	chain := true
	for _, prefix := range f.prefixes {
		chain = chain && prefix == ""
	}
	for level, kinds := range f.levels {
		deep := f.levels[deepest]
		chain = chain && len(kinds) == level && level <= len(deep) && slices.Equal(kinds, deep[:level])
	}
	if chain {
		return text.TypstString(kindPattern(f.levels[deepest]) + f.dot)
	}
	levels := slices.Sorted(slices.Values(f.order))
	cases := make([]string, len(levels))
	for index, level := range levels {
		kinds := f.levels[level]
		prefix := ""
		if f.prefixes[level] != "" {
			prefix = text.TypstString(f.prefixes[level]) + " + "
		}
		cases[index] = fmt.Sprintf("if n.len() == %d { %snumbering(%s, ..n.slice(-%d)) }", level, prefix,
			text.TypstString(kindPattern(kinds)+f.dot), len(kinds))
	}
	return "(..nums) => { let n = nums.pos(); " + strings.Join(cases, " else ") + ` else { numbering("1.", ..n) } }`
}

func kindPattern(kinds []NumeralKind) string {
	parts := make([]string, len(kinds))
	for index, kind := range kinds {
		parts[index] = Patterns[kind]
	}
	return strings.Join(parts, ".")
}

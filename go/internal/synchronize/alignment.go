package synchronize

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/omap"
	"github.com/sarielhp/relatex/internal/sourcetext"
)

// reach is SourceAlignment::REACH: the source window, in lines, searched back from a word's
// bracket when an argument was absorbed before being typeset.
const reach = 40

// maxFragments is SourceWordGroups::MAX_FRAGMENTS.
const maxFragments = 32

const rubySpace = " \t\n\v\f\r\x00"

// silentCalls is SourceAlignment::SILENT_CALLS: calls that print nothing of their own.
var silentCalls = []string{"label", "noindent", "vspace", "hspace", "medskip", "bigskip", "smallskip", "par", "newline",
	"linebreak", "pagebreak", "newpage", "clearpage", "centering", "raggedright", "small", "large", "Large", "footnotesize",
	"scriptsize", "tiny", "normalsize", "textbf", "textit", "emph", "textrm", "textsf", "texttt", "textsc", "textup", "textmd",
	"mbox", "hbox", "bf", "it", "rm", "sf", "tt", "em", "quad", "qquad", "enspace", "nobreak", "protect", "relax"}

type item struct {
	key, file     string
	before, after int64
	chars         []string
	lineEnd       bool
	hyphen        bool
}

type placement struct {
	precision   string
	file        string
	start, stop int
	lines       [2]int64
}

type streamChar struct {
	char string
	unit int
	gap  bool
}

type alignment struct {
	texts      *omap.Map[string, *sourcetext.Visible]
	streams    map[string][]streamChar
	cursor     map[string]int
	placements map[string]*placement
	chains     [][]string
}

func newAlignment(texts *omap.Map[string, *sourcetext.Visible]) *alignment {
	a := &alignment{texts: texts, streams: map[string][]streamChar{}, cursor: map[string]int{}}
	texts.Each(func(name string, visible *sourcetext.Visible) { a.streams[name] = stream(visible) })
	return a
}

func stream(visible *sourcetext.Visible) []streamChar {
	chars := []streamChar{}
	for index, unit := range visible.Units {
		position := 0
		for _, char := range sourcetext.Fold(unit.Char) {
			chars = append(chars, streamChar{char: string(char), unit: index, gap: position == 0 && unit.Gap})
			position++
		}
	}
	return chars
}

func (a *alignment) visible(file string) *sourcetext.Visible {
	visible, _ := a.texts.Get(file)
	return visible
}

func (a *alignment) align(items []*item) (map[string]*placement, error) {
	a.placements = map[string]*placement{}
	a.chains = [][]string{}
	for index := 0; index < len(items); {
		consumed := 0
		if _, ok := a.streams[items[index].file]; ok {
			var err error
			consumed, err = a.place(items, index)
			if err != nil {
				return nil, err
			}
		}
		index += 1 + consumed
	}
	a.attributeMacros(items)
	return a.placements, nil
}

func (a *alignment) place(items []*item, index int) (int, error) {
	current := items[index]
	if found, ok := a.find(current.file, current.chars, current.before, current.after); ok {
		return 0, a.record(current, found)
	}
	if joined, ok, err := a.hyphenated(items, index); err != nil || ok {
		return joined, err
	}
	return 0, a.punctuation(current)
}

func (a *alignment) record(current *item, found [2]int) error {
	first, last := found[0], found[1]
	if last < first {
		return failError("Empty source placement")
	}
	units := a.visible(current.file).Units
	chars := a.streams[current.file]
	a.cursor[current.file] = last + 1
	precision := "exact"
	start := units[chars[first].unit].Start
	if partialUnit(chars, first, last) && a.visible(current.file).At(start) == `\` {
		precision = "macro"
	}
	a.placements[current.key] = &placement{
		precision: precision, file: current.file, start: start,
		stop: units[chars[last].unit].Stop,
	}
	return nil
}

func partialUnit(chars []streamChar, first, last int) bool {
	return first > 0 && chars[first-1].unit == chars[first].unit ||
		last+1 < len(chars) && chars[last+1].unit == chars[last].unit
}

func (a *alignment) hyphenated(items []*item, index int) (int, bool, error) {
	chain := []*item{items[index]}
	for chain[len(chain)-1].lineEnd && chain[len(chain)-1].hyphen && len(chain) < maxFragments {
		next := index + len(chain)
		if next >= len(items) || items[next].file != chain[0].file {
			break
		}
		chain = append(chain, items[next])
	}
	if len(chain) < 2 {
		return 0, false, nil
	}
	pieces := make([][]string, len(chain))
	joined := []string{}
	lastLine := int64(math64Min)
	for at, piece := range chain {
		pieces[at] = piece.chars
		if at < len(chain)-1 && len(piece.chars) > 0 {
			pieces[at] = piece.chars[:len(piece.chars)-1]
		}
		if len(pieces[at]) == 0 {
			return 0, false, nil
		}
		joined = append(joined, pieces[at]...)
		lastLine = max(lastLine, max(piece.after, piece.before))
	}
	found, ok := a.find(chain[0].file, joined, chain[0].before, lastLine)
	if !ok {
		return 0, false, nil
	}
	position := found[0]
	keys := make([]string, len(chain))
	for at, piece := range chain {
		if err := a.record(piece, [2]int{position, position + len(pieces[at]) - 1}); err != nil {
			return 0, false, err
		}
		position += len(pieces[at])
		keys[at] = piece.key
	}
	a.chains = append(a.chains, keys)
	return len(chain) - 1, true, nil
}

const math64Min = -1 << 63

func trailingPunctuation(chars []string) int {
	count := 0
	for index := len(chars) - 1; index >= 0 && len(chars[index]) == 1 && strings.IndexByte(".,;:!?)]", chars[index][0]) >= 0; index-- {
		count++
	}
	return count
}

func (a *alignment) punctuation(current *item) error {
	cut := trailingPunctuation(current.chars)
	core := current.chars[:len(current.chars)-cut]
	if len(core) == 0 || cut == 0 {
		return nil
	}
	found, ok := a.find(current.file, core, current.before, current.after)
	if !ok {
		return nil
	}
	chars := a.streams[current.file]
	for offset, char := range current.chars[len(core):] {
		at := found[1] + 1 + offset
		if at >= len(chars) || chars[at].char != char {
			return nil
		}
	}
	return a.record(current, [2]int{found[0], found[1] + cut})
}

func (a *alignment) find(file string, chars []string, before, after int64) ([2]int, bool) {
	if len(chars) == 0 {
		return [2]int{}, false
	}
	high := max(after, before) + 1
	candidates := a.matches(file, before, high, chars, true)
	if len(candidates) == 0 && len(chars) >= 3 {
		candidates = a.matches(file, before-reach, high, chars, true)
	}
	if len(candidates) == 0 && allPunctuation(chars) {
		candidates = a.matches(file, before, high, chars, false)
	}
	start, ok := choose(candidates, a.cursor[file])
	return [2]int{start, start + len(chars) - 1}, ok
}

func allPunctuation(chars []string) bool {
	for _, char := range chars {
		for _, character := range char {
			if !punct(character) {
				return false
			}
		}
	}
	return true
}

func punct(character rune) bool {
	return unicode.IsPunct(character) || (character < 0x80 && unicode.IsSymbol(character))
}

func (a *alignment) matches(file string, low, high int64, chars []string, startGap bool) []int {
	visible := a.visible(file)
	streamChars := a.streams[file]
	firstUnit := visible.FirstUnit(int(max(low, 1)))
	lastUnit := visible.FirstUnit(int(high + 1))
	first := sort.Search(len(streamChars), func(index int) bool { return streamChars[index].unit >= firstUnit })
	last := sort.Search(len(streamChars), func(index int) bool { return streamChars[index].unit >= lastUnit })
	result := []int{}
	for position := first; position < last; position++ {
		if a.match(streamChars, position, chars, startGap) {
			result = append(result, position)
		}
	}
	return result
}

func (a *alignment) match(streamChars []streamChar, position int, chars []string, startGap bool) bool {
	if startGap && position != 0 && !streamChars[position].gap {
		return false
	}
	for offset, char := range chars {
		if position+offset >= len(streamChars) || streamChars[position+offset].char != char {
			return false
		}
	}
	next := position + len(chars)
	return next >= len(streamChars) || streamChars[next].gap || streamChars[next].unit == streamChars[next-1].unit
}

func choose(candidates []int, cursor int) (int, bool) {
	for _, position := range candidates {
		if position >= cursor {
			return position, true
		}
	}
	if len(candidates) == 0 {
		return 0, false
	}
	return candidates[len(candidates)-1], true
}

func (a *alignment) attributeMacros(items []*item) {
	for index, current := range items {
		if _, placed := a.placements[current.key]; placed {
			continue
		}
		if _, ok := a.streams[current.file]; !ok {
			continue
		}
		if call, ok := a.producingCall(items, index); ok {
			a.placements[current.key] = &placement{precision: "macro", file: current.file, start: call.Start, stop: call.Stop}
			continue
		}
		a.placements[current.key] = &placement{
			precision: "line", file: current.file,
			lines: [2]int64{current.before, max(current.after, current.before)},
		}
	}
}

func (a *alignment) producingCall(items []*item, index int) (sourcetext.Call, bool) {
	current := items[index]
	low, high, finite := 0, 0, false
	if previous := a.neighbour(items, index, -1); previous != nil {
		low = previous.stop
	}
	if next := a.neighbour(items, index, 1); next != nil {
		high, finite = next.start, true
	}
	enclosingOnly := finite && low > high
	if enclosingOnly {
		low = 0
	}
	visible := a.visible(current.file)
	calls := []sourcetext.Call{}
	for _, call := range visible.Calls {
		if call.Start >= low && (!finite || call.Start < high) && a.onLines(current, visible, call, high, finite) &&
			!documentBoundary(visible, call) {
			calls = append(calls, call)
		}
	}
	covering, found := sourcetext.Call{}, false
	for at := len(calls) - 1; at >= 0 && finite; at-- {
		if calls[at].Stop > high {
			covering, found = calls[at], true
			break
		}
	}
	if enclosingOnly {
		return covering, found
	}
	for _, call := range calls {
		if !slices.Contains(silentCalls, call.Name) {
			return call, true
		}
	}
	return covering, found
}

func (a *alignment) onLines(current *item, visible *sourcetext.Visible, call sourcetext.Call, high int, finite bool) bool {
	line := int64(visible.LineOf(call.Start))
	if line >= current.before && line <= max(current.after, current.before) {
		return true
	}
	return line == current.before-1 && finite && stripSpace(visible.TextBetween(call.Stop, high)) == ""
}

func documentBoundary(visible *sourcetext.Visible, call sourcetext.Call) bool {
	return (call.Name == "begin" || call.Name == "end") && strings.Contains(visible.TextBetween(call.Start, call.Stop), "{document}")
}

func (a *alignment) neighbour(items []*item, index, step int) *placement {
	file := items[index].file
	for cursor := index + step; cursor >= 0 && cursor < len(items); cursor += step {
		found := a.placements[items[cursor].key]
		if found != nil && found.precision == "exact" && items[cursor].file == file {
			return found
		}
	}
	return nil
}

func stripSpace(text string) string { return strings.Trim(text, rubySpace) }

type failError string

func (e failError) Error() string { return string(e) }

func failErrorf(format string, args ...any) error { return failError(fmt.Sprintf(format, args...)) }

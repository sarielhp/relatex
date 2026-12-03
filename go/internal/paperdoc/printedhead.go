package paperdoc

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/fold"
)

// Collector step 7, the head switch (docs/reviews/collector-2026-11.md, "Step 7 switch: theorem and caption heads"):
// a theorem's or caption's head as the collector saw it print is what the writers use; the text of the block it
// opens says only where it is. PrintedHeadSpan finds it there.

// PrintedHeadSpan is where printed, a head as the collector saw it print (folded by fold.PrintedText), opens text:
// the byte offsets of its first and last characters' runes, white space aside on both sides. A leading mark of a
// non-text span (marker) stands for the printed head's ornament where it has one (LIPIcs's "▶" before a theorem's
// name, set as a formula), and fails it otherwise: a caller skips the drawn rules a block may open with first
// (LeadingRules, the form 113m reads headings and captions after); a mark inside the head stands
// for the printed characters up to the one the text goes on with (a footnote mark in a theorem's note, "Cantor∗").
// It is false when text does not open with the printed head.
func PrintedHeadSpan(text, printed string, marker rune) (start, end int, found bool) {
	want := []rune(strings.Join(strings.Fields(printed), ""))
	if len(want) == 0 {
		return 0, 0, false
	}
	scanner := &headScanner{
		want: want, marker: marker, text: text, start: -1,
		ornament: len([]rune(strings.Join(strings.Fields(printed[:HeadOrnamentEnd(printed)]), ""))),
	}
	for offset, r := range text {
		if scanner.matched == len(want) {
			break
		}
		if done, matched := scanner.step(offset, r); done {
			if matched {
				return scanner.start, scanner.end, true
			}
			return 0, 0, false
		}
	}
	if scanner.pending && scanner.matched < len(want) {
		scanner.matched = len(want)
	}
	return scanner.start, scanner.end, scanner.start >= 0 && scanner.matched == len(want)
}

// headScanner carries the state of PrintedHeadSpan's single pass over text.
type headScanner struct {
	want           []rune
	marker         rune
	ornament       int
	text           string
	start, matched int
	end            int
	pending        bool
}

// step consumes one rune; done reports that the pass must stop, and matched is its result.
func (s *headScanner) step(offset int, r rune) (done, matched bool) {
	if r == s.marker && s.start < 0 {
		if s.ornament == 0 {
			return true, false
		}
		// An ornament set as a non-text span (LIPIcs's "▶" as a formula) is the printed head's ornament.
		s.start, s.matched, s.end = offset, s.ornament, offset+utf8.RuneLen(r)
		return false, false
	}
	if unicode.IsSpace(r) {
		return false, false
	}
	if s.start < 0 {
		s.start = offset
	}
	if r == s.marker {
		s.pending, s.end = true, offset+utf8.RuneLen(r)
		return false, false
	}
	folded := []rune(strings.Join(strings.Fields(fold.PrintedText(string(r))), ""))
	next, ended, ok := matchFolded(s.want, s.matched, folded, s.text[offset:], s.marker, s.pending)
	s.pending = false
	if ended {
		// The mark ends the head: the text goes on with no printed character after it.
		return true, true
	}
	if !ok {
		return true, false
	}
	s.matched = next
	s.end = offset + utf8.RuneLen(r)
	return false, false
}

// matchFolded is where folded, the printed form of one text rune, ends in want: after a mark, at
// the mark's printed characters (skipMarked). ended reports a mark that prints the rest of the
// head; ok is false when the head does not hold folded at matched.
func matchFolded(want []rune, matched int, folded []rune, text string, marker rune, pending bool) (next int, ended, ok bool) {
	if pending {
		if matched = skipMarked(want, matched, folded, followingText(text, marker)); matched < 0 {
			return 0, true, false
		}
	}
	if !hasAt(want, matched, folded) {
		return 0, false, false
	}
	return matched + len(folded), false, true
}

// skipMarked is where a mark's printed characters end in want: at the first character from at where next follows
// and what the text goes on with agrees with what want has left (a reference printing "1.1" before the head's full
// stop ends at the last one, not the first), else at the first character where next follows (at itself for a mark
// that prints nothing, an anchor), or -1 when next follows nowhere: the mark prints the rest.
func skipMarked(want []rune, at int, next, rest []rune) int {
	first := -1
	for index := at; index <= len(want)-len(next); index++ {
		if !hasAt(want, index, next) {
			continue
		}
		if first < 0 {
			first = index
		}
		if tail := want[index+len(next):]; len(tail) == 0 || hasAt(tail, 0, rest) || hasAt(rest, 0, tail) {
			return index
		}
	}
	return first
}

// followingText is the folded characters of text after its first rune, white space dropped, up to the next mark.
func followingText(text string, marker rune) []rune {
	_, size := utf8.DecodeRuneInString(text)
	text = text[size:]
	if cut := strings.IndexRune(text, marker); cut >= 0 {
		text = text[:cut]
	}
	return []rune(strings.Join(strings.Fields(fold.PrintedText(text)), ""))
}

func hasAt(want []rune, at int, part []rune) bool {
	if at+len(part) > len(want) {
		return false
	}
	for index, r := range part {
		if want[at+index] != r {
			return false
		}
	}
	return true
}

// DrawnRuleSpan reports whether span is a rule span that represents only paint, never text (job 113m):
// the ornament LIPIcs draws before a heading's or caption's number.
func DrawnRuleSpan(span *Span) bool {
	if span == nil || span.Type != "rule" || span.Text != nil {
		return false
	}
	if _, hasText := span.Extra["text"]; hasText {
		return false
	}
	width, hasWidth := spanDimension(span.WidthSP, span.Extra, "width_sp")
	height, hasHeight := spanDimension(span.HeightSP, span.Extra, "height_sp")
	depth, hasDepth := spanDimension(span.DepthSP, span.Extra, "depth_sp")
	return hasWidth && hasHeight && hasDepth && width > 0 && height+depth > 0
}

func spanDimension(typed *int64, extra map[string]any, key string) (float64, bool) {
	if typed != nil {
		return float64(*typed), true
	}
	return canonjson.AsNumber(extra[key])
}

// LeadingRuleSpans returns the number of leading drawn rules (DrawnRuleSpan) a block's spans open with.
func LeadingRuleSpans(spans []*Span) int {
	count := 0
	for count < len(spans) && DrawnRuleSpan(spans[count]) {
		count++
	}
	return count
}

// HeadOrnamentEnd is the byte length of the ornament a printed head may open with (LIPIcs's "▶ " before "Lemma
// 2.1."): the leading symbols that are no letter, digit or opening bracket, and the white space after them.
func HeadOrnamentEnd(head string) int {
	trimmed := strings.TrimLeftFunc(head, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsSpace(r) && r != '(' && r != '['
	})
	if len(trimmed) == len(head) {
		return 0
	}
	return len(head) - len(strings.TrimLeftFunc(trimmed, unicode.IsSpace))
}

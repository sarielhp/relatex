package typstsource

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// floatCaptionHead is a float caption's head in captionHead's match layout (the characters it takes, then the
// supplement, the number and the separator), nil for none. Where the collector saw the caption print its head (the
// caption semantics' printed_head, the caption-head switch of collector step 7) that head is used: none for a head
// observed empty, else the printed head where the caption's text opens with it (after a drawn rule, LIPIcs), split
// at its last space into supplement and number. The derived head (captionHead, bareCaptionHead: the frozen legacy
// reading) stands where it ends where the printed one does, where the text does not open with the printed head and
// for captions without one; a disagreement is reported by the reconcile stage (collector.printed_caption_head).
func floatCaptionHead(caption, textNode *paperdoc.Node, text string) []int {
	derived := derivedCaptionHead(textNode, text)
	if caption == nil || caption.Semantics == nil || caption.Semantics.PrintedHead == nil {
		return derived
	}
	printed := *caption.Semantics.PrintedHead
	if printed == "" {
		return nil
	}
	// The drawn rules the caption opens with (LIPIcs, read past as 113m reads them) are one mark each in text.
	rules := leadingRules(textNode.Content) * len(marker)
	start, end, found := paperdoc.PrintedHeadSpan(text[rules:], printed, []rune(marker)[0])
	start, end = start+rules, end+rules
	if !found || (derived != nil && derived[5] == end) {
		return derived
	}
	if match := printedCaptionMatch(text, start, end); match != nil {
		return match
	}
	return derived
}

func leadingRules(spans []*paperdoc.Span) int {
	count := 0
	for count < len(spans) && drawnRule(spans[count]) {
		count++
	}
	return count
}

func drawnRule(span *paperdoc.Span) bool {
	if span == nil || span.Type != "rule" || span.Text != nil {
		return false
	}
	return span.WidthSP != nil && span.HeightSP != nil && span.DepthSP != nil &&
		*span.WidthSP > 0 && *span.HeightSP+*span.DepthSP > 0
}

// derivedCaptionHead (frozen legacy reading): a head with a separator, else a bare bold head.
func derivedCaptionHead(textNode *paperdoc.Node, text string) []int {
	if match := captionHead.FindStringSubmatchIndex(text); match != nil {
		return match
	}
	return bareCaptionHead(textNode, text)
}

// printedCaptionMatch is the printed head text[start:end] in captionHead's layout: the supplement before its last
// space, the number after it, then a ":" or "." separator if one follows; nil for a head with neither a space nor a digit.
func printedCaptionMatch(text string, start, end int) []int {
	head := text[start:end]
	supplementEnd, numberStart := splitPrintedHead(head, start)
	if numberStart < 0 || numberStart >= end || supplementEnd == start {
		return nil
	}
	after := end + len(text[end:]) - len(strings.TrimLeft(text[end:], spaces))
	separatorStart, separatorEnd := end, end
	if after < len(text) && (text[after] == ':' || text[after] == '.') {
		separatorStart, separatorEnd = after, after+1
		after = separatorEnd + len(text[separatorEnd:]) - len(strings.TrimLeft(text[separatorEnd:], spaces))
	}
	return []int{start, after, start, supplementEnd, numberStart, end, separatorStart, separatorEnd}
}

// splitPrintedHead: the offsets (in text, the head starting at start) where the supplement ends and the number
// begins: at the head's last space, or at the first digit of a head set without one ("Fig.1"); -1 for none.
func splitPrintedHead(head string, start int) (int, int) {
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

// spaces are the characters captionHead's \s takes.
const spaces = " \t\n\v\f\r"

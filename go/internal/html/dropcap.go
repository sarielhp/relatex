package html

import (
	"math"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// dropCapCSS draws a dropped initial beside the opening lines of its paragraph. The drawn letter is
// generated content without a name; the letter of the text stands in the line with no size, so that a
// screen reader has the whole word. A letter that floats itself is an object of its own ("D", "ue": Orca
// with Firefox, papers4/0991), and Chromium leaves a floated ::first-letter out of its accessibility tree.
// The span keeps its TeX font-size for text-style verification, and takes no height.
const dropCapCSS = `[data-drop-cap]::before { content: attr(data-initial); content: attr(data-initial) / ""; float: left; ` +
	`line-height: .88; margin-block: .26rem 0; margin-inline: 0 .15rem; }` + "\n" +
	`[data-drop-cap] { line-height: 0; vertical-align: top; }` + "\n" +
	`[data-drop-cap] > span { font-size: 0; vertical-align: top; }` + "\n" +
	`p:has(> [data-drop-cap])::after { content: ""; display: block; clear: both; }` + "\n"

const (
	dropCapMinRunes = 80
	dropCapMinRatio = 2.0
)

type dropCap struct {
	lines     int
	hideSpace bool
}

// dropCapOf reports whether paragraph node opens with a dropped initial (\IEEEPARstart, \lettrine).
func (p *Paper) dropCapOf(identifier string, node *paperdoc.Node) dropCap {
	if p.inHeading || p.inCaption || p.inCell || p.runin.spans > 0 || len(node.ProgramLines) > 0 ||
		(node.Align != nil && *node.Align != "left") || len(node.Content) < 2 ||
		slices.Contains(p.titleBlocks(), identifier) || p.contentsEntries()[identifier] ||
		paragraphRunes(node.Content) < dropCapMinRunes {
		return dropCap{}
	}
	size0, ok0 := dropCapInitialSize(node.Content[0])
	size1, ok1 := dropCapFollowerSize(node.Content[1], p.base)
	if !ok0 || !ok1 || float64(size0)/float64(size1) < dropCapMinRatio {
		return dropCap{}
	}
	matched, hideSpace := dropCapContinuation(node.Content[0], node.Content[1])
	if !matched {
		return dropCap{}
	}
	ratio := float64(size0) / float64(size1)
	return dropCap{lines: max(int(math.Round((ratio-0.75)/1.76))+1, 2), hideSpace: hideSpace}
}

// applyDropCap marks the initial span and gives its letter to the style sheet; on the next span it hides a
// synthetic separator space. Both preserve the textContent for DOM inventory verification.
func (p *Paper) applyDropCap(html string, index int, drop dropCap) string {
	if index == 0 {
		before, rest, marked := strings.Cut(html, `data-kind="text">`)
		letter, after, closed := strings.Cut(rest, "</span>")
		if !marked || !closed || strings.Contains(letter, "<") {
			return html
		}
		p.dropCaps = true
		initial := strings.ReplaceAll(letter, `"`, "&quot;")
		return before + `data-drop-cap="` + itoa(drop.lines) + `" data-initial="` + initial + `" data-kind="text"><span>` + letter + "</span></span>" + after
	}
	if index == 1 && drop.hideSpace {
		return strings.Replace(html, `data-kind="text"> `, `data-kind="text"><span hidden="hidden" aria-hidden="true"> </span>`, 1)
	}
	return html
}

func dropCapInitialSize(span *paperdoc.Span) (int64, bool) {
	if span == nil || span.Type != "text" || span.Text == nil || span.Style == nil || span.Style.SizeSP == nil ||
		span.Script != nil || span.LineBreak || span.Decoration != nil || span.ExternalLink != nil ||
		span.Citation != nil || span.CitationLink != nil || !isInitialText(*span.Text) {
		return 0, false
	}
	return *span.Style.SizeSP, true
}

func isInitialText(text string) bool {
	runes := []rune(text)
	return (len(runes) == 1 && unicode.IsLetter(runes[0])) ||
		(len(runes) == 2 && unicode.IsPunct(runes[0]) && unicode.IsLetter(runes[1]))
}

func dropCapFollowerSize(span *paperdoc.Span, base int64) (int64, bool) {
	if span == nil || span.Type != "text" || span.Text == nil || span.Style == nil || span.Style.SizeSP == nil ||
		span.Script != nil || span.LineBreak || *span.Style.SizeSP <= 0 {
		return 0, false
	}
	size := *span.Style.SizeSP
	if base > 0 && (size*100 < base*85 || size*100 > base*115) {
		return 0, false
	}
	return size, true
}

func dropCapContinuation(initial, next *paperdoc.Span) (ok, hideSpace bool) {
	text := *next.Text
	if text == "" {
		return false, false
	}
	first, width := utf8.DecodeRuneInString(text)
	if first != ' ' {
		return unicode.IsLetter(first) || first == '\'' || first == '’' || first == '-', false
	}
	rest := text[width:]
	if rest == "" {
		return false, false
	}
	if next.Style.Shape != nil && slices.Contains([]string{"sc", "scit", "scsl", "fsc", "fic"}, *next.Style.Shape) {
		r, _ := utf8.DecodeRuneInString(rest)
		return unicode.IsLetter(r), true
	}
	if isUpperContinuation(rest) {
		return true, true
	}
	return initial.Style.Source != nil && *initial.Style.Source == "unobserved-tex-font-id", false
}

func isUpperContinuation(rest string) bool {
	first, w := utf8.DecodeRuneInString(rest)
	if !unicode.IsUpper(first) {
		return false
	}
	if w == len(rest) {
		return true
	}
	second, _ := utf8.DecodeRuneInString(rest[w:])
	return !unicode.IsLower(second)
}

func paragraphRunes(content []*paperdoc.Span) int {
	total := 0
	for _, span := range content {
		if span != nil && span.Text != nil {
			total += utf8.RuneCountInString(*span.Text)
		}
	}
	return total
}

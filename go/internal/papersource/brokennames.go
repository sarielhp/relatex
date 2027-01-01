package papersource

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// joinBrokenNames takes back the line breaks breakCentred gave a paragraph where one of them stands inside the name of an author. No class ends
// a line there: TeX broke the paragraph itself, with room for the next word, as it does where the space at the sides of the lines stretches
// only so far (revtex's authors, papers6/0418: "T." and "Grant").
func joinBrokenNames(document *paperdoc.Document) {
	if document.Frontmatter == nil {
		return
	}
	names := make([]string, 0, len(document.Frontmatter.Authors))
	for _, author := range document.Frontmatter.Authors {
		if name := nonSpaceText(author.Name); name != "" {
			names = append(names, name)
		}
	}
	for _, node := range document.Nodes {
		if node != nil && node.Type == "paragraph" && slices.ContainsFunc(node.Content, isLineEnd) && breaksName(node.Content, names) {
			node.Content = withoutLineEnds(node.Content)
		}
	}
}

// isLineEnd tells a break of lineEndSpan.
func isLineEnd(span *paperdoc.Span) bool {
	return span.LineBreak && span.Type == "text" && span.Style == nil && span.Text != nil && *span.Text == " "
}

// breaksName tells that one of the line ends stands inside one of the names.
func breaksName(content []*paperdoc.Span, names []string) bool {
	printed := contentText(content)
	letters := 0
	for _, span := range content {
		if isLineEnd(span) {
			before, behind := atLetter(printed, letters)
			if slices.ContainsFunc(names, func(name string) bool { return standsAcross(before, behind, name) }) {
				return true
			}
		}
		letters += utf8.RuneCountInString(spanLetters(span))
	}
	return false
}

func atLetter(text string, letters int) (before, behind string) {
	runes := []rune(text)
	return string(runes[:letters]), string(runes[letters:])
}

// standsAcross tells that a name begins at the end of one text and ends at the beginning of the next. What ends a name has a capital ("van der
// Waals"): words without one are an address the author wrote into the name, on a line of its own ("Ann Author\ of one house").
func standsAcross(before, behind, name string) bool {
	for at := range name {
		if at > 0 && strings.HasSuffix(before, name[:at]) && strings.HasPrefix(behind, name[at:]) && (hasCapital(name[at:]) || !hasCapital(name[:at])) {
			return true
		}
	}
	return false
}

func hasCapital(text string) bool { return strings.ContainsFunc(text, unicode.IsUpper) }

// withoutLineEnds is the content with a space in the words behind each line end in its place.
func withoutLineEnds(content []*paperdoc.Span) []*paperdoc.Span {
	joined := make([]*paperdoc.Span, 0, len(content))
	for at, span := range content {
		switch {
		case isLineEnd(span) && at+1 < len(content) && content[at+1].Type == "text" && content[at+1].Text != nil:
		case at > 0 && isLineEnd(content[at-1]) && span.Type == "text" && span.Text != nil:
			copied, words := *span, " "+*span.Text
			last := joined[max(len(joined)-1, 0):]
			if len(last) == 1 && last[0].Type == "text" && last[0].Text != nil && last[0].Style == span.Style && last[0].Script == nil && span.Script == nil {
				copied, words = *last[0], *last[0].Text+words
				joined = joined[:len(joined)-1]
			}
			copied.Text = &words
			joined = append(joined, &copied)
		default:
			joined = append(joined, span)
		}
	}
	return joined
}

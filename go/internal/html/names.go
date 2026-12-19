package html

import (
	stdhtml "html"
	"regexp"
	"strings"

	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/mathexport"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// Accessible names of links whose content gives none (WCAG 2.4.4, 4.1.2; plan accessibility
// §7.2.2): a formula without alttext or a space names nothing. The name is what the formula shows
// (WCAG 2.5.3 wants the visible label inside the name), else what the link leads to, so it stays
// mechanically true: an external link's target as written, a citation link's bibliography entry.

type citationLabel struct {
	name    string
	excerpt bool
}

func (l citationLabel) attributes() string {
	if l.name == "" {
		return ""
	}
	mark := ""
	if l.excerpt {
		mark = `data-relatex-repeat="citation-excerpt" `
	}
	return mark + `aria-label="` + htmlkit.Escape(l.name) + `"`
}

// citationName names a citation link made of a formula or a space: what the formula shows (a
// citation number set in math), else its bibliography entry.
func (p *Paper) citationName(content string, entry map[string]any) citationLabel {
	if shown := nameText(content); shown != "" {
		return citationLabel{name: shown}
	}
	return p.entryName(entry)
}

// linkName is an external link's name: the text its formula shows (WCAG 2.5.3 wants the visible
// label inside the name), else its target as a reader would say it, an e-mail address without its
// mailto: scheme.
func linkName(content, href string) string {
	if shown := nameText(content); shown != "" {
		return shown
	}
	if address, ok := strings.CutPrefix(href, "mailto:"); ok {
		return address
	}
	return href
}

var (
	markup = regexp.MustCompile(`<[^>]*>`)
	// annotations are a formula's TeX annotations (decision 100), which do not show.
	annotations = regexp.MustCompile(`(?s)<annotation[ >].*?</annotation>`)
	// invisibleOperators are U+2061–U+2064 (function application, invisible times...).
	invisibleOperators = strings.NewReplacer("\u2061", "", "\u2062", "", "\u2063", "", "\u2064", "")
)

// textContent is the text an element's HTML holds, its textContent with spaces collapsed, without
// a formula's annotation. A link's name is this text, so that the name contains the page's text
// exactly (WCAG 2.5.3): the invisible operators between a formula's letters stay, as they do in a
// browser's textContent. Without them a checker comparing the name with the page's text takes the
// letters of "https" or "et al" for separate words and finds the name lacking the visible text.
func textContent(content string) string {
	shown := stdhtml.UnescapeString(markup.ReplaceAllString(annotations.ReplaceAllString(content, ""), ""))
	return strings.Join(strings.Fields(shown), " ")
}

// nameText is textContent as a link's name carries it, of the link's content with its letters set
// apart (spacedLetters): the name and the visible text are the same words.
func nameText(content string) string {
	return textContent(spacedLetters(content))
}

// letterTokens are a formula's <mi> elements.
var letterTokens = regexp.MustCompile(`<mi[ >][^<]*</mi>`)

// spacedLetters puts a space (which MathML does not lay out) on either side of each <mi> showing a
// letter of the Mathematical Alphanumeric Symbols block, so that the link's visible text and its
// name split into the same words whatever axe makes of the letter. axe's label-content-name-mismatch
// joins a link's text nodes without spaces and then either keeps such a letter or drops it (its
// icon-ligature test, which depends on the page's fonts and on the formulas measured before it):
// with the letter kept, the text of H₁ is the one word "h1", which the name "𝐻 1" lacks; with it
// dropped, the text is "1", which the name "𝐻1" lacks. With the space the text is "h 1" or "1",
// both in the name "𝐻 1".
func spacedLetters(content string) string {
	return letterTokens.ReplaceAllStringFunc(content, func(token string) string {
		if strings.ContainsFunc(token, mathLetter) {
			return " " + token + " "
		}
		return token
	})
}

// mathLetter is whether r is a letter of the Mathematical Alphanumeric Symbols block (U+1D400 to
// U+1D7CD), not its digits.
func mathLetter(r rune) bool {
	return r >= 0x1D400 && r <= 0x1D7CD
}

// visibleText is the text an element's HTML shows: a formula's characters in reading order,
// without its annotation or invisible operators (a heading's or contents entry's name).
func visibleText(content string) string {
	return strings.Join(strings.Fields(invisibleOperators.Replace(textContent(content))), " ")
}

var (
	mathElementBlock = regexp.MustCompile(`(?s)<math\b[^>]*>.*?</math>`)
	mathOpenTag      = regexp.MustCompile(`^<math\b[^>]*>`)
	mathAltAttr      = regexp.MustCompile(`\balttext=(?:"([^"]*)"|'([^']*)')`)
)

// mathHeadingName returns a clean accessible name for a formula-only heading: each <math> element
// contributes its unescaped alttext attribute or mathexport.AltText so scripts, accents, and plain
// letters are preserved instead of flattening to raw Unicode glyphs or losing superscripts. Falls
// back to visibleText when no <math> element produces a name.
func mathHeadingName(content string) string {
	matches := mathElementBlock.FindAllString(content, -1)
	if len(matches) == 0 {
		return visibleText(content)
	}
	parts := make([]string, 0, len(matches))
	for _, element := range matches {
		if alt := mathElementAltText(element); alt != "" {
			parts = append(parts, alt)
		}
	}
	if len(parts) > 0 {
		return strings.Join(parts, " ")
	}
	return visibleText(content)
}

func mathElementAltText(element string) string {
	open := mathOpenTag.FindString(element)
	if match := mathAltAttr.FindStringSubmatch(open); match != nil {
		raw := match[1]
		if raw == "" {
			raw = match[2]
		}
		if alt := strings.TrimSpace(stdhtml.UnescapeString(raw)); alt != "" {
			return alt
		}
	}
	return mathexport.AltText(mathexport.ParseRaw(element))
}

// nameless is whether a link made of this span would have no accessible name: a formula, or text
// that is only spaces.
func nameless(span *paperdoc.Span) bool {
	switch span.Type {
	case "math":
		return true
	case "text":
		return span.Text == nil || strings.TrimSpace(*span.Text) == ""
	}
	return false
}

// entryNameLength is the most characters of an entry's text a citation link's name repeats.
const entryNameLength = 80

// entryName names a citation link by its bibliography entry: "Reference: " and the entry's text,
// cut at a word boundary within entryNameLength characters; the entry's key when it has no text.
func (p *Paper) entryName(entry map[string]any) citationLabel {
	text := p.entryText(entry)
	if text == "" {
		return citationLabel{name: "Reference " + toS(entry["key"])}
	}
	return citationLabel{name: "Reference: " + cutEntry(text), excerpt: true}
}

// labelName names a citation link whose text is only its entry's printed label ("12", "DJ17"),
// which alone does not say what it leads to (WCAG 2.4.4; decision 168): "Reference <label>: " and
// the entry's text without its leading label, cut as entryName cuts it, or "Reference <label>"
// when the entry has no other text. The name starts with the visible label (WCAG 2.5.3). Text
// that is not the bare label (author-year text, a note), a glyph read by its name, and a document
// not in English (the word is English) get none.
func (p *Paper) labelName(span *paperdoc.Span, link, entry map[string]any) citationLabel {
	if span.Type != "text" || !p.english() {
		return citationLabel{}
	}
	if span.GlyphName != nil {
		return citationLabel{}
	}
	label := strings.Join(strings.Fields(mustString(span.Text, "text")), " ")
	number, _ := link["number"].(string)
	if label == "" || label != number {
		return citationLabel{}
	}
	body := withoutLabel(p.entryText(entry), label)
	if body == "" {
		return citationLabel{name: "Reference " + label}
	}
	return citationLabel{name: "Reference " + label + ": " + cutEntry(body), excerpt: true}
}

// entryText is the text of an entry's first block, its spaces collapsed.
func (p *Paper) entryText(entry map[string]any) string {
	var builder strings.Builder
	for _, span := range p.node(toS(fetchList(entry, "blocks")[0])).Content {
		if span.Text != nil {
			builder.WriteString(*span.Text)
		}
	}
	return strings.Join(strings.Fields(builder.String()), " ")
}

// withoutLabel is an entry's text without the label it opens with: "[12] ", "(12) ", "12. " or
// "12 " (the name already says the label once).
func withoutLabel(text, label string) string {
	for _, form := range []string{"[" + label + "]", "(" + label + ")", label + ".", label} {
		rest, found := strings.CutPrefix(text, form)
		if found && (rest == "" || strings.HasPrefix(rest, " ")) {
			return strings.TrimPrefix(rest, " ")
		}
	}
	return text
}

// cutEntry is an entry's text cut at a word boundary within entryNameLength characters.
func cutEntry(entry string) string {
	text := []rune(entry)
	if len(text) <= entryNameLength {
		return entry
	}
	cut := string(text[:entryNameLength])
	if space := strings.LastIndex(cut, " "); space > 0 {
		cut = cut[:space]
	}
	return cut + "…"
}

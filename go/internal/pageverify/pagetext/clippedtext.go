package pagetext

import (
	"bytes"
	"html"
	"math"
	"regexp"
	"strconv"
	"strings"
)

var (
	spanFont      = regexp.MustCompile(`^<span font="([^"]*)"`)
	numberedGlyph = regexp.MustCompile(`^\s*<g unicode="([^"]*)" glyph="(\d+)" x="([^"]+)" y="([^"]+)"`)
	// furtherGlyph is a further character of the glyph before it: it has no number of its own.
	furtherGlyph = regexp.MustCompile(`^\s*<g unicode="([^"]*)" x="[^"]+" y="[^"]+" adv="0"`)
)

// glyphPlace is a place on a page, in hundredths of a point.
type glyphPlace struct{ page, across, down int }

func placeOnPage(page int, across, down float64) glyphPlace {
	return glyphPlace{page, int(math.Round(across * 100)), int(math.Round(down * 100))}
}

// near is whether the place is one of a set, but for how the two readings of mutool round it.
func (p glyphPlace) near(set map[glyphPlace]bool) bool {
	for across := -1; across <= 1; across++ {
		for down := -1; down <= 1; down++ {
			if set[glyphPlace{p.page, p.across + across, p.down + down}] {
				return true
			}
		}
	}
	return false
}

// WithClippedText is mutool's structured text with what it leaves out of a text that is drawn as a clip, as links in layers are
// (books/0006). Of a ligature that the font names by several letters it writes the first alone ("Diferential", mutool 1.28): the trace has
// the others where the same glyph is drawn as text. A raised sign that begins the clip, the mark of a note, it leaves out altogether.
func WithClippedText(text []byte, trace string) []byte {
	clips := readClips(trace)
	letters, signs := clips.furtherLetters(), clips.absent(text)
	if len(letters) == 0 && len(signs) == 0 {
		return text
	}
	var out, missing bytes.Buffer
	out.Grow(len(text))
	page := 0
	for line := range bytes.Lines(text) {
		found := charLine.FindSubmatch(line)
		named := found != nil && len(found[2]) > 0 && bytes.Equal(found[2], found[3]) && len(bytes.TrimSpace(found[1])) > 0
		if !named {
			out.Write(missing.Bytes())
		}
		missing.Reset()
		out.Write(line)
		if opened := pageLine.FindSubmatch(line); opened != nil {
			page = int(number(string(opened[1])))
		}
		if found == nil || named {
			continue
		}
		at := placeOnPage(page, number(string(found[4])), number(string(found[5])))
		for _, char := range letters[at] {
			missing.Write(furtherChar(char, found))
		}
		missing.WriteString(signs[at])
		delete(signs, at)
	}
	return out.Bytes()
}

// furtherChar is the line of a further character, as mutool writes one: without width, where the character before it ends.
func furtherChar(char rune, before [][]byte) []byte {
	ends, down := string(before[3]), string(before[5])
	corner := ends + " " + down
	return []byte(`<char c="` + html.EscapeString(string(char)) + `" quad="` + strings.Join([]string{corner, corner, corner, corner}, " ") +
		`" x="` + ends + `" y="` + down + "\"/>\n")
}

// clippedSign is a sign drawn as a clip, on its page, with the glyph drawn before it.
type clippedSign struct {
	at, after    glyphPlace
	char         string
	across, down float64
}

// line is the sign as mutool writes one, without the letters' height, which no reader asks for.
func (s clippedSign) line() string {
	left, right, down := pointsText(s.across), pointsText(s.across+leastWidth), pointsText(s.down)
	return `<char c="` + s.char + `" quad="` + strings.Join([]string{left, down, right, down, left, down, right, down}, " ") + `" x="` + left + `" y="` + down + "\"/>\n"
}

// leastWidth tells a sign of its own from a further letter of a ligature, which has no width.
const leastWidth = 0.1

func pointsText(points float64) string { return strconv.FormatFloat(points, 'f', 5, 64) }

// fontGlyph is a glyph of a font by its number, the same in every subset of the font.
type fontGlyph struct{ font, number string }

// clipReader reads the texts of a trace that are drawn as a clip.
type clipReader struct {
	page      int
	transform matrix
	clip      bool
	font      string
	// last is the glyph read last, further its letters after the first.
	last    fontGlyph
	further string
	// letters are the further letters of a glyph where it is drawn as text, clipped the glyphs drawn as a clip.
	letters map[fontGlyph]string
	clipped map[glyphPlace]fontGlyph
	// signs are the signs drawn as a clip, before is the place of the glyph drawn last on the page.
	signs  []clippedSign
	before glyphPlace
}

func readClips(trace string) *clipReader {
	r := &clipReader{letters: map[fontGlyph]string{}, clipped: map[glyphPlace]fontGlyph{}}
	for line := range strings.SplitSeq(trace, "\n") {
		r.take(line, strings.TrimSpace(line))
	}
	return r
}

// absent are the signs drawn as a clip that the structured text does not have, by the glyph they are drawn behind.
func (r *clipReader) absent(text []byte) map[glyphPlace]string {
	found := map[glyphPlace]string{}
	if len(r.signs) == 0 {
		return found
	}
	written, page := map[glyphPlace]bool{}, 0
	for line := range bytes.Lines(text) {
		if opened := pageLine.FindSubmatch(line); opened != nil {
			page = int(number(string(opened[1])))
		}
		if char := charLine.FindSubmatch(line); char != nil && strings.TrimSpace(html.UnescapeString(string(char[1]))) != "" {
			written[placeOnPage(page, number(string(char[4])), number(string(char[5])))] = true
		}
	}
	for _, sign := range r.signs {
		if !sign.at.near(written) {
			found[sign.after] += sign.line()
			written[sign.at] = true
		}
	}
	return found
}

// furtherLetters are the further letters of each glyph that is drawn as a clip, as the same glyph has them where it is drawn as text.
func (r *clipReader) furtherLetters() map[glyphPlace]string {
	found := map[glyphPlace]string{}
	for at, glyph := range r.clipped {
		if letters := r.letters[glyph]; letters != "" {
			found[at] = letters
		}
	}
	return found
}

func (r *clipReader) take(line, trimmed string) {
	switch {
	case strings.HasPrefix(trimmed, "<g "):
		r.glyph(line)
	case strings.HasPrefix(trimmed, "<span"):
		if found := spanFont.FindStringSubmatch(trimmed); found != nil {
			r.font = subset.ReplaceAllString(found[1], "")
		}
	case strings.HasPrefix(trimmed, "<page "):
		if found := pageStart.FindStringSubmatch(line); found != nil {
			r.page = int(number(found[1]))
		}
	default:
		if found := textStart.FindStringSubmatch(line); found != nil {
			r.transform, _ = readMatrix(found[2])
			r.clip = found[1] == "clip_text"
		}
	}
}

func (r *clipReader) glyph(line string) {
	if found := furtherGlyph.FindStringSubmatch(line); found != nil {
		// A font may name selectors behind a sign, which print nothing.
		if char := html.UnescapeString(found[1]); !r.clip && anyLetter.MatchString(char) {
			r.further += char
			r.letters[r.last] = r.further
		}
		return
	}
	found := numberedGlyph.FindStringSubmatch(line)
	if found == nil {
		return
	}
	r.last, r.further = fontGlyph{r.font, found[2]}, ""
	across, down := r.transform.apply(number(found[3]), number(found[4]))
	at := placeOnPage(r.page, across, down)
	if r.clip {
		r.clipped[at] = r.last
		if strings.TrimSpace(html.UnescapeString(found[1])) != "" && r.before.page == r.page {
			r.signs = append(r.signs, clippedSign{at: at, after: r.before, char: found[1], across: across, down: down})
		}
	}
	r.before = at
}

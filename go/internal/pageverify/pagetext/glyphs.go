package pagetext

import (
	"html"
	"math"
	"regexp"
	"strings"
)

// The glyphs a PDF draws on a page, from mutool's trace, to read the text under a link's rectangle
// (pdf_trace_glyphs.rb): each glyph's text and the centre of its box, origin at the top left. Its repairs of
// fonts without a character map and its clipping of glyphs outside a clip's box are not carried over.

type traceGlyph struct {
	char      string
	x, y      float64
	direction int
	// part is 0 for a drawn glyph, 1, 2, ... for the further characters it draws (a ligature's).
	part int
}

// How far above its baseline, in em, a glyph is read.
const raiseEm = 0.1

var (
	textStart = regexp.MustCompile(`^\s*<(fill_text|stroke_text|clip_text|clip_stroke_text)\b.*\btransform="([^"]+)"`)
	spanStart = regexp.MustCompile(`^\s*<span\b.*\btrm="([^"]+)"`)
	glyphLine = regexp.MustCompile(`^\s*<g unicode="([^"]*)".*\bx="([^"]+)" y="([^"]+)" adv="([^"]+)"`)
)

type glyphReader struct {
	found     map[int][]traceGlyph
	page      int
	transform matrix
	trm       []string
	inText    bool
	// held are the glyphs drawn only to clip: they print when something is painted through the clip.
	held     []traceGlyph
	clipping bool
	lastX    float64
	lastY    float64
	last     traceGlyph
	haveLast bool
	// letters are the further letters of the ligatures drawn as a clip (WithClippedText).
	letters map[glyphPlace]string
}

// readGlyphs gives the glyphs of each page of the trace.
func readGlyphs(trace string) map[int][]traceGlyph {
	r := &glyphReader{found: map[int][]traceGlyph{}, letters: readClips(trace).furtherLetters()}
	for line := range strings.SplitSeq(trace, "\n") {
		r.take(line)
	}
	return r.found
}

func (r *glyphReader) take(line string) {
	trimmed := strings.TrimSpace(line)
	switch {
	case strings.HasPrefix(trimmed, "<g "):
		r.add(line)
	case strings.HasPrefix(trimmed, "<span"):
		if found := spanStart.FindStringSubmatch(line); found != nil {
			r.trm = strings.Fields(found[1])
		}
	case strings.HasPrefix(trimmed, "</fill_text"), strings.HasPrefix(trimmed, "</stroke_text"), strings.HasPrefix(trimmed, "</clip_"):
		r.inText, r.clipping = false, false
	case strings.HasPrefix(trimmed, "<pop_clip"):
		r.held = r.held[:0]
	case strings.HasPrefix(trimmed, "<page "):
		if found := pageStart.FindStringSubmatch(line); found != nil {
			r.page = int(number(found[1]))
		}
	default:
		r.takeText(line, trimmed)
	}
}

func (r *glyphReader) takeText(line, trimmed string) {
	found := textStart.FindStringSubmatch(line)
	if found != nil {
		if transform, ok := readMatrix(found[2]); ok {
			r.transform, r.inText, r.clipping = transform, true, strings.HasPrefix(found[1], "clip")
		}
	}
	// Something is painted: the glyphs held on the clip print.
	if (strings.HasPrefix(trimmed, "<fill_") || strings.HasPrefix(trimmed, "<stroke_")) && len(r.held) > 0 {
		r.found[r.page] = append(r.found[r.page], r.held...)
		r.held = r.held[:0]
	}
}

func (r *glyphReader) add(line string) {
	found := glyphLine.FindStringSubmatch(line)
	if !r.inText || len(r.trm) < 4 || found == nil {
		return
	}
	char := html.UnescapeString(found[1])
	if strings.TrimSpace(char) == "" {
		return
	}
	x, y, advance := number(found[2]), number(found[3]), number(found[4])
	own := r.glyph(char, x, y, advance)
	// A character a glyph draws after its first (of a ligature) has the drawn glyph's centre.
	if advance == 0 && r.haveLast && r.lastX == x && r.lastY == y {
		own.x, own.y, own.direction, own.part = r.last.x, r.last.y, r.last.direction, r.last.part+1
	}
	r.lastX, r.lastY, r.last, r.haveLast = x, y, own, true
	if r.clipping {
		r.held = append(r.held, own)
		r.ligature(x, y)
		return
	}
	r.found[r.page] = append(r.found[r.page], own)
}

func (r *glyphReader) glyph(char string, x, y, advance float64) traceGlyph {
	a, b, c, d := number(r.trm[0]), number(r.trm[1]), number(r.trm[2]), number(r.trm[3])
	across := advance / 2
	cx := x + float64(across*a) + float64(raiseEm*c)
	cy := y + float64(across*b) + float64(raiseEm*d)
	shownX, shownY := r.transform.apply(cx, cy)
	t := r.transform
	angle := math.Atan2(float64(t[1]*a)+float64(t[3]*b), float64(t[0]*a)+float64(t[2]*b)) * 180 / math.Pi
	return traceGlyph{char: char, x: shownX, y: shownY, direction: (int(math.Round(angle)) + 360) % 360}
}

// ligature adds the letters after the first of a ligature drawn as a clip, for which the trace has the first alone.
func (r *glyphReader) ligature(x, y float64) {
	across, down := r.transform.apply(x, y)
	for _, char := range r.letters[placeOnPage(r.page, across, down)] {
		r.last.char, r.last.part = string(char), r.last.part+1
		r.held = append(r.held, r.last)
	}
}

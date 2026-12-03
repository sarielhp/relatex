package svgoutline

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/rubyuri"
)

// overprint is PDFGlyphOutlines::OVERPRINT: how far apart \pmb overprint copies of one glyph
// may be (points).
const overprint = 0.5

// paintOperations is PDFGlyphOutlines::PAINT.
var paintOperations = []string{"fill_text", "clip_text", "stroke_text"}

// fontPrefix is what MuPDF's structured text leaves out of a paint trace's font name: everything
// through the first "+", a subset tag ("ABCDEF+") or another prefix ("CIDFont+F1" is F1 there,
// papers3/0726), once: "BHWZGQ+CIDFont+F1" is CIDFont+F1 there (papers/0217). A structured-text
// font name is already without it, so it is compared as it is.
var fontPrefix = regexp.MustCompile(`\A[^+]*\+`)

// validator is PDFGlyphOutlines.new(svg) for validate!: the binding of a page's glyphs to
// its SVG glyph uses, checked glyph by glyph.
type validator struct {
	svg        *Outlines
	used       map[int64]bool
	paintUsed  map[int64]bool
	fonts      map[string]string
	paths      map[string][2]string
	glyphPaths map[string]string
	previous   *Glyph
	// spaces are the baselines of the glyphs bound as synthetic spaces (spaceAt).
	spaces [][2]float64
	// usePaint is the paint bound to each bound use (strokedUse).
	usePaint map[int64]*Paint
	// useGlyph is the glyph bound to each bound use (merge.go).
	useGlyph map[int64]*Glyph
}

// paintFont is a paint record's font name as the structured text writes it.
func paintFont(name string) string {
	return fontPrefix.ReplaceAllString(glyphFont(name), "")
}

// glyphFont is a structured-text glyph's font name.
func glyphFont(name string) string {
	if name == "" {
		fail("Invalid native outline font name")
	}
	return name
}

func requireGlyphText(g *Glyph) string {
	if !g.HasText {
		if g.InvalidText != nil {
			failInvalidText(g.InvalidText)
		}
		failMissingKey("text")
	}
	return g.Text
}

func requirePaintText(p *Paint) string {
	if !p.HasText {
		if p.InvalidText != nil {
			failInvalidText(p.InvalidText)
		}
		failMissingKey("text")
	}
	return p.Text
}

// blank is /\A\s+\z/ (Ruby's ASCII \s).
func blank(text string) bool {
	if text == "" {
		return false
	}
	for index := range len(text) {
		if !strings.ContainsRune(" \t\n\v\f\r", rune(text[index])) {
			return false
		}
	}
	return true
}

// spaceText is a glyph's text as the paint trace spells it: one blank character is a space. A
// matplotlib figure in ArialMT paints its space glyph under an ActualText of a no-break space
// (papers3/0565), or of a newline that ends a label line (papers/0057, papers/0098); the paint
// trace and the page SVG record the glyph's own " ", MuPDF's structured text the ActualText.
// The two are one blank glyph.
func spaceText(text string) string {
	if text == "\u00a0" || (len(text) == 1 && blank(text)) {
		return " "
	}
	return text
}

// drawnFirst is the first character of the text a paint's glyph draws, as the page SVG spells it:
// its drawn_text when the paint's text is a replacement (/ActualText, layout's actualText), else its
// text.
func drawnFirst(paint *Paint) string {
	drawn := requirePaintText(paint)
	if paint.HasDrawnText {
		if paint.InvalidDrawn != nil {
			failInvalidText(paint.InvalidDrawn)
		}
		drawn = paint.DrawnText
	}
	value := spaceText(drawn)
	if value == "" {
		return ""
	}
	_, size := utf8.DecodeRuneInString(value)
	return spaceText(value[:size])
}

// mark is /\A\p{Mn}\z/: one nonspacing mark.
func mark(text string) bool {
	character, size := utf8.DecodeRuneInString(text)
	return size == len(text) && size > 0 && unicode.Is(unicode.Mn, character)
}

func syntheticSpace(glyph *Glyph) *OutlineBinding {
	if !blank(requireGlyphText(glyph)) {
		fail("Only whitespace may lack native glyph paint")
	}
	return &OutlineBinding{Status: "synthetic_space", BoundsPresent: true}
}

func (v *validator) validateBinding(glyph *Glyph) {
	binding := glyph.OutlineBinding
	if binding == nil {
		failMissingKey("outline_binding")
	}
	switch binding.Status {
	case "synthetic_space":
		syntheticSpace(glyph)
		if !rawBindingMatchesSynthetic(binding) {
			fail("Invalid synthetic space binding")
		}
		v.spaces = append(v.spaces, glyph.Baseline)
	case outsidePage:
		v.validateOffPage(glyph, binding)
	case invisibleText:
		v.validateInvisible(glyph, binding)
	default:
		v.validatePainted(glyph, binding)
	}
	if !rawInkQuadMatches(glyph, binding) {
		fail("Glyph ink quad differs from measured outline")
	}
	v.previous = glyph
}

func (v *validator) validatePainted(glyph *Glyph, binding *OutlineBinding) {
	if !binding.HasUse || binding.InvalidUse || binding.Use < 0 || v.used[binding.Use] {
		fail("Invalid or reused SVG glyph placement")
	}
	index := binding.Use
	v.used[index] = true
	if index >= int64(len(v.svg.TypedUses)) {
		fail("Dangling SVG glyph placement")
	}
	native := v.svg.TypedUses[index]
	if !rawBindingMatchesUse(binding, native) {
		fail("Glyph outline differs from retained SVG")
	}
	if !binding.HasPaintKey || binding.Paint == nil {
		fail("expected an object, got <nil>")
	}
	paint := binding.Paint
	v.usePaint[index], v.useGlyph[index] = paint, glyph
	v.validatePaint(paint)
	glyphText := spaceText(requireGlyphText(glyph))
	if paintFont(paint.Font) != glyphFont(glyph.Font) ||
		spaceText(requirePaintText(paint)) != glyphText ||
		glyphText == "" || spaceText(native.Text) != drawnFirst(paint) ||
		!slices.Contains(paintOperations, paint.Operation) ||
		!closeMatrix(paint.Matrix, native.Matrix) || !closePair(matrixOrigin(paint.Matrix), paint.Baseline) {
		fail("SVG outline and native glyph identities differ")
	}
	if !binding.HasOriginBinding {
		failMissingKey("origin_binding")
	}
	v.validateOrigin(glyph, paint, binding.OriginBinding)
	v.bindFont(paint.Font, native.Path)
	v.bindPath(paint, native.Path)
}

func (v *validator) validatePaint(paint *Paint) {
	validateRawPaintNumbers(paint)
	if !paint.HasIndex || paint.Index < 0 || v.paintUsed[paint.Index] || !paint.HasGlyph || paint.Glyph == "" {
		fail("Invalid or reused native glyph paint identity")
	}
	v.paintUsed[paint.Index] = true
}

func (v *validator) validateOrigin(glyph *Glyph, paint *Paint, origin string) {
	if !rawUnicodeMatchesPaint(glyph, paint) {
		fail("Glyph outline and Unicode paint bindings differ")
	}
	valid := false
	switch origin {
	case "paint_origin":
		valid = closePair(paint.Baseline, glyph.Baseline)
	case "previous_paint_pen":
		valid = v.combiningOrigin(glyph, paint)
	}
	if !valid {
		fail("Glyph structured/paint origin binding differs")
	}
}

// overprintCopies is how many other uses of a bound glyph's outline overprint it (same outline and scale,
// shifted by at most the overprint tolerance): a bold set with \pmb draws its glyph three times, and the
// paints of the two extra copies come between the glyph and the mark that follows it. Such copies are
// the only paints allowed between a glyph and its mark (combiningOrigin).
func (v *validator) overprintCopies(binding *OutlineBinding) int64 {
	if binding == nil || !binding.HasUse || binding.Use < 0 || binding.Use >= int64(len(v.svg.TypedUses)) {
		return 0
	}
	index := binding.Use
	bound := v.svg.TypedUses[index]
	copies := int64(0)
	for position, entry := range v.svg.TypedUses {
		if int64(position) != index && entry.Path == bound.Path &&
			(overprinted(entry, []Use{bound}) || fakeBold(entry, []Use{bound})) &&
			CloseFloats(entry.Matrix[:4], bound.Matrix[:4]) {
			copies++
		}
	}
	return copies
}

// combiningOrigin: MuPDF 1.28.2 places a nonspacing mark at the previous pen in structured
// text, even when its physical glyph origin differs. Require exact paint adjacency and that
// pen, not a nearest-glyph or distance heuristic.
func (v *validator) combiningOrigin(glyph *Glyph, paint *Paint) bool {
	if !mark(requireGlyphText(glyph)) || v.previous == nil || !rawLinesEqual(glyph, v.previous) {
		return false
	}
	binding := v.previous.OutlineBinding
	if binding == nil || binding.Paint == nil {
		return false
	}
	previous := binding.Paint
	if paint.Index <= previous.Index || paint.Index-previous.Index-1 > v.overprintCopies(binding) {
		return false
	}
	if !glyph.HasMetricQuad {
		return false
	}
	q := glyph.MetricQuad
	if !CloseFloats(q[0:2], q[2:4]) || !CloseFloats(q[4:6], q[6:8]) {
		return false
	}
	// The pieces of an extensible delimiter (\left\|) are marks that MuPDF all places at the
	// pen before the first piece: a mark after a mark keeps its structured position.
	sharedPen := closePair(v.previous.Baseline, glyph.Baseline)
	if v.stackedMark() {
		return sharedPen
	}
	// The same holds when the first piece's own origin is that pen (an extensible arrow accent
	// after a comma, books/0003 page 500): the first piece binds at its paint origin.
	if sharedPen && mark(requireGlyphText(v.previous)) {
		return true
	}
	pen := [2]float64{previous.Baseline[0] + previous.Advance[0], previous.Baseline[1] + previous.Advance[1]}
	return closePair(pen, glyph.Baseline)
}

func (v *validator) stackedMark() bool {
	binding := v.previous.OutlineBinding
	return binding != nil && mark(requireGlyphText(v.previous)) && binding.OriginBinding == "previous_paint_pen"
}

// prefix is path.rpartition('_').first.
func prefix(path string) string {
	if index := strings.LastIndexByte(path, '_'); index >= 0 {
		return path[:index]
	}
	return ""
}

func (v *validator) bindFont(font string, path string) {
	key := prefix(path)
	if known, ok := v.fonts[key]; ok && known != font {
		fail("SVG glyph font identity conflicts")
	}
	v.fonts[key] = font
}

func inspectPair(pair [2]string, seen bool) string {
	if !seen {
		return "nil"
	}
	return "[" + rubyuri.Inspect(pair[0]) + ", " + rubyuri.Inspect(pair[1]) + "]"
}

// glyphPathKey is a paint glyph identity within the SVG font of path.
func glyphPathKey(identity [2]string, path string) string {
	return fmt.Sprintf("%s\x00%s\x00%s", identity[0], identity[1], prefix(path))
}

func (v *validator) bindPath(paint *Paint, path string) {
	identity := [2]string{paint.Font, paint.Glyph}
	key := glyphPathKey(identity, path)
	known, seen := v.paths[path]
	glyphPath, mapped := v.glyphPaths[key]
	if (seen && known != identity) || (mapped && glyphPath != path) {
		fail("SVG glyph mapping conflicts: %s %s; previous %s, %s", path, inspectPair(identity, true), inspectPair(known, seen), glyphPath)
	}
	v.paths[path] = identity
	v.glyphPaths[key] = path
}

// verifyCoverage: every SVG glyph placement belongs to a text glyph, except repaints (repaint.go)
// and overprints: \pmb paints its glyph three times, a fraction of a point apart, under one text glyph.
func (v *validator) verifyCoverage() {
	bound, copies := map[string][]Use{}, map[string][]Use{}
	unbound, all := []Use{}, []Use{}
	for _, entry := range v.svg.TypedUses {
		if v.used[entry.Use] {
			outline := v.svg.outline(entry)
			bound[entry.Path] = append(bound[entry.Path], entry)
			copies[outline] = append(copies[outline], entry)
			all = append(all, entry)
		} else {
			unbound = append(unbound, entry)
		}
	}
	stacked, merged := stackedPieces(unbound, bound), v.mergedCopies(unbound)
	for _, entry := range unbound {
		same := bound[entry.Path]
		repainted := func(other Use) bool { return v.svg.repaintedUse(entry, other) }
		if stacked[entry.Use] || merged[entry.Use] || v.spaceAt(entry) || overprinted(entry, same) || stackedFontCompanion(entry, all) ||
			slices.ContainsFunc(same, func(other Use) bool {
				return repaintedBlank(entry, other) || v.svg.strokedUse(entry, other, v.usePaint[other.Use]) ||
					v.svg.hiddenUse(entry, other) || v.svg.inklessCopy(entry, other)
			}) || slices.ContainsFunc(copies[v.svg.outline(entry)], repainted) {
			continue
		}
		fail("SVG glyph placement coverage differs")
	}
}

// spaceAt: entry is a space outline (it paints no ink) at the very origin of a glyph bound as a
// synthetic space. In papers6/0741 the paint trace has a Helvetica space at the pen after an "r" and the
// structured text the relatex reads has a Times space glyph at that pen (no Helvetica one, though a
// second Helvetica space 0.2 pt away is bound): no paint of the glyph's font is there, and the use
// belongs to the space at its origin. Why the structured text lacks the Helvetica character is not
// established (no hand-written case reproduces it); the rule only accounts for ink-free outlines.
func (v *validator) spaceAt(entry Use) bool {
	if entry.Status != "empty_outline" {
		return false
	}
	origin := matrixOrigin(entry.Matrix)
	return slices.ContainsFunc(v.spaces, func(space [2]float64) bool { return closePair(space, origin) })
}

// repaintedBlank: an outline-less glyph (a space) placed twice at one spot paints nothing.
func repaintedBlank(entry, other Use) bool {
	return entry.Status == "empty_outline" && entry.Path == other.Path && closeMatrix(entry.Matrix, other.Matrix)
}

func overprinted(entry Use, bound []Use) bool {
	scale, shift := entry.Matrix[:4], entry.Matrix[4:]
	for _, other := range bound {
		otherScale, otherShift := other.Matrix[:4], other.Matrix[4:]
		if !CloseFloats(scale, otherScale) || CloseFloats(shift, otherShift) {
			continue
		}
		if abs(shift[0]-otherShift[0]) <= overprint && abs(shift[1]-otherShift[1]) <= overprint {
			return true
		}
	}
	return false
}

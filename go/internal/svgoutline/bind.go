package svgoutline

import (
	"math"
	"sort"
	"strings"
)

// Paint is one glyph record from the PDF paint trace.
type Paint struct {
	Index             int64
	HasIndex          bool
	Glyph             string
	HasGlyph          bool
	Text              string
	HasText           bool
	InvalidText       any
	DrawnText         string
	HasDrawnText      bool
	InvalidDrawn      any
	Font              string
	HasFont           bool
	Operation         string
	HasOperation      bool
	Matrix            [6]float64
	HasMatrix         bool
	MatrixValid       bool
	Baseline          [2]float64
	HasBaseline       bool
	BaselineValid     bool
	Advance           [2]float64
	HasAdvance        bool
	AdvanceValid      bool
	Fill              string
	HasFill           bool
	LineWidth         float64
	DeviceLineWidth   float64
	HasLineWidth      bool
	StrokeLineWidth   float64
	StrokeDeviceWidth float64
	HasStrokeWidths   bool
	raw               map[string]any
}

// GlyphComponent is one structured-text component of a multi-character glyph.
type GlyphComponent struct {
	Text        string
	Baseline    [2]float64
	HasBaseline bool
}

// OutlineBinding is the bound SVG outline or unplaced status attached to a glyph.
type OutlineBinding struct {
	Status           string
	Use              int64
	HasUse           bool
	InvalidUse       bool
	Path             string
	Text             string
	Matrix           [6]float64
	HasMatrix        bool
	Bounds           [4]float64
	HasBounds        bool
	BoundsPresent    bool
	InvalidBounds    bool
	Paint            *Paint
	HasPaintKey      bool
	OriginBinding    string
	HasOriginBinding bool
	raw              map[string]any
}

// Glyph is one structured-text character being bound or validated against SVG outlines.
type Glyph struct {
	ID                   string
	HasID                bool
	Line                 int64
	HasLine              bool
	rawLine              any
	Text                 string
	HasText              bool
	InvalidText          any
	Font                 string
	HasFont              bool
	MetricQuad           [8]float64
	HasMetricQuad        bool
	InkQuad              [8]float64
	HasInkQuad           bool
	Baseline             [2]float64
	HasBaseline          bool
	UnicodeBinding       *Paint
	HasRawUnicodeBinding bool
	rawUnicodeBinding    any
	UnicodeComponents    []GlyphComponent
	OutlineBinding       *OutlineBinding
	raw                  map[string]any
}

// pointIndex is PointIndex: entries by a 2D point, in cells of one unit. near returns, in
// their original order, the entries in the point's cell or a neighboring one, a superset of
// every entry closer than one unit on both axes; callers filter it with their exact test.
type pointIndex[T any] struct {
	cells map[[2]int64][]indexedEntry[T]
}

type indexedEntry[T any] struct {
	index int
	entry T
}

func newPointIndex[T any](entries []T, point func(T) [2]float64) *pointIndex[T] {
	p := &pointIndex[T]{cells: map[[2]int64][]indexedEntry[T]{}}
	for index, entry := range entries {
		cell := cellOf(point(entry))
		p.cells[cell] = append(p.cells[cell], indexedEntry[T]{index, entry})
	}
	return p
}

func cellOf(point [2]float64) [2]int64 {
	return [2]int64{int64(math.Floor(point[0])), int64(math.Floor(point[1]))}
}

func (p *pointIndex[T]) near(point [2]float64) []T {
	if p == nil {
		return nil
	}
	center := cellOf(point)
	found := []indexedEntry[T]{}
	for dx := int64(-1); dx <= 1; dx++ {
		for dy := int64(-1); dy <= 1; dy++ {
			found = append(found, p.cells[[2]int64{center[0] + dx, center[1] + dy}]...)
		}
	}
	sort.Slice(found, func(a, b int) bool { return found[a].index < found[b].index })
	result := make([]T, len(found))
	for index, item := range found {
		result[index] = item.entry
	}
	return result
}

// binder is PDFGlyphOutlines.new(svg, paint:) for bind: the validation state, the painted
// glyphs by font and text, and the SVG uses by text, each indexed by position.
type binder struct {
	*validator
	painted     map[string][]*Paint
	all         []*Paint
	paintedNear map[string]*pointIndex[*Paint]
	candidates  map[string]*pointIndex[Use]
	// byIndex is every paint by its index (stroke runs, overpaint.go); pending is the structured glyphs
	// by key in binding order, and seen how many of them are bound or being bound (inPaintOrder).
	byIndex map[int64]*Paint
	pending map[string][]*Glyph
	seen    map[string]int
}

func newValidator(svg []byte) *validator {
	return &validator{
		svg:        reading(svg),
		used:       map[int64]bool{},
		paintUsed:  map[int64]bool{},
		fonts:      map[string]string{},
		paths:      map[string][2]string{},
		glyphPaths: map[string]string{},
		usePaint:   map[int64]*Paint{},
		useGlyph:   map[int64]*Glyph{},
	}
}

// paintKey is a paint's (or a structured glyph's) font name as the structured text writes it, with
// its text.
func paintKey(font, text string) string { return font + "\x00" + spaceText(text) }

func glyphKey(glyph *Glyph) string {
	return paintKey(glyphFont(glyph.Font), requireGlyphText(glyph))
}

func matrixOrigin(m [6]float64) [2]float64 { return [2]float64{m[4], m[5]} }

// BindTyped binds typed glyphs to typed paints and SVG outlines.
func BindTyped(svg []byte, painted []*Paint, glyphs []*Glyph) []*Glyph {
	b := &binder{
		validator:   newValidator(svg),
		painted:     map[string][]*Paint{},
		paintedNear: map[string]*pointIndex[*Paint]{},
		candidates:  map[string]*pointIndex[Use]{},
		all:         painted,
		byIndex:     map[int64]*Paint{},
		pending:     map[string][]*Glyph{},
		seen:        map[string]int{},
	}
	for _, p := range painted {
		key := paintKey(paintFont(p.Font), requirePaintText(p))
		b.painted[key] = append(b.painted[key], p)
		b.byIndex[p.Index] = p
	}
	for _, g := range glyphs {
		key := glyphKey(g)
		b.pending[key] = append(b.pending[key], g)
	}
	for key, entries := range b.painted {
		b.paintedNear[key] = newPointIndex(entries, func(entry *Paint) [2]float64 { return entry.Baseline })
	}
	uses := map[string][]Use{}
	for _, use := range b.svg.TypedUses {
		name := spaceText(use.Text)
		uses[name] = append(uses[name], use)
	}
	for name, entries := range uses {
		b.candidates[name] = newPointIndex(entries, func(entry Use) [2]float64 { return matrixOrigin(entry.Matrix) })
	}
	result := make([]*Glyph, 0, len(glyphs))
	for _, g := range glyphs {
		measured := b.bindGlyph(g)
		b.validateBinding(measured)
		result = append(result, measured)
	}
	b.verifyCoverage()
	return result
}

func (b *binder) bindGlyph(glyph *Glyph) *Glyph {
	paint, origin := b.physicalGlyph(glyph)
	var binding *OutlineBinding
	if paint != nil {
		binding = b.invisibleBinding(paint)
		if binding == nil {
			binding = b.offPageBinding(glyph, paint)
		}
		if binding == nil {
			binding = b.bindPaint(paint, glyph.ID)
		}
		binding.OriginBinding = origin
		binding.HasOriginBinding = true
	} else {
		binding = syntheticSpace(glyph)
	}
	measured := *glyph
	measured.OutlineBinding = binding
	measured.InkQuad = QuadTyped(binding.Bounds, binding.HasBounds, glyph.Baseline)
	measured.HasInkQuad = true
	measured.raw = nil
	if glyph.raw != nil {
		measured.raw = glyph.raw
	}
	return &measured
}

func (b *binder) physicalGlyph(glyph *Glyph) (*Paint, string) {
	glyphText := requireGlyphText(glyph)
	key := glyphKey(glyph)
	b.seen[key]++
	// A paint an earlier glyph is bound to is no candidate: a paint binds one glyph (validatePaint).
	matches := []*Paint{}
	for _, entry := range b.paintedNear[key].near(glyph.Baseline) {
		if closePair(entry.Baseline, glyph.Baseline) && !b.paintUsed[entry.Index] {
			matches = append(matches, entry)
		}
	}
	if b.strokedFill(matches) {
		return matches[0], "paint_origin"
	}
	if len(matches) == 1 || repaintedSpace(glyphText, matches) || repaints(matches) || invisibleRun(matches) ||
		b.inPaintOrder(key, glyph.Baseline, matches) || b.stackedPieces(key, glyph.Baseline, matches) {
		return shownPaint(matches), "paint_origin"
	}
	if len(matches) == 0 {
		combining := []*Paint{}
		for _, entry := range b.painted[key] {
			if !b.paintUsed[entry.Index] && b.combiningOrigin(glyph, entry) {
				combining = append(combining, entry)
			}
		}
		if len(combining) == 1 || b.stackedPaintOrder(combining) {
			return combining[0], "previous_paint_pen"
		}
		if blank(glyphText) {
			return nil, ""
		}
	}
	fail("Missing or ambiguous native glyph paint: %s (%d matches)", glyph.ID, len(matches))
	return nil, ""
}

// inPaintOrder: as many structured glyphs still to bind lie at this origin as there are paints left
// there. MuPDF's structured text keeps one character per paint in paint order, so each glyph takes
// the first paint left: two glyphs of one font that both read as U+FFFD at one origin (a LaTeX line
// font piece and a control character, papers5/1457). The SVG side tells their outlines apart
// (ownOutlines), and verifyCoverage still requires every outline to be bound.
func (b *binder) inPaintOrder(key string, baseline [2]float64, matches []*Paint) bool {
	if len(matches) < 2 {
		return false
	}
	count := 0
	for _, glyph := range b.pending[key][b.seen[key]-1:] {
		if closePair(glyph.Baseline, baseline) {
			count++
		}
	}
	return count == len(matches)
}

// stackedPieces: several paints of one font and character at this origin, drawn as different outlines,
// under fewer structured glyphs than paints. MuPDF keeps one character for glyphs stacked at one
// origin (a LaTeX line font piece drawn over another, both read as U+FFFD, the only text that names no glyph; papers5/1457), so the
// glyph takes the first paint; stackedFontCompanion covers the outlines left over.
func (b *binder) stackedPieces(key string, baseline [2]float64, matches []*Paint) bool {
	if len(matches) < 2 || !strings.HasSuffix(key, "\x00\uFFFD") {
		return false
	}
	for _, entry := range matches[1:] {
		if entry.Glyph == matches[0].Glyph {
			return false
		}
	}
	count := 0
	for _, glyph := range b.pending[key][b.seen[key]-1:] {
		if closePair(glyph.Baseline, baseline) {
			count++
		}
	}
	return count == 1
}

// repaintedSpace: a space glyph painted twice at one spot, as when an ocgx2 link ends at a
// word space: once in the link's clip and once after it.
func repaintedSpace(glyphText string, matches []*Paint) bool {
	if !blank(glyphText) || len(matches) == 0 {
		return false
	}
	first := matches[0].Matrix
	for _, entry := range matches[1:] {
		if entry.Matrix != first {
			return false
		}
	}
	return true
}

// repeatedUses: every match is the first one, painted again (or its stroke companion).
func (b *binder) repeatedUses(matches []Use, paint *Paint) bool {
	for _, entry := range matches {
		if !(repaintedBlank(entry, matches[0]) || entry.Use == matches[0].Use ||
			b.svg.repaintedUse(entry, matches[0]) || b.svg.strokedUse(entry, matches[0], paint)) {
			return false
		}
	}
	return true
}

func (b *binder) bindPaint(paint *Paint, id string) *OutlineBinding {
	if paint.Operation != "fill_text" && paint.Operation != "clip_text" && paint.Operation != "stroke_text" {
		fail("Unsupported stroked or invisible glyph outline")
	}
	first := drawnFirst(paint)
	matches := []Use{}
	for _, entry := range b.candidates[first].near(matrixOrigin(paint.Matrix)) {
		if closeMatrix(entry.Matrix, paint.Matrix) && !b.used[entry.Use] {
			matches = append(matches, entry)
		}
	}
	if paint.Operation == "stroke_text" {
		return b.bindStroked(paint, id, matches)
	}
	matches = b.ownOutlines(paint, b.svg.visibleUses(matches))
	if b.repeatedUses(matches, paint) && len(matches) > 1 {
		matches = matches[:1]
	}
	if len(matches) > 1 {
		if top, ok := b.svg.topCopy(matches, paint); ok {
			matches = []Use{top}
		}
	}
	if len(matches) > 1 {
		if stacked, ok := b.stackedFontUse(paint, first); ok {
			matches = []Use{stacked}
		} else if own := b.svg.filledAs(matches, paint); len(own) < len(matches) {
			// The paint's own color tells the uses apart; what is left may be copies of one ink.
			matches = own
			if b.repeatedUses(matches, paint) {
				matches = matches[:1]
			}
		}
	}
	if len(matches) != 1 {
		fail("Native glyph has no SVG outline placement: %s (%d matches)", id, len(matches))
	}
	return bindingFromUse(matches[0], paint)
}

func bindingFromUse(u Use, paint *Paint) *OutlineBinding {
	return &OutlineBinding{
		Use:           u.Use,
		HasUse:        true,
		Path:          u.Path,
		Text:          u.Text,
		Matrix:        u.Matrix,
		HasMatrix:     true,
		Bounds:        u.Bounds,
		HasBounds:     u.HasBounds,
		BoundsPresent: true,
		Status:        u.Status,
		Paint:         paint,
		HasPaintKey:   true,
	}
}

// ownOutlines is the matches the paint may bind to by the page's glyph mapping (bindPath): a use
// whose outline an earlier binding gave another font glyph, or another outline than the one it gave
// this paint's glyph, is not the paint's. Two glyphs at one placement are told apart so (papers5/1457).
// When no match is left, the matches stay as they are for the failure to report.
func (b *binder) ownOutlines(paint *Paint, matches []Use) []Use {
	if len(matches) < 2 {
		return matches
	}
	identity := [2]string{paint.Font, paint.Glyph}
	kept := []Use{}
	for _, entry := range matches {
		known, seen := b.paths[entry.Path]
		glyphPath, mapped := b.glyphPaths[glyphPathKey(identity, entry.Path)]
		if (!seen || known == identity) && (!mapped || glyphPath == entry.Path) {
			kept = append(kept, entry)
		}
	}
	if len(kept) == 0 {
		return matches
	}
	return kept
}

// stackedPaintOrder: a mark after a mark that bound at the pen (the pieces of an extensible
// delimiter) with several paints of one glyph left in reach. MuPDF's structured text keeps one
// character per paint in paint order, so the mark takes the first paint left (the candidates are
// in paint order; combiningOrigin bounds how far they may lie after the previous piece's paint).
// The pieces may differ in glyph when the first is the very next paint: the extension pieces of a wide
// arrow accent lie within MuPDF's fake-bold distance of each other, so each counts as an overprint copy
// of its neighbour, and the last one's allowance also reaches the arrowhead (books/0003 page 497).
func (b *binder) stackedPaintOrder(candidates []*Paint) bool {
	if len(candidates) < 2 || b.previous == nil || !b.stackedMark() {
		return false
	}
	if candidates[0].Index == b.previous.OutlineBinding.Paint.Index+1 {
		return true
	}
	for _, entry := range candidates[1:] {
		if entry.Glyph != candidates[0].Glyph || entry.Font != candidates[0].Font {
			return false
		}
	}
	return true
}

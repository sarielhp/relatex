package htmlkit

import (
	"math"
	"strconv"

	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/rubynum"
	"github.com/sarielhp/relatex/internal/stylemodel"
)

const (
	// rootPixels is a browser's default root text size, at which table lengths fall on layout units.
	rootPixels = 16.0
	// layoutUnits is the number of layout units in a CSS pixel: a browser places boxes on 1/64 px.
	layoutUnits = 64.0
	// remUnits is the number of layout units in a rem at the default root text size.
	remUnits = rootPixels * layoutUnits
	// offsetUnits rounds the offsets of rules in a rem to six places.
	offsetUnits = 1e6
	// barThicknessSP is 2 pt: a table rule thicker than that is a bar or a painted area.
	barThicknessSP = 131_072
)

// TableScale converts the TeX lengths of tables to CSS (decision 076, amended 2026-12-21): a
// length is written in rem with the document's body size as 1 rem, the factor its text has, so
// columns keep the PDF's proportions to their text and grow with the reader's text size. The
// amendment is for HTML and EPUB: Markdown's tables keep their TeX lengths in CSS pixels
// (PixelTableScale).
type TableScale struct {
	baseSP float64
	pixels bool
}

// NewTableScale is the scale of a document whose body size is baseSP (stylemodel.BaseSize); a
// size that is not positive stands for the default body size.
func NewTableScale(baseSP int64) TableScale {
	if baseSP <= 0 {
		baseSP = stylemodel.DefaultBase
	}
	return TableScale{baseSP: float64(baseSP)}
}

// PixelTableScale writes every table length at its TeX size in CSS pixels.
func PixelTableScale() TableScale { return TableScale{pixels: true} }

// InPixels reports whether the scale keeps TeX lengths in CSS pixels.
func (s TableScale) InPixels() bool { return s.pixels }

// Ratio is a length in rem, unrounded.
func (s TableScale) Ratio(sp any) float64 { return rubynum.Float(sp) / s.baseSP }

// Coordinate is a length in the scale's unit (rem or CSS pixels) on the grid of layout units.
func (s TableScale) Coordinate(sp any) float64 {
	if s.pixels {
		return snapped(LinePixels(sp), layoutUnits)
	}
	return snapped(s.Ratio(sp), remUnits)
}

// Length is a length as CSS.
func (s TableScale) Length(sp any) string { return s.CSS(s.Coordinate(sp)) }

// Distance is the length from start on as CSS, between its two ends' coordinates: lengths
// rounded one by one would not add up.
func (s TableScale) Distance(start, length any) string {
	return s.CSS(s.Coordinate(rubynum.Add(start, length)) - s.Coordinate(start))
}

// CSS writes a value in the scale's unit.
func (s TableScale) CSS(value float64) string {
	if s.pixels {
		return strconv.FormatFloat(value, 'f', 6, 64) + "px"
	}
	return Rem(value)
}

// Rem is a rem length as CSS, with every digit: a layout unit cut short would lose a whole unit.
func Rem(value float64) string { return decimal(value) + "rem" }

func shortRem(value float64) string { return Rem(snapped(value, offsetUnits)) }

func decimal(value float64) string { return strconv.FormatFloat(float64(value)+0, 'f', -1, 64) }

// snapped is value rounded to a multiple of 1/units.
func snapped(value, units float64) float64 { return float64(math.Round(value*units) / units) }

// RuleKeepsThickness reports whether a table rule is a line, painted at its TeX thickness in CSS
// pixels at any text size (a hairline neither blurs nor vanishes), its center line where the
// table's scale puts it. A solid rule thicker than 2 pt is a bar and scales like any length.
func RuleKeepsThickness(thicknessSP any, style string) bool {
	return style != "" || rubynum.Float(thicknessSP) <= barThicknessSP
}

// RuleBand is the near edge and the thickness, as CSS, of a rule whose center line lies centerSP
// from the edge it is placed from.
func (s TableScale) RuleBand(centerSP, thicknessSP any, style string) (edge, size string) {
	if s.pixels {
		thickness := LinePixels(thicknessSP)
		return ojson.ToS(LinePixels(centerSP)-float64(thickness/2)) + "px", ojson.ToS(thickness) + "px"
	}
	if !RuleKeepsThickness(thicknessSP, style) {
		thickness := s.Ratio(thicknessSP)
		return shortRem(s.Ratio(centerSP) - float64(thickness/2)), shortRem(thickness)
	}
	center, thickness := s.lineCenter(centerSP, thicknessSP), LinePixels(thicknessSP)
	return remPixels(snapped(center.scaled, offsetUnits), center.pixels-float64(thickness/2)), decimal(thickness) + "px"
}

// RuleTouches reports whether a rule lies along the edge it is placed from, its center line half its
// thickness away (to two scaled points, the rounding of the printed places).
func RuleTouches(centerSP, thicknessSP any) bool {
	return math.Abs(math.Abs(rubynum.Float(centerSP))-float64(rubynum.Float(thicknessSP)/2)) <= 2
}

// lineCenter is the place of a line's center: where the scale puts it, except that a line along the
// edge it is placed from stays there, or a gap would open between it and the rules that end at the edge.
func (s TableScale) lineCenter(centerSP, thicknessSP any) Edge {
	if RuleTouches(centerSP, thicknessSP) {
		return Edge{pixels: math.Copysign(LinePixels(thicknessSP)/2, rubynum.Float(centerSP))}
	}
	return Edge{scaled: s.Ratio(centerSP)}
}

// SnappedRuleBand is RuleBand on the grid of layout units, for a rule whose center line lies
// centerSP after originSP, the edge it is placed from.
func (s TableScale) SnappedRuleBand(originSP, centerSP, thicknessSP any) (edge, size string) {
	center := rubynum.Add(originSP, centerSP)
	if s.pixels || !RuleKeepsThickness(thicknessSP, "") {
		half := float64(rubynum.Float(thicknessSP) / 2)
		near, far := rubynum.Float(center)-half, rubynum.Float(center)+half
		start := s.Coordinate(near)
		return s.CSS(start - s.Coordinate(originSP)), s.CSS(s.Coordinate(far) - start)
	}
	thickness := LinePixels(thicknessSP)
	half := snapped(thickness/2, layoutUnits)
	// The half's own rounding moves the center line, so the edge is rounded once.
	line := snapped(s.Ratio(center)+float64((half-float64(thickness/2))/rootPixels), remUnits)
	return remPixels(line-s.Coordinate(originSP), -half), decimal(snapped(thickness, layoutUnits)) + "px"
}

// Edge is a place along one axis of a table: a part that scales with the text and one in CSS pixels.
type Edge struct{ scaled, pixels float64 }

// Edge is the place of the grid line at sp.
func (s TableScale) Edge(sp any) Edge { return Edge{scaled: s.Coordinate(sp)} }

// Room is a distance of the page's own, in rem.
func Room(rem float64) Edge { return Edge{scaled: rem} }

// RuleEdge is the outer edge of a rule that keeps its thickness (SnappedRuleBand) with its center
// line at centerSP: the near edge for direction -1, the far one for 1.
func (s TableScale) RuleEdge(centerSP, thicknessSP any, direction float64) Edge {
	half := float64(direction * rubynum.Float(thicknessSP) / 2)
	if s.pixels || !RuleKeepsThickness(thicknessSP, "") {
		return s.Edge(rubynum.Float(centerSP) + half)
	}
	line := LinePixels(half)
	kept := snapped(line, layoutUnits)
	return Edge{snapped(s.Ratio(centerSP)+float64((line-kept)/rootPixels), remUnits), kept}
}

// Between is the length from one edge to another as CSS.
func (s TableScale) Between(from, to Edge) string {
	scaled, kept := to.scaled-from.scaled, to.pixels-from.pixels
	if s.pixels || kept == 0 {
		return s.CSS(scaled)
	}
	return remPixels(scaled, kept)
}

// RuleOverhang is how far a rule reaches out of the box it is placed in, its center line lying
// centerSP inside the box's edge (RuleBand).
func (s TableScale) RuleOverhang(centerSP, thicknessSP any, style string) Edge {
	if !RuleKeepsThickness(thicknessSP, style) {
		return Edge{scaled: float64(s.Ratio(thicknessSP)/2) - s.Ratio(centerSP)}
	}
	center := s.lineCenter(centerSP, thicknessSP)
	return Edge{-center.scaled, float64(LinePixels(thicknessSP)/2) - center.pixels}
}

// Widest holds both edges at any text size.
func (e Edge) Widest(other Edge) Edge {
	return Edge{max(e.scaled, other.scaled), max(e.pixels, other.pixels)}
}

// clearanceUnits is the number of steps in a rem Clearance rounds up to: whole pixels at a 16 px root.
const clearanceUnits = 16

// Clearance is room for an edge beyond a box, rounded up to whole pixels at the default root text
// size. A pixel is added because a browser moves a line to whole device pixels.
func (e Edge) Clearance() Edge {
	return Edge{max(0, math.Ceil(e.scaled*clearanceUnits)/clearanceUnits), math.Ceil(e.pixels) + 1}
}

// Plus is the sum of two lengths.
func (e Edge) Plus(other Edge) Edge { return Edge{e.scaled + other.scaled, e.pixels + other.pixels} }

// Kept is the part in CSS pixels, which does not scale.
func (e Edge) Kept() Edge { return Edge{pixels: e.pixels} }

// Negative is the length backwards.
func (e Edge) Negative() Edge { return Edge{-e.scaled, -e.pixels} }

// CSS writes the length.
func (e Edge) CSS() string {
	if e == (Edge{}) {
		return "0"
	}
	return remPixels(e.scaled, e.pixels)
}

// LinePixels is a TeX length in CSS pixels, the size of what does not scale with the text.
func LinePixels(sp any) float64 { return float64(rubynum.Float(sp) * 96.0 / (65_536 * texPoints())) }

// remPixels is the sum of a rem and a pixel length as CSS.
func remPixels(rem, pixels float64) string {
	if rem == 0 {
		return decimal(pixels) + "px"
	}
	return "calc(" + Rem(rem) + " + " + decimal(pixels) + "px)"
}

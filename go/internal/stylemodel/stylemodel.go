// Package stylemodel is the document model's observed text style (TextStyle::FIELDS and
// TextStyle.validate!): the NFSS declaration document.json records for a text font, and the series
// and shapes it accepts. The core (textstyle) reads styles from the records; the model's readers
// validate them here (decision 102).
package stylemodel

import (
	"fmt"
	"slices"
	"unicode/utf8"
)

// Style is a validated observed text font style (NFSS or unobserved TeX font).
type Style struct {
	Source   string
	FontID   int64
	FontName string
	SizeSP   int64
	Encoding string
	Family   string
	Series   string
	Shape    string
	Generic  string
}

// StyledText is one styled text span's size and text, for computing the document body base size.
type StyledText struct {
	SizeSP int64
	Text   string
}

// CSSProperties are the CSS font properties of a validated Style.
type CSSProperties struct {
	FontWeight      string
	FontStyle       string
	FontVariantCaps string
	FontSize        float64
	FontFamily      string
}

// Fields is TextStyle::FIELDS.
var Fields = []string{"source", "font_id", "font_name", "size_sp", "encoding", "family", "series", "shape", "generic"}

// Weights are the NFSS series and fontawesome5's own series names (regular, solid), at the weights
// of the Font Awesome 5 faces. A series may carry a width after its weight (bc: bold condensed,
// c: medium condensed, sbc, mx; decision 104: DejaVu's and TeX Gyre's condensed faces); the width
// changes no weight.
var Weights = withWidths(map[string]int{"m": 400, "b": 700, "bx": 700, "sb": 600, "db": 600, "mb": 500,
	"eb": 800, "ub": 900, "l": 300, "el": 200, "ul": 100, "regular": 400, "solid": 900})

// withWidths adds each NFSS weight's condensed and extended series (c, x; medium's alone or as mc, mx).
func withWidths(weights map[string]int) map[string]int {
	for _, name := range []string{"m", "b", "sb", "db", "mb", "eb", "ub", "l", "el", "ul"} {
		for _, width := range []string{"c", "x"} {
			if _, taken := weights[name+width]; !taken {
				weights[name+width] = weights[name]
			}
		}
	}
	weights["c"], weights["x"] = 400, 400
	return weights
}

// slant: TeX slants lean about 9.5 degrees (1/6). Chromium reports a bare oblique as italic,
// so the angle is explicit.
const slant = "oblique 10deg"

// Shapes are the NFSS shapes and mathdesign's faked small caps (fsc, its \scdefault without the
// expert fonts) with their italic (fic), as CSS font-style and font-variant-caps; the upright italic
// (ui, u), outline (ol) and Latin Modern's inline (In, Isl) faces read upright or slanted.
var Shapes = map[string][2]string{"n": {"normal", "normal"}, "it": {"italic", "normal"}, "sl": {slant, "normal"},
	"sc": {"normal", "small-caps"}, "scit": {"italic", "small-caps"}, "scsl": {slant, "small-caps"},
	"fsc": {"normal", "small-caps"}, "fic": {"italic", "small-caps"}, "ui": {"normal", "normal"}, "u": {"normal", "normal"},
	"ol": {"normal", "normal"}, "In": {"normal", "normal"}, "Isl": {slant, "normal"}}

type styleError string

func (e styleError) Error() string { return string(e) }

// ValidateStyle checks that s satisfies all observed text font invariants.
func ValidateStyle(s Style) error {
	valid := slices.Contains([]string{"nfss-font-id", "unobserved-tex-font-id"}, s.Source) &&
		s.FontID >= 1 && s.FontID <= 1_073_741_823 &&
		s.SizeSP >= 1 && s.SizeSP <= 1_073_741_823
	for _, text := range []string{s.FontName, s.Encoding, s.Family, s.Series, s.Shape} {
		size := utf8.RuneCountInString(text)
		valid = valid && size >= 1 && size <= 256
	}
	if !valid {
		return styleError("Invalid observed text font")
	}
	if _, ok := Weights[s.Series]; !ok {
		return styleError(fmt.Sprintf("Unsupported observed text style (series %v, shape %v)", s.Series, s.Shape))
	}
	if _, ok := Shapes[s.Shape]; !ok {
		return styleError(fmt.Sprintf("Unsupported observed text style (series %v, shape %v)", s.Series, s.Shape))
	}
	if !slices.Contains([]string{"serif", "sans-serif", "monospace", "unknown"}, s.Generic) {
		return styleError("Invalid generic font family")
	}
	return nil
}

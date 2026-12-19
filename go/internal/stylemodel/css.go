package stylemodel

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// PropertiesOf returns the typed CSS properties of a validated Style.
func PropertiesOf(style Style) (CSSProperties, error) {
	if err := ValidateStyle(style); err != nil {
		return CSSProperties{}, err
	}
	shape := Shapes[style.Shape]
	return CSSProperties{
		FontWeight:      strconv.Itoa(Weights[style.Series]),
		FontStyle:       shape[0],
		FontVariantCaps: shape[1],
		FontSize:        Pixels(style.SizeSP),
		FontFamily:      style.Generic,
	}, nil
}

// DefaultBase is the body text size assumed when no text run is styled: 10pt.
const DefaultBase int64 = 655_360

// Pixels is the CSS pixel size of a TeX size in scaled points.
func Pixels(sizeSP int64) float64 { return float64(sizeSP) * 96.0 / (65_536 * 72.27) }

// BaseSizeOf computes the document body text size in scaled points from typed styled spans.
func BaseSizeOf(spans []StyledText) int64 {
	characters := map[int64]int{}
	for _, span := range spans {
		characters[span.SizeSP] += utf8.RuneCountInString(span.Text)
	}
	base, most := DefaultBase, -1
	for size, count := range characters {
		if count > most || (count == most && size < base) {
			base, most = size, count
		}
	}
	return base
}

// SizeOf is the font-size CSS declaration of a style relative to base (or in pixels when base <= 0).
func SizeOf(style Style, base int64) string {
	if base > 0 {
		return fmt.Sprintf("%.6frem", float64(style.SizeSP)/float64(base))
	}
	return fmt.Sprintf("%.6fpx", Pixels(style.SizeSP))
}

// CSSOf is the inline CSS font declaration for a validated Style.
func CSSOf(style Style, base int64) (string, error) {
	values, err := PropertiesOf(style)
	if err != nil {
		return "", err
	}
	family := style.Generic
	if family == "unknown" {
		family = "inherit"
	}
	return fmt.Sprintf("font-weight:%s;font-style:%s;font-variant-caps:%s;font-size:%s;font-family:%s",
		values.FontWeight, values.FontStyle, values.FontVariantCaps, SizeOf(style, base), family), nil
}

// CompactCSSOf is the inline CSS font declaration for a validated Style. When resolvedFamily is
// non-empty it replaces the generic font-family rather than emitting a duplicate declaration.
// When omitDefaults is true and base > 0, body-default declarations (font-weight:400,
// font-style:normal, font-variant-caps:normal, font-size:1.000000rem) are omitted.
func CompactCSSOf(style Style, base int64, resolvedFamily string, omitDefaults bool) (string, error) {
	values, err := PropertiesOf(style)
	if err != nil {
		return "", err
	}
	skipDefaults := omitDefaults && base > 0
	parts := make([]string, 0, 5)
	if !skipDefaults || values.FontWeight != "400" {
		parts = append(parts, "font-weight:"+values.FontWeight)
	}
	if !skipDefaults || values.FontStyle != "normal" {
		parts = append(parts, "font-style:"+values.FontStyle)
	}
	if !skipDefaults || values.FontVariantCaps != "normal" {
		parts = append(parts, "font-variant-caps:"+values.FontVariantCaps)
	}
	size := SizeOf(style, base)
	// Browser UA stylesheets default monospace text to 13px rather than 16px, so keep 1.000000rem explicit.
	if !skipDefaults || size != "1.000000rem" || style.Generic == "monospace" {
		parts = append(parts, "font-size:"+size)
	}
	if resolvedFamily != "" {
		parts = append(parts, "font-family:"+resolvedFamily)
	} else {
		family := style.Generic
		if family == "unknown" {
			family = "inherit"
		}
		parts = append(parts, "font-family:"+family)
	}
	return strings.Join(parts, ";"), nil
}

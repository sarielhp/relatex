package stylemodel

import (
	"fmt"
	"strconv"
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

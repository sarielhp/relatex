package text

import (
	"math"
	"strconv"
	"strings"
)

// FormatPoints is a length in Typst points with at most two decimals and no trailing zeros; a length that is not
// positive is a hairline (0.4pt).
func FormatPoints(points float64) string {
	if points <= 0 {
		points = 0.4
	}
	text := strconv.FormatFloat(points, 'f', 2, 64)
	text = strings.TrimRight(strings.TrimRight(text, "0"), ".")
	return text + "pt"
}

var hundred = 100.0

// RubyRound is Float#round(2) (round half up, as Ruby's round_half_up corrects the
// scaled value): every caller rounds to two digits.
func RubyRound(number float64) float64 {
	if number == 0 {
		return number
	}
	scale := hundred
	scaled := number * scale
	rounded := math.Round(scaled)
	if number > 0 {
		if (rounded+0.5)/scale <= number {
			rounded++
		}
	} else if (rounded-0.5)/scale >= number {
		rounded--
	}
	return rounded / scale
}

// TypstLanguage is a BCP 47 tag as Typst's text arguments: the language, and the region when the
// tag names one (de-AT is lang: "de", region: "AT").
func TypstLanguage(tag string) string {
	parts := strings.Split(tag, "-")
	arguments := "lang: " + TypstString(parts[0])
	for _, part := range parts[1:] {
		if len(part) == 2 {
			return arguments + ", region: " + TypstString(part)
		}
	}
	return arguments
}

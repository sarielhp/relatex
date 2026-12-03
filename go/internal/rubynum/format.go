package rubynum

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Round is Ruby's Float#round(digits) for 0 < digits <= 14 (round half away from zero, at
// the decimal digits a float holds), as rb_flo_round_by_double computes it.
func Round(number float64, digits int) float64 {
	if number == 0 || math.IsInf(number, 0) || math.IsNaN(number) {
		return number
	}
	_, binexp := math.Frexp(number)
	if roundOverflow(digits, binexp) {
		return number
	}
	if roundUnderflow(digits, binexp) {
		return 0
	}
	if digits > 14 {
		panic(fmt.Errorf("round(%d) by rational is not ported", digits))
	}
	scale := math.Pow(10, float64(digits))
	return roundHalfUp(number, scale) / scale
}

func roundOverflow(digits, binexp int) bool {
	const floatDig = 17 // DBL_DIG + 2
	limit := binexp/3 - 1
	if binexp > 0 {
		limit = binexp / 4
	}
	return digits >= floatDig-limit
}

func roundUnderflow(digits, binexp int) bool {
	limit := binexp / 4
	if binexp > 0 {
		limit = binexp/3 + 1
	}
	return digits < -limit
}

func roundHalfUp(x, s float64) float64 {
	f := math.Round(x * s)
	if s == 1.0 {
		return f
	}
	if x > 0 {
		if (f+0.5)/s <= x {
			f++
		}
		return f
	}
	if (f-0.5)/s >= x {
		f--
	}
	return f
}

// FormatG is C's printf %.Ng, correctly rounded, as Relatex::DecimalFormat.g prints a float.
func FormatG(value float64, precision int) string {
	if math.IsInf(value, 0) || math.IsNaN(value) {
		return map[bool]string{true: "Inf", false: "NaN"}[math.IsInf(value, 0)]
	}
	if precision == 0 {
		precision = 1
	}
	scientific := strconv.FormatFloat(value, 'e', precision-1, 64)
	mantissa, exponentText, _ := strings.Cut(scientific, "e")
	exponent, _ := strconv.Atoi(exponentText)
	if exponent < -4 || exponent >= precision {
		mantissa = trimZeros(mantissa)
		sign := "+"
		if exponent < 0 {
			sign, exponent = "-", -exponent
		}
		return fmt.Sprintf("%se%s%02d", mantissa, sign, exponent)
	}
	return trimZeros(strconv.FormatFloat(value, 'f', precision-1-exponent, 64))
}

func trimZeros(text string) string {
	if !strings.Contains(text, ".") {
		return text
	}
	return strings.TrimSuffix(strings.TrimRight(text, "0"), ".")
}

// ToI is String#to_i: leading whitespace, an optional sign and the digits that follow; 0
// when there are none.
func ToI(text string) int64 {
	text = strings.TrimLeft(text, " \t\n\v\f\r")
	end := 0
	if end < len(text) && (text[end] == '-' || text[end] == '+') {
		end++
	}
	for end < len(text) && text[end] >= '0' && text[end] <= '9' {
		end++
	}
	value, _ := strconv.ParseInt(text[:end], 10, 64)
	return value
}

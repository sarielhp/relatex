package rubynum

import (
	"math"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
)

func TestNumber(t *testing.T) {
	cases := []struct {
		in   any
		want float64
		ok   bool
	}{
		{int64(7), 7, true},
		{canonjson.Float(2.5), 2.5, true},
		{float64(-3.25), -3.25, true},
		{"x", 0, false},
		{nil, 0, false},
		{true, 0, false},
	}
	for _, c := range cases {
		got, ok := Number(c.in)
		if got != c.want || ok != c.ok {
			t.Errorf("Number(%#v) = %v,%v; want %v,%v", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestNumAndFloat(t *testing.T) {
	if got := Num(5); got != int64(5) {
		t.Errorf("Num(int 5) = %#v", got)
	}
	if got := Num(canonjson.Float(1.5)); got != float64(1.5) {
		t.Errorf("Num(canonjson.Float) = %#v", got)
	}
	if got := Num(float64(2.5)); got != float64(2.5) {
		t.Errorf("Num(float64) = %#v", got)
	}
	if got := Float(canonjson.Float(4)); got != 4 {
		t.Errorf("Float(canonjson.Float 4) = %v", got)
	}
	defer func() {
		if recover() == nil {
			t.Fatal("Num of a string should panic")
		}
	}()
	Num("nope")
}

func TestIntegerArithmetic(t *testing.T) {
	if got := Add(int64(2), int64(3)); got != int64(5) {
		t.Errorf("Add int = %#v", got)
	}
	if got := Sub(int64(2), int64(3)); got != int64(-1) {
		t.Errorf("Sub int = %#v", got)
	}
	if got := Mul(int64(4), int64(-3)); got != int64(-12) {
		t.Errorf("Mul int = %#v", got)
	}
	if got := Add(int64(2), 1.5); got != 3.5 {
		t.Errorf("Add mixed = %#v", got)
	}
	if got := Sub(int64(2), 0.5); got != 1.5 {
		t.Errorf("Sub mixed = %#v", got)
	}
	if got := Mul(2, 0.5); got != 1.0 {
		t.Errorf("Mul mixed = %#v", got)
	}
}

func TestDivFloors(t *testing.T) {
	cases := []struct {
		a, b int64
		want int64
	}{
		{7, 2, 3},
		{-7, 2, -4},
		{7, -2, -4},
		{-7, -2, 3},
		{6, 3, 2},
	}
	for _, c := range cases {
		if got := Div(c.a, c.b); got != c.want {
			t.Errorf("Div(%d,%d) = %#v; want %d", c.a, c.b, got, c.want)
		}
	}
	if got := Div(int64(7), 2.0); got != 3.5 {
		t.Errorf("Div float = %#v", got)
	}
	if got := Fdiv(int64(7), int64(2)); got != 3.5 {
		t.Errorf("Fdiv = %#v", got)
	}
}

func TestDivByZeroPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("Div by zero should panic")
		}
	}()
	Div(int64(1), int64(0))
}

func TestComparisonsAndExtremes(t *testing.T) {
	if !Less(int64(1), 2.0) {
		t.Error("Less int/float")
	}
	if Less(int64(2), int64(2)) {
		t.Error("Less equal")
	}
	if !Positive(int64(1)) || !Positive(0.5) || Positive(int64(0)) {
		t.Error("Positive")
	}
	if got := Minimum(int64(3), 2.0); got != 2.0 {
		t.Errorf("Minimum = %#v", got)
	}
	if got := Minimum(int64(2), int64(2)); got != int64(2) {
		t.Errorf("Minimum tie = %#v", got)
	}
	if got := Maximum(int64(3), 2.0); got != int64(3) {
		t.Errorf("Maximum = %#v", got)
	}
	if got := Maximum(int64(2), int64(2)); got != int64(2) {
		t.Errorf("Maximum tie = %#v", got)
	}
	if got := Maximum(int64(1), int64(2)); got != int64(2) {
		t.Errorf("Maximum b = %#v", got)
	}
}

func TestAbs(t *testing.T) {
	if got := Abs(int64(-5)); got != int64(5) {
		t.Errorf("Abs int = %#v", got)
	}
	if got := Abs(int64(5)); got != int64(5) {
		t.Errorf("Abs int positive = %#v", got)
	}
	if got := Abs(-2.5); got != 2.5 {
		t.Errorf("Abs float = %#v", got)
	}
}

func TestSumIntegers(t *testing.T) {
	if got := Sum([]any{int64(1), int64(2), int64(3)}); got != int64(6) {
		t.Errorf("Sum ints = %#v", got)
	}
	if got := Sum(nil); got != int64(0) {
		t.Errorf("Sum empty = %#v", got)
	}
}

func TestSumFloats(t *testing.T) {
	if got := Sum([]any{1.5, 2.5}); got != 4.0 {
		t.Errorf("Sum floats = %#v", got)
	}
	// The Kahan-Babuska compensation keeps the small value when it would be lost.
	if got := Sum([]any{1e16, 1.0, -1e16}); got != 1.0 {
		t.Errorf("Sum compensated = %#v", got)
	}
	if got := Sum([]any{int64(1), 0.5}); got != 1.5 {
		t.Errorf("Sum mixed = %#v", got)
	}
}

func TestSumSpecialFloats(t *testing.T) {
	if got := Sum([]any{1.0, math.NaN()}); !math.IsNaN(got.(float64)) {
		t.Errorf("Sum NaN = %#v", got)
	}
	if got := Sum([]any{math.NaN(), 1.0}); !math.IsNaN(got.(float64)) {
		t.Errorf("Sum leading NaN = %#v", got)
	}
	if got := Sum([]any{math.Inf(1), math.Inf(-1)}); !math.IsNaN(got.(float64)) {
		t.Errorf("Sum Inf+-Inf = %#v", got)
	}
	if got := Sum([]any{math.Inf(1), 5.0}); !math.IsInf(got.(float64), 1) {
		t.Errorf("Sum Inf+5 = %#v", got)
	}
	if got := Sum([]any{1.0, math.Inf(-1)}); !math.IsInf(got.(float64), -1) {
		t.Errorf("Sum 1+-Inf = %#v", got)
	}
}

func TestRoundDigits(t *testing.T) {
	if got := RoundDigits(int64(7), 2); got != int64(7) {
		t.Errorf("RoundDigits int = %#v", got)
	}
	if got := RoundDigits(1.2345, 2); got != 1.23 {
		t.Errorf("RoundDigits float = %#v", got)
	}
	if got := RoundDigits(0.0, 2); got != 0.0 {
		t.Errorf("RoundDigits zero = %#v", got)
	}
	if got := RoundDigits(math.Inf(1), 2); !math.IsInf(got.(float64), 1) {
		t.Errorf("RoundDigits inf = %#v", got)
	}
}

func TestRound(t *testing.T) {
	cases := []struct {
		number float64
		digits int
		want   float64
	}{
		{2.5, 0, 3},
		{-2.5, 0, -3},
		{1.2345, 2, 1.23},
		{0.125, 2, 0.13},
		{-0.125, 2, -0.13},
		{1.005, 2, 1.01},
		{-1.005, 2, -1.01},
		{0, 2, 0},
		{1e300, 2, 1e300},
		{1e-300, 2, 0},
	}
	for _, c := range cases {
		if got := Round(c.number, c.digits); got != c.want {
			t.Errorf("Round(%v,%d) = %v; want %v", c.number, c.digits, got, c.want)
		}
	}
	if got := Round(math.NaN(), 2); !math.IsNaN(got) {
		t.Errorf("Round NaN = %v", got)
	}
	if got := Round(math.Inf(-1), 2); !math.IsInf(got, -1) {
		t.Errorf("Round -Inf = %v", got)
	}
}

func TestRoundTooManyDigitsPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("Round(1,15) should panic")
		}
	}()
	Round(1.0, 15)
}

func TestFormatG(t *testing.T) {
	cases := []struct {
		value     float64
		precision int
		want      string
	}{
		{1.5, 3, "1.5"},
		{0.0001, 3, "0.0001"},
		{0.00001, 3, "1e-05"},
		{1234567, 3, "1.23e+06"},
		{0, 3, "0"},
		{1.5, 0, "2"},
		{-0.00001, 3, "-1e-05"},
		{2.5, 2, "2.5"},
	}
	for _, c := range cases {
		if got := FormatG(c.value, c.precision); got != c.want {
			t.Errorf("FormatG(%v,%d) = %q; want %q", c.value, c.precision, got, c.want)
		}
	}
	if got := FormatG(math.Inf(1), 3); got != "Inf" {
		t.Errorf("FormatG Inf = %q", got)
	}
	if got := FormatG(math.NaN(), 3); got != "NaN" {
		t.Errorf("FormatG NaN = %q", got)
	}
}

func TestTrimZeros(t *testing.T) {
	cases := map[string]string{
		"1.500": "1.5",
		"12":    "12",
		"1.000": "1",
		"0.0":   "0",
	}
	for in, want := range cases {
		if got := trimZeros(in); got != want {
			t.Errorf("trimZeros(%q) = %q; want %q", in, got, want)
		}
	}
}

func TestToI(t *testing.T) {
	cases := map[string]int64{
		"42abc":    42,
		"  -7x":    -7,
		"+3":       3,
		"abc":      0,
		"":         0,
		"  12  \t": 12,
		"\n 8":     8,
		"  -":      0,
		"3.9":      3,
	}
	for in, want := range cases {
		if got := ToI(in); got != want {
			t.Errorf("ToI(%q) = %d; want %d", in, got, want)
		}
	}
}

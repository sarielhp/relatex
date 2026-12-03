package geometry

import (
	"math"
	"testing"

	"github.com/sarielhp/relatex/internal/stagefail"
)

func TestReadNumbers(t *testing.T) {
	got, err := ReadNumbers([]any{int64(1), 2.5, float64(-3)}, 3)
	if err != nil {
		t.Fatalf("ReadNumbers: %v", err)
	}
	for index, want := range []float64{1, 2.5, -3} {
		if got[index] != want {
			t.Errorf("ReadNumbers[%d] = %v, want %v", index, got[index], want)
		}
	}
	if _, err := ReadNumbers([]any{1.0}, 2); err == nil {
		t.Error("ReadNumbers accepted a short vector")
	}
	for _, value := range []any{math.NaN(), math.Inf(1), math.Inf(-1), "1", nil} {
		if _, err := ReadNumbers([]any{value, 1.0}, 2); err == nil {
			t.Errorf("ReadNumbers accepted %v", value)
		}
	}
}

func TestNumbers(t *testing.T) {
	got := Numbers([]any{int64(4), 5.5}, 2)
	if got[0] != 4 || got[1] != 5.5 {
		t.Errorf("Numbers = %v, want [4 5.5]", got)
	}
	defer func() {
		recovered := recover()
		failure, ok := recovered.(stagefail.Failure)
		if !ok || failure.Message != "Invalid geometry vector" {
			t.Errorf("Numbers panic = %v, want Invalid geometry vector", recovered)
		}
	}()
	Numbers([]any{1.0}, 2)
	t.Error("Numbers accepted a short vector")
}

func TestNumbersRejectsNonfinite(t *testing.T) {
	defer func() {
		recovered := recover()
		failure, ok := recovered.(stagefail.Failure)
		if !ok || failure.Message != "Nonfinite geometry coordinate" {
			t.Errorf("Numbers panic = %v, want Nonfinite geometry coordinate", recovered)
		}
	}()
	Numbers([]any{math.NaN(), 0.0}, 2)
	t.Error("Numbers accepted NaN")
}

func TestFloats(t *testing.T) {
	got := Floats([]float64{1, -2.5})
	if len(got) != 2 || got[0] != 1.0 || got[1] != -2.5 {
		t.Errorf("Floats = %v, want [1 -2.5]", got)
	}
	if empty := Floats(nil); len(empty) != 0 {
		t.Errorf("Floats(nil) = %v, want empty", empty)
	}
}

func TestPoint(t *testing.T) {
	cases := []struct {
		name   string
		matrix []float64
		x, y   float64
		wx, wy float64
	}{
		{"identity", Identity, 3, -4, 3, -4},
		{"scale and translate", []float64{2, 0, 0, 3, 10, 20}, 1, 2, 12, 26},
		{"shear", []float64{0, 1, 1, 0, 5, 6}, 2, 3, 8, 8},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			x, y := Point(tc.matrix, tc.x, tc.y)
			if x != tc.wx || y != tc.wy {
				t.Errorf("Point = (%v, %v), want (%v, %v)", x, y, tc.wx, tc.wy)
			}
		})
	}
}

func TestCompose(t *testing.T) {
	inner := []float64{2, 0, 0, 2, 1, 1}
	outer := []float64{0, 1, -1, 0, 5, 7}
	composed := Compose(outer, inner)
	x, y := Point(composed, 3, 4)
	wx, wy := Point(inner, 3, 4)
	wx, wy = Point(outer, wx, wy)
	if x != wx || y != wy {
		t.Errorf("Compose point = (%v, %v), want (%v, %v)", x, y, wx, wy)
	}
	if got := Compose(Identity, inner); got[0] != 2 || got[4] != 1 {
		t.Errorf("Compose(Identity, inner) = %v", got)
	}
}

func TestInverse(t *testing.T) {
	cases := []struct {
		name         string
		matrix, want []float64
	}{
		{"scale", []float64{2, 0, 0, 4, 0, 0}, []float64{0.5, 0, 0, 0.25, 0, 0}},
		{"translate", []float64{1, 0, 0, 1, 3, 4}, []float64{1, 0, 0, 1, -3, -4}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Inverse(tc.matrix)
			for index := range tc.want {
				if got[index] != tc.want[index] {
					t.Errorf("Inverse[%d] = %v, want %v", index, got[index], tc.want[index])
				}
			}
			x, y := Point(Compose(got, tc.matrix), 7, -2)
			if math.Abs(x-7) > 1e-12 || math.Abs(y+2) > 1e-12 {
				t.Errorf("Inverse round trip = (%v, %v), want (7, -2)", x, y)
			}
		})
	}
}

func TestInverseSingular(t *testing.T) {
	defer func() {
		recovered := recover()
		failure, ok := recovered.(stagefail.Failure)
		if !ok || failure.Message != "Singular placement transform" {
			t.Errorf("Inverse panic = %v, want Singular placement transform", recovered)
		}
	}()
	Inverse([]float64{0, 0, 0, 0, 1, 1})
	t.Error("Inverse accepted a singular matrix")
}

func TestBox(t *testing.T) {
	box := Box([]any{1.0, 2.0, 3.0, 4.0})
	if len(box) != 4 || box[0] != 1 || box[3] != 4 {
		t.Errorf("Box = %v", box)
	}
	defer func() {
		recovered := recover()
		failure, ok := recovered.(stagefail.Failure)
		if !ok || failure.Message != "Reversed geometry box" {
			t.Errorf("Box panic = %v, want Reversed geometry box", recovered)
		}
	}()
	Box([]any{3.0, 2.0, 1.0, 4.0})
	t.Error("Box accepted a reversed box")
}

func TestTransformedBox(t *testing.T) {
	if got := TransformedBox(Identity, []float64{1, 2, 3, 4}); got[0] != 1 || got[3] != 4 {
		t.Errorf("TransformedBox(Identity) = %v", got)
	}
	got := TransformedBox([]float64{0, 1, -1, 0, 0, 0}, []float64{0, 0, 2, 1})
	want := []float64{-1, 0, 0, 2}
	for index := range want {
		if got[index] != want[index] {
			t.Errorf("TransformedBox[%d] = %v, want %v", index, got[index], want[index])
		}
	}
	defer func() {
		recovered := recover()
		failure, ok := recovered.(stagefail.Failure)
		if !ok || failure.Message != "Reversed geometry box" {
			t.Errorf("TransformedBox panic = %v, want Reversed geometry box", recovered)
		}
	}()
	TransformedBox(Identity, []float64{0, 4, 0, 2})
	t.Error("TransformedBox accepted a reversed box")
}

func TestMinimumMaximum(t *testing.T) {
	if got := Minimum([]float64{3, -1, 2}); got != -1 {
		t.Errorf("Minimum = %v, want -1", got)
	}
	if got := Maximum([]float64{3, -1, 2}); got != 3 {
		t.Errorf("Maximum = %v, want 3", got)
	}
	if got := Minimum([]float64{5}); got != 5 {
		t.Errorf("Minimum(single) = %v, want 5", got)
	}
	if got := Maximum([]float64{5}); got != 5 {
		t.Errorf("Maximum(single) = %v, want 5", got)
	}
	if got := Minimum([]float64{2, 2, 2}); got != 2 {
		t.Errorf("Minimum(equal) = %v, want 2", got)
	}
}

func TestSPToBP(t *testing.T) {
	cases := []struct{ value, want float64 }{
		{0, 0},
		{65536, 0.9962640099626402},
		{-32768, -0.4981320049813201},
		{spPerTeXPoint, bpPerTeXPoint},
	}
	for _, tc := range cases {
		if got := SPToBP(tc.value); got != tc.want {
			t.Errorf("SPToBP(%v) = %v, want %v", tc.value, got, tc.want)
		}
	}
}

func TestBPToSP(t *testing.T) {
	cases := []struct {
		value float64
		want  int64
	}{
		{0, 0},
		{bpPerTeXPoint, 65536},
		{bpPerTeXPoint / 2, 32768},
		{1, 65782},
		{-1, -65782},
		{72, 4736287},
	}
	for _, tc := range cases {
		if got := BPToSP(tc.value); got != tc.want {
			t.Errorf("BPToSP(%v) = %v, want %v", tc.value, got, tc.want)
		}
		if got, want := BPToSP(-tc.value), -BPToSP(tc.value); got != want {
			t.Errorf("BPToSP(%v) = %v, want %v from symmetry", -tc.value, got, want)
		}
	}
}

func TestConversionsRoundTrip(t *testing.T) {
	for _, value := range []float64{-2000, -1, 0, 1, 72, 1000} {
		got := BPToSP(SPToBP(value))
		if difference := got - int64(value); difference < -1 || difference > 1 {
			t.Errorf("BPToSP(SPToBP(%v)) = %v, more than one sp away", value, got)
		}
	}
}

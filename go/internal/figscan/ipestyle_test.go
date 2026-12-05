package figscan

import "testing"

func TestNumericColorName(t *testing.T) {
	cases := []struct {
		values []float64
		want   string
	}{
		{[]float64{0}, "black"},
		{[]float64{1}, "white"},
		{[]float64{0.5}, "gray 50%"},
		{[]float64{1, 0, 0}, "#ff0000"},
		{nil, "unknown"},
		{[]float64{1, 0}, "unknown"},
		{[]float64{1, 0, 0, 0}, "unknown"},
	}
	for _, test := range cases {
		if got := numericColorName(test.values); got != test.want {
			t.Errorf("numericColorName(%v) = %q, want %q", test.values, got, test.want)
		}
	}
}

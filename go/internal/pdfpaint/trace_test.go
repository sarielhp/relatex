package pdfpaint

import "testing"

func TestFloatsEqual(t *testing.T) {
	cases := []struct {
		left, right []float64
		want        bool
	}{
		{nil, nil, true},
		{[]float64{1, 2}, []float64{1, 2}, true},
		{[]float64{1, 2}, []float64{1, 3}, false},
		{[]float64{1}, []float64{1, 2}, false},
		{nil, []float64{0}, false},
	}
	for _, test := range cases {
		if got := floatsEqual(test.left, test.right); got != test.want {
			t.Errorf("floatsEqual(%v, %v) = %t, want %t", test.left, test.right, got, test.want)
		}
	}
}

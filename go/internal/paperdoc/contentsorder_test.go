package paperdoc

import (
	"slices"
	"testing"
)

func TestEntriesOutOfTheOrderOfTheirHeadings(t *testing.T) {
	for _, test := range []struct {
		name   string
		places []int
		want   []bool
	}{
		{"in order, one heading twice", []int{0, 1, 1, 4}, []bool{false, false, false, false}},
		{"the first entry names the last heading", []int{5, 1, 2, 3}, []bool{true, false, false, false}},
		{"two crosswise: no telling which", []int{2, 1}, []bool{true, true}},
		{"two wrong ones", []int{0, 7, 2, 3, 1, 5}, []bool{false, true, false, false, true, false}},
	} {
		if got := OutOfOrder(test.places); !slices.Equal(got, test.want) {
			t.Errorf("%s: %v, want %v", test.name, got, test.want)
		}
	}
}

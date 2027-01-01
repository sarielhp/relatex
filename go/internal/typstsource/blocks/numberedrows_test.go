package blocks

import (
	"slices"
	"testing"
)

// Every row begins behind its lead, and the numbers share one even column, which Typst sets right.
func TestNumberedRows(t *testing.T) {
	aligned := numberedRows([]string{"x & = y", "z", "& = u"}, []string{`"(1)"`, `"(2)"`, ""}, []int{2, 1, 2}, false)
	want := []string{`#h(lead) x & = y & #h(pad) "(1)"`, `#h(lead) z & & #h(pad) "(2)"`, `#h(lead) & = u`}
	if !slices.Equal(aligned, want) {
		t.Errorf("aligned rows = %q, want %q", aligned, want)
	}
	gathered := numberedRows([]string{"x", "y + z"}, []string{"", `"(3)"`}, []int{1, 1}, true)
	want = []string{`& #h(lead.at(0, default: 0pt)) x`, `& #h(lead.at(1, default: 0pt)) y + z & #h(pad) "(3)"`}
	if !slices.Equal(gathered, want) {
		t.Errorf("gathered rows = %q, want %q", gathered, want)
	}
}

package figscan

import (
	"sort"
	"testing"
)

func TestCompareIDOrdersByNumber(t *testing.T) {
	ids := []string{"n10", "n2", "n1", "bad", "n20"}
	sort.Slice(ids, func(i, j int) bool { return compareID(ids[i], ids[j]) < 0 })
	want := []string{"bad", "n1", "n2", "n10", "n20"}
	for i := range want {
		if ids[i] != want[i] {
			t.Fatalf("ordered ids = %v, want %v", ids, want)
		}
	}
}

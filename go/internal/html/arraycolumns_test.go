package html

// suite: unit

import "testing"

func TestTheColumnsOfAnArray(t *testing.T) {
	for base, want := range map[int64]string{
		10 << 16: "mtable:not([class]):not([columnspacing]) > mtr > mtd:not(:only-child) { padding-inline: 0.500em; }\n",
		12 << 16: "mtable:not([class]):not([columnspacing]) > mtr > mtd:not(:only-child) { padding-inline: 0.417em; }\n",
		0:        "",
	} {
		if got := arrayColumnCSS(base); got != want {
			t.Errorf("%d: %q", base, got)
		}
	}
}

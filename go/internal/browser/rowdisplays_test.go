package browser

import (
	"fmt"
	"strings"
	"testing"
)

// A display a row link may name takes the keyboard focus: tabindex -1 as written, or the form the
// page script gives a display wider than its column (tabindex 0, a group named "…, scrollable").
func TestRowDisplaysAreTheFocusableDisplaysOfOneRow(t *testing.T) {
	inventory := strings.TrimSuffix(strings.TrimSpace(script(repositoryRoot(t), "browser_inventory.js")), ";")
	const scroller = `role="group" aria-label="Equation (1), scrollable" tabindex="0"`
	for _, tc := range []struct {
		name, attributes string
		width            int
		listed           bool
	}{
		{"as written", `role="group" aria-label="Equation (1)" tabindex="-1"`, 50, true},
		{"scrollable", scroller, 50, true},
		{"named scrollable but fitting", scroller, 500, false},
		{"no scrollable name", `role="group" aria-label="Equation (1)" tabindex="0"`, 50, false},
		{"no group role", `aria-label="Equation (1), scrollable" tabindex="0"`, 50, false},
		{"another tabindex", `role="group" aria-label="Equation (1), scrollable" tabindex="1"`, 50, false},
		{"no tabindex", `role="group" aria-label="Equation (1)"`, 50, false},
	} {
		display := fmt.Sprintf(`<div class="display_math" id="d" style="overflow:auto;width:%dpx;height:100px" %s>`+
			`<div style="width:200px"><math><mtable><mtr id="r"><mtd><mi>x</mi></mtd></mtr></mtable></math></div></div>`, tc.width, tc.attributes)
		got := longPage(t, display, `JSON.stringify((`+inventory+`).rowDisplays)`)[0]
		want := `[]`
		if tc.listed {
			want = `[{"row":"r","href":"#d"}]`
		}
		if got != want {
			t.Errorf("%s: row displays = %v, want %s", tc.name, got, want)
		}
	}
}

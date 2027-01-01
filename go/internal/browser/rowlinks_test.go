package browser

import "testing"

// A row link passes only when it names the display of its own row.
func TestVerifyRowLinks(t *testing.T) {
	rows := func(pairs ...string) field {
		var list []any
		for i := 0; i < len(pairs); i += 2 {
			list = append(list, map[string]any{"row": pairs[i], "href": pairs[i+1]})
		}
		return field{"rows", list, true}
	}
	for _, tc := range []struct {
		links    field
		rejected bool
	}{
		{rows(), false},
		{rows("r1", "#d1", "r2", "#d2"), false},
		{rows("r1", "#d2"), true},
		{rows("r3", "#d1"), true},
	} {
		inventory := &domSnapshot{rowLinks: tc.links, rowDisplays: rows("r1", "#d1", "r2", "#d2")}
		rejected := func() (failed bool) {
			defer func() { failed = recover() != nil }()
			verifyRowLinks(inventory)
			return false
		}()
		if rejected != tc.rejected {
			t.Errorf("links %v: rejected %v, want %v", tc.links.raw, rejected, tc.rejected)
		}
	}
}

package browser

import (
	"slices"
	"testing"
)

// A cell with a colortbl fill is marked as a fill box and painted in it by the light theme, the
// PDF's paint; any other cell keeps the plain markup and no background.
func TestRichCellFillMarkupAndBackground(t *testing.T) {
	filled := map[string]any{"fill": "#1f3864"}
	attributes := richCellMarkup(filled)
	if !slices.Contains(attributes, "data-fill-box") || len(attributes) != len(richCellAttributes)+1 ||
		!slices.IsSorted(attributes) {
		t.Errorf("filled cell attributes = %v", attributes)
	}
	if cellBackground(filled) != "rgb(31, 56, 100)" {
		t.Errorf("background = %s", cellBackground(filled))
	}
	plain := map[string]any{}
	if !slices.Equal(richCellMarkup(plain), richCellAttributes) || cellBackground(plain) != "rgba(0, 0, 0, 0)" {
		t.Errorf("plain cell = %v %s", richCellMarkup(plain), cellBackground(plain))
	}
}

func TestPlainRichCellMarkupIsOwned(t *testing.T) {
	first := richCellMarkup(nil)
	want := slices.Clone(first)
	first[0] = "changed"
	if got := richCellMarkup(nil); !slices.Equal(got, want) {
		t.Fatalf("next cell's attributes = %v, want %v", got, want)
	}
}

// IDs on unnamed cells, copies, and a neighbor of the named cell are all refusals.
func TestObservedCellDestinationMustMatch(t *testing.T) {
	for _, tc := range []struct {
		want, seen string
		valid      bool
	}{{"cell-b", "cell-b", true}, {"", "", true}, {"cell-b", "cell-a", false}, {"cell-b", "", false}, {"", "cell-b", false}} {
		observed := map[string]any{}
		if tc.seen != "" {
			observed["id"] = tc.seen
		}
		check := func() (err error) {
			defer verificationError(&err)
			attrs := checkCellAnchor(readCell(observed), tc.want, false, []string{"style"})
			if slices.Contains(attrs, "id") != (tc.want != "") {
				t.Fatal(attrs)
			}
			return nil
		}
		if err := check(); (err == nil) != tc.valid {
			t.Errorf("want %q, observed %q: %v", tc.want, tc.seen, err)
		}
	}
}

func TestCanonicalCellNeedsNegativeTabIndex(t *testing.T) {
	for _, index := range []string{"", "0", "-1", "1"} {
		observed := map[string]any{"id": "cell"}
		if index != "" {
			observed["tabindex"] = index
		}
		for _, focus := range []bool{false, true} {
			check := func() (err error) {
				defer verificationError(&err)
				attrs := checkCellAnchor(readCell(observed), "cell", focus, []string{"style"})
				if slices.Contains(attrs, "tabindex") != focus {
					t.Fatal(attrs)
				}
				return nil
			}
			valid := focus && index == "-1" || !focus && index == ""
			if err := check(); (err == nil) != valid {
				t.Errorf("destination %t, tabindex %q: %v", focus, index, err)
			}
		}
	}
}

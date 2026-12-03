package frontmatter

import (
	"slices"
	"testing"
)

// papers6/0336 (ws-mpla, the ws profile): one \author of six names over two lines, one \address of six numbered lines.
func TestRoleWorldScientificBindsTheNumberedAddresses(t *testing.T) {
	shadow := storeShadow(t, "papers6-0336")
	wantNames(t, shadow, "H. AVAKIAN", "A. V. EFREMOV", "P. SCHWEITZER", "O. V. TERYAEV", "F. YUAN", "P. ZAVADA")
	if len(shadow.Authors) != 6 || shadow.Authors[4].Name != "F. YUAN" {
		t.Fatalf("names %q", names(shadow.Authors))
	}
	if got := shadow.Authors[4].Affiliations; len(got) != 2 || got[1] != "Nuclear Science Division, Berkeley National Laboratory, Berkeley, CA 94720, U.S.A." {
		t.Errorf("F. Yuan %q", got)
	}
	if got := shadow.Authors[3].Affiliations; !slices.Equal(got, shadow.Authors[1].Affiliations) {
		t.Errorf("Teryaev %q, Efremov %q", got, shadow.Authors[1].Affiliations)
	}
	if shadow.Keywords.Text == "" {
		t.Errorf("keywords %q", shadow.Keywords.Text)
	}
}

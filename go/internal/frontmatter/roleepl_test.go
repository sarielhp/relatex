package frontmatter

import (
	"slices"
	"testing"
)

// The epl2 profile (docs/reviews/collector-2026-11.md, "Profiles for the remaining classes"): a fixture of a stored
// paper converted with the role marks (testdata/role-store-*.json).

// papers6/0689 (epl2): the names in small capitals read as typed, each bound to the \inst labels of \institute.
func TestRoleEpl2BindsTheInstituteLabels(t *testing.T) {
	shadow := storeShadow(t, "papers6-0689")
	wantNames(t, shadow, "Sonja Koller", "Leonhard Mayrhofer", "Milena Grifoni")
	if shadow.Title.Text != "Graphene armchair nanoribbon single-electron transistors: The peculiar influence of end states" {
		t.Errorf("title %q", shadow.Title.Text)
	}
	if want := []string{"Sonja Koller", "Leonhard Mayrhofer", "Milena Grifoni"}; !slices.Equal(names(shadow.Authors), want) {
		t.Fatalf("names %q, want %q", names(shadow.Authors), want)
	}
	want := []string{"Theoretische Physik, Universität Regensburg, 93040 Germany", "Fraunhofer IWM Freiburg, Wöhlerstraße 11, 79108 Freiburg"}
	if !slices.Equal(shadow.Authors[1].Affiliations, want) || len(shadow.Authors[0].Affiliations) != 1 {
		t.Errorf("authors %+v", shadow.Authors)
	}
}

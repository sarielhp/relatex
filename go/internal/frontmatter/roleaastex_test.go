package frontmatter

import (
	"slices"
	"testing"
)

// Collector step 6, the aastex5 profile (aastex.cls, AASTeX 5): \@title and \@author hold calls of \make@title,
// \make@author and \make@affil, the setters of the profile; \make@author steps the author.

// papers5/1245: 32 authors, each stepped by \make@author; the abstract and the subject headings that \@maketitle sets
// after the names stay out of them, and the e-mail binds to the first author.
func TestRoleAASTeX5StepsEachAuthor(t *testing.T) {
	shadow := storeShadow(t, "papers5-1245")
	if len(shadow.Authors) != 32 || shadow.Authors[0].Name != "Tommy Wiklind" || shadow.Authors[31].Name != "Thomas Targett" {
		t.Fatalf("names %q", names(shadow.Authors))
	}
	if shadow.Title.Text != "Properties of submillimeter galaxies in the CANDELS GOODS–South Field" {
		t.Errorf("title %q", shadow.Title.Text)
	}
	if !slices.Equal(shadow.Authors[0].Emails, []string{"alic@example.org"}) {
		t.Errorf("first author %+v", shadow.Authors[0])
	}
}

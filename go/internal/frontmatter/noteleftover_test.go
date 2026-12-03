package frontmatter

import (
	"slices"
	"testing"
)

func leftoverFront(name string, affiliations ...string) FrontInput {
	return FrontInput{
		Title:   "A title of a paper",
		Authors: []FrontAuthor{{Name: name, Affiliations: affiliations, Emails: []string{"a.b@x.org"}}},
	}
}

func TestNoteLeftoversDeclareTheDateLine(t *testing.T) {
	front := leftoverFront("QIANHENG XU", "Millburn High School, Millburn, NJ 07041 USA.")
	got := noteLeftovers("Manuscript received Month Day, Year; revised Month Day, Year. Corresponding author: Qianheng Xu (email: a.b@x.org).", front)
	want := []string{"Manuscript received Month Day, Year; revised Month Day, Year", "Corresponding author: Qianheng Xu"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestNoteLeftoversCutAtTypedValuesAndFunding(t *testing.T) {
	front := leftoverFront("Georg Zimmermann", "Department of Mathematics, Paris Lodron University, Salzburg, Austria")
	got := noteLeftovers("Georg Zimmermann, Department of Mathematics, Paris Lodron University, Hellbrunner Strasse 34, A 5020 Salzburg, Austria (a.b@x.org). Supported by a grant.", front)
	want := []string{"Department of Mathematics, Paris Lodron University, Hellbrunner Strasse 34, A 5020 Salzburg, Austria"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestNoteLeftoversKeepTypedNotesQuiet(t *testing.T) {
	front := leftoverFront("Ann Lee", "Department of Physics, Oxford University, UK")
	for _, text := range []string{"Corresponding author. E-mail: a.b@x.org", "Ann Lee, Department of Physics, Oxford University, UK (a.b@x.org)",
		"Electronic address: a.b@x.org. This work was supported by the Moon grant 12."} {
		if got := noteLeftovers(text, front); len(got) > 0 {
			t.Errorf("%q: declared %q", text, got)
		}
	}
}

func TestNoteLeftoversDeclareANameTheNotePrintsInAnotherForm(t *testing.T) {
	front := leftoverFront("Mijail Borges-Quintana", "Universidad de Oriente")
	got := noteLeftovers("M. Borges-Quintana is with the Universidad de Oriente (a.b@x.org).", front)
	if len(got) == 0 {
		t.Errorf("declared %q", got)
	}
}

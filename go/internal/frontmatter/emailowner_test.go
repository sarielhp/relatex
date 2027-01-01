package frontmatter

import (
	"slices"
	"strings"
	"testing"
)

func TestSpelledAuthor(t *testing.T) {
	names := []string{"Luca Celotti", "Simon Brodeur", "Jean Rouat", "Léa Pereyre", "Ye Liu", "Min Liu", "An Zhang", "Hong Zhang"}
	for email, want := range map[string]int{
		"Simon.Brodeur@x.org": 1, "celottil@x.org": 0, "lea.pereyre@x.org": 3, "ye.liu@x.org": 4,
		"liu@x.org": -1, "anzhang@x.org": 6, "zhang@x.org": -1, "k17@x.org": -1, "yell@x.org": -1, "{luca,celotti}@x.org": -1,
	} {
		if got := spelledAuthor(email, names); got != want {
			t.Errorf("%s: %d, want %d", email, got, want)
		}
	}
}

// papers6/1386: "Luca Celotti, Simon Brodeur, Jean Rouat" over "{Simon.Brodeur, Luca.Celotti, Jean.Rouat}@…". A list that
// spells no name against its order is bound by it; one that does is bound by the names, and what spells none by nothing.
func TestListOwners(t *testing.T) {
	names := []string{"Ada Lovelace", "Grace Hopper", "Alan Turing"}
	for _, test := range []struct {
		emails string
		want   []int
	}{
		{"grace.hopper@x ada.lovelace@x alan.turing@x", []int{1, 0, 2}},
		{"k17@x hopper@x z4@x", []int{0, 1, 2}},
		{"k17@x q4@x z4@x", []int{0, 1, 2}},
		{"hopper@x k17@x z4@x", []int{1, -1, -1}},
		{"hopper@x k17@x", []int{1, -1}},
	} {
		if got := listOwners(strings.Fields(test.emails), names); !slices.Equal(got, test.want) {
			t.Errorf("%s: %v, want %v", test.emails, got, test.want)
		}
	}
}

func TestBindBracesByTheNamesTheySpell(t *testing.T) {
	binder := noteBinder{authors: []FrontAuthor{{Name: "Ada Lovelace"}, {Name: "Grace Hopper"}, {Name: "Alan Turing"}}}
	got := binder.bindBraces(braceList{emails: []string{"Hopper@x.org", "k17@x.org", "Turing@x.org"}})
	want := []boundEmail{{"Hopper@x.org", 1}, {"k17@x.org", -1}, {"Turing@x.org", 2}}
	if !slices.Equal(got, want) {
		t.Errorf("bound %v, want %v", got, want)
	}
}

// papers/0017, papers6/0926: a note's list belongs to the authors its mark names, one address to each.
func TestANoteDealsItsListToTheAuthorsItMarks(t *testing.T) {
	authors := []RoleAuthor{{Name: "Ada Lovelace", Marks: []string{"1"}}, {Name: "Alan Turing", Marks: []string{"2"}},
		{Name: "Grace Hopper", Marks: []string{"1"}}}
	bindNoteEmails(authors, []string{"1 Example Lab hopper@x.org, lovelace@x.org", "2 Other Lab turing@x.org"}, true)
	for at, want := range []string{"lovelace@x.org", "turing@x.org", "hopper@x.org"} {
		if !slices.Equal(authors[at].Emails, []string{want}) {
			t.Errorf("%s: %q", authors[at].Name, authors[at].Emails)
		}
	}
}

// papers2/0464, papers6/1460: the only address of an entry spells the name of the author of another entry. It is typed for
// neither, and declared; so it is when a title note's mark binds it (papers3/0790).
func TestAnAddressIsNobodysAgainstTheNameItSpells(t *testing.T) {
	front := RoleFront{Profile: "revtex", roles: map[string]roleState{}, upper: map[string]bool{},
		Authors: []RoleAuthor{{Name: "F. Sahraoui"}, {Name: "M. L. Goldstein", Emails: []string{"f.sahraoui@x.org", "mlg@x.org"}}},
		printed: map[string][]string{"authors": {"F.Sahraoui", "M.L.Goldstein"}, "email": {"f.sahraoui@x.org", "mlg@x.org"}}}
	front.disownMisplaced()
	record := front.Record()
	if len(record.Authors) != 2 || len(record.Authors[0].Emails) != 0 || !slices.Equal(record.Authors[1].Emails, []string{"mlg@x.org"}) ||
		!slices.Equal(record.UnboundEmails, []string{"f.sahraoui@x.org"}) {
		t.Errorf("authors %+v, unbound %q", record.Authors, record.UnboundEmails)
	}
	binder := noteBinder{authors: []FrontAuthor{{Name: "Mijail Borges-Quintana"}, {Name: "Miguel Borges-Trenard"}}}
	if got := binder.ownersAmong([]string{"mijail@x.org", "mborges@x.org"}, []int{1}); !slices.Equal(got, []int{-1, 1}) {
		t.Errorf("owners %v", got)
	}
}

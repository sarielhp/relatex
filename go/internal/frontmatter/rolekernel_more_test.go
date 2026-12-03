package frontmatter

import (
	"slices"
	"strings"
	"testing"
)

// A style's own \@maketitle that prints the title in capitals (ICASSP's spconf, papers2/0233, under the kernel profile):
// the capitals are typed as printed and the author's case is declared unobserved.
func TestRoleRecordDeclaresATitleInCapitals(t *testing.T) {
	shadow := RoleFront{Profile: "kernel", Title: RoleText{Text: "REMOTE ESTIMATION OF FREE-FLOW SPEEDS"},
		roles: map[string]roleState{"title": {observed: true}}}
	record := shadow.Record()
	if record.Title != "REMOTE ESTIMATION OF FREE-FLOW SPEEDS" || slices.Contains(record.Fields, "title") ||
		!strings.Contains(strings.Join(record.Unobserved, "\n"), "title: printed in capitals") {
		t.Errorf("record %+v", record)
	}
}

// A line of e-mails all names share is bound by the names the addresses spell (spconf papers2/0233), else stays shared.
func TestEmailsByName(t *testing.T) {
	authors := []RoleAuthor{{Name: "Ann Alpha"}, {Name: "Bob Beta"}}
	for at := range authors {
		authors[at].Emails = []string{"alpha@example.org", "beta@example.org"}
	}
	emailsByName(authors)
	if !slices.Equal(authors[1].Emails, []string{"beta@example.org"}) || len(authors[0].Emails) != 1 {
		t.Errorf("authors %+v", authors)
	}
	other := []RoleAuthor{{Name: "Ann Author", Emails: []string{"x@x.org", "y@y.org"}}, {Name: "Bob Writer", Emails: []string{"x@x.org", "y@y.org"}}}
	if emailsByName(other); len(other[0].Emails) != 2 {
		t.Errorf("unnamed e-mails bound: %+v", other)
	}
}

// A date the style prints after the names (arXiv's template sets \today there, papers/0060) is no affiliation.
func TestBindAuthorsLeavesOutADate(t *testing.T) {
	authors, _ := bindAuthors([]string{"Ann Author", "Somewhere University", "November 21, 2026"}, nil)
	if len(authors) != 1 || !slices.Equal(authors[0].Affiliations, []string{"Somewhere University"}) {
		t.Errorf("authors %+v", authors)
	}
	for _, line := range []string{"21 November 2026", "Nov. 3, 2025", "March 2026"} {
		if !isDateLine(line) {
			t.Errorf("%q is a date", line)
		}
	}
	if isDateLine("Mayfield University 2026") {
		t.Error("an address is no date")
	}
}

// papers6/0002 (amsart): "E-mail address: (Porta) a@x.org, (Shaul) b@y.org" gives each e-mail to the author its name names,
// and the parenthesized names are no text of an address.
func TestBindAuthorsGivesAnEmailToTheNameBeforeIt(t *testing.T) {
	lines := []string{"Marco Porta, Liran Shaul and Amnon Yekutieli", "Department of Mathematics, Ben Gurion University",
		"E-mail address: (Porta) heidi57xx@example.org, (Shaul) ivan58xx@example.org, (Yekutieli) judy59xxxx@example.org"}
	authors, _ := bindAuthors(lines, nil)
	if len(authors) != 3 || !slices.Equal(authors[0].Emails, []string{"heidi57xx@example.org"}) ||
		!slices.Equal(authors[1].Emails, []string{"ivan58xx@example.org"}) || !slices.Equal(authors[2].Emails, []string{"judy59xxxx@example.org"}) {
		t.Fatalf("authors %+v", authors)
	}
	if !slices.Equal(authors[2].Affiliations, []string{"Department of Mathematics, Ben Gurion University"}) {
		t.Errorf("affiliations %q", authors[2].Affiliations)
	}
	// A name that is no author's leaves the e-mails shared, as before.
	lines[2] = "E-mail address: (Porta) heidi57xx@example.org, (Nobody) ivan58xx@example.org"
	if authors, _ = bindAuthors(lines, nil); len(authors[1].Emails) != 2 {
		t.Errorf("shared %+v", authors)
	}
}

// A line that opens with a note symbol typed as text ("*Correspondence address: …", papers/0060) is that symbol's line,
// not the end of the address before it.
func TestBindAuthorsGivesATypedNoteLineToItsStar(t *testing.T) {
	names := "Ann Author" + markOpen + "1" + markClose + ", Bob Writer" + markOpen + "1" + markComma + "∗" + markClose
	lines := []string{names, markOpen + "1" + markClose + "Somewhere University", "Town, Land", "*Correspondence address: judy4@x.org"}
	authors, _ := bindAuthors(lines, nil)
	if len(authors) != 2 || len(authors[0].Emails) != 0 || !slices.Equal(authors[1].Emails, []string{"judy4@x.org"}) {
		t.Fatalf("authors %+v", authors)
	}
	if !slices.Equal(authors[0].Affiliations, []string{"Somewhere University Town, Land"}) || !slices.Equal(authors[1].Affiliations, authors[0].Affiliations) {
		t.Errorf("affiliations %q %q", authors[0].Affiliations, authors[1].Affiliations)
	}
}

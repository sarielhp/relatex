package frontmatter

import (
	"slices"
	"testing"
)

// Collector step 6, the acmart profile: fixtures of stored acmart papers (testdata/role-store-*.json). The addresses are
// a role of their own (between \@ACM@resetaffil and \@ACM@checkaffil), each \affiliation one call.

// papers4/1024, sigconf: one author per block; an affiliation prints its institution and its place on two lines, one
// value; the comma acmart measures in a box of its own prints nothing.
func TestRoleACMJoinsTheLinesOfAnAffiliation(t *testing.T) {
	shadow := storeShadow(t, "papers4-1024")
	wantNames(t, shadow, "Zongwei Li", "Wenkai Li", "Xiaoqi Li", "Yuqing Zhang")
	if want := []string{"Zongwei Li", "Wenkai Li", "Xiaoqi Li", "Yuqing Zhang"}; !slices.Equal(names(shadow.Authors), want) {
		t.Fatalf("names %q, want %q", names(shadow.Authors), want)
	}
	if !slices.Equal(shadow.Authors[3].Affiliations, []string{"University of Chinese Academy of Sciences Beijing, China"}) ||
		!slices.Equal(shadow.Authors[3].Emails, []string{"bob31xx@example.org"}) {
		t.Errorf("fourth author %+v", shadow.Authors[3])
	}
}

// papers4/0958: two names on two lines of one block share its affiliation (the reader gives them none).
func TestRoleACMReadsEveryNamesLine(t *testing.T) {
	shadow := storeShadow(t, "papers4-0958")
	if len(shadow.Authors) != 8 || shadow.Authors[1].Name != "Di Jiang" || shadow.Authors[3].Name != "Zichang Guo" {
		t.Fatalf("names %q", names(shadow.Authors))
	}
	if !slices.Equal(shadow.Authors[1].Affiliations, []string{"Hong Kong Polytechnic University Hong Kong, China"}) {
		t.Errorf("second author %+v", shadow.Authors[1])
	}
}

// papers5/1224, manuscript: one line per block, the names in capitals before the affiliation; the names' case is a
// style of the class's format.
func TestRoleACMReadsTheManuscriptLines(t *testing.T) {
	shadow := storeShadow(t, "papers5-1224")
	if len(shadow.Authors) != 5 || shadow.Authors[0].Name != "YAXUAN MAO" || shadow.NamesStyle != "uppercase" {
		t.Fatalf("authors %+v style %q", shadow.Authors, shadow.NamesStyle)
	}
	if !slices.Equal(shadow.Authors[4].Affiliations, []string{"City University of Hong Kong, Hong Kong SAR, China"}) {
		t.Errorf("fifth author %+v", shadow.Authors[4])
	}
}

func TestJoinNameLinesKeepsTheEmailsApart(t *testing.T) {
	got := joinNameLines([]string{"Ann Author", "Bob Writer", "ann@x.org", "bob@y.org"})
	if !slices.Equal(got, []string{"Ann Author, Bob Writer", "ann@x.org", "bob@y.org"}) {
		t.Fatalf("lines %q", got)
	}
	authors := []RoleAuthor{{Emails: []string{"ann@x.org", "bob@y.org"}}, {Emails: []string{"ann@x.org", "bob@y.org"}}}
	emailsInOrder(authors)
	if !slices.Equal(authors[0].Emails, []string{"ann@x.org"}) || !slices.Equal(authors[1].Emails, []string{"bob@y.org"}) {
		t.Errorf("e-mails %+v", authors)
	}
}

// papers5/1226, acmtog: the journal format prints the e-mails only in the "Authors' Contact Information" note
// (\@mkauthorsaddresses, the contact role); each goes to the author whose name the note prints right before it.
func TestRoleACMBindsTheContactNoteEmails(t *testing.T) {
	shadow := storeShadow(t, "papers5-1226")
	want := [][]string{{"carol32xxxxx@example.org"}, {"dave33xxx@example.org"}, {"erin34xxx@example.org"}}
	if len(shadow.Authors) != len(want) {
		t.Fatalf("authors %+v", shadow.Authors)
	}
	for index, emails := range want {
		if !slices.Equal(shadow.Authors[index].Emails, emails) {
			t.Errorf("author %d %q e-mails %q, want %q", index, shadow.Authors[index].Name, shadow.Authors[index].Emails, emails)
		}
	}
	if record := shadow.Record(); len(record.UnboundEmails) != 0 {
		t.Errorf("unbound %q", record.UnboundEmails)
	}
}

// An e-mail the note prints after no author's name, or after two, is bound to nobody; a name inside a longer word is
// no name; an author keeps the e-mail another role gave.
func TestContactEmailsBindOnlyTheNameRightBefore(t *testing.T) {
	shadow := RoleFront{Authors: []RoleAuthor{{Name: "Ann Lee"}, {Name: "Bob Ray"}, {Name: "Li"},
		{Name: "Eve Moss", Emails: []string{"eve@x.org"}}}}
	shadow.bindContactEmails("Authors' Contact Information: Ann Lee, Univ, ann@x.org; Lab of Liao, li@x.org; " +
		"Bob Ray and Ann Lee, both@x.org; Eve Moss, Univ, eve2@x.org; Bob Ray, Univ, bob@x.org.")
	want := [][]string{{"ann@x.org"}, {"bob@x.org"}, nil, {"eve@x.org"}}
	for index := range want {
		if got := shadow.Authors[index].Emails; !slices.Equal(got, want[index]) {
			t.Errorf("author %d e-mails %q, want %q", index, got, want[index])
		}
	}
}

package frontmatter

import (
	"slices"
	"strings"
	"testing"
)

// The front matter from the role marks alone (rolerecord.go) on stored streams: no old reader's value is read.

// papers/0207 (article): \date{Physics of Complex Systems, Weizmann Institute …, Israel\\ \bigskip \today}: the
// address line of the date role is declared by its printed text; the date line itself is no loss.
func TestRoleRecordDeclaresADateLineThatIsNoDate(t *testing.T) {
	records, _ := roleFixture(t, "note-store-papers-0207.json")
	shadow, ok := RoleShadow(records)
	if !ok || len(shadow.DateLines) != 2 {
		t.Fatalf("date lines %q", shadow.DateLines)
	}
	want := "date: the date role prints a line that is no date, and the record has no field for it; printed text " +
		"«Physics of Complex Systems, Weizmann Institute of Science, Rehovot 7610001, Israel»"
	if got := shadow.Record().Unobserved; !slices.Equal(got, []string{want}) {
		t.Errorf("unobserved %q", got)
	}
}

func storeRecord(t *testing.T, paper string) RoleRecord {
	t.Helper()
	records, _ := roleFixture(t, "role-store-"+paper+".json")
	shadow, ok := RoleShadow(records)
	if !ok {
		t.Fatalf("%s: no profile", paper)
	}
	return shadow.Record()
}

func recordAuthor(t *testing.T, record RoleRecord, index int) (name string, affiliations, emails []string) {
	t.Helper()
	return typedAuthor(t, record.Authors, index)
}

// papers/0220 (emulateapj, revtex profile): the \altaffiltext notes print in the authors role before the names' line
// ends; the names' line is the one that opens with no label, each author gets the notes its marks name, and the
// e-mail the note of mark 1 prints (Zhang's and Liao's mark) binds to nobody. The running header the abstract's box
// holds is no part of the abstract.
func TestRoleRecordEmulateapjReadsTheNamesBeforeTheNotes(t *testing.T) {
	record := storeRecord(t, "papers-0220")
	for index, want := range []struct {
		name         string
		affiliations int
	}{{"Peng-fei Zhang", 2}, {"Da-hai Yan", 3}, {"Neng-hui Liao", 1}, {"Jian-cheng Wang", 3}} {
		name, affiliations, emails := recordAuthor(t, record, index)
		if name != want.name || len(affiliations) != want.affiliations || len(emails) != 0 {
			t.Errorf("%s: %q %q", name, affiliations, emails)
		}
	}
	if len(record.Authors) != 4 || strings.Contains(record.Abstract, "Draft version") {
		t.Errorf("%d authors, abstract %.60q", len(record.Authors), record.Abstract)
	}
	// Each e-mail is declared by name (frontmatter.email_unbound), never given to the authors sharing its note.
	if !slices.Equal(record.UnboundEmails, []string{"carol62xxx@example.org", "dave63x@example.org"}) {
		t.Errorf("unbound %q", record.UnboundEmails)
	}
}

// papers6/1382 (emulateapj): the title ends with its \altaffilmark{*}; the mark is no title text.
func TestRoleRecordTitleLeavesItsNoteMark(t *testing.T) {
	record := storeRecord(t, "papers6-1382")
	if !strings.HasSuffix(record.Title, "CONSORTIUM") {
		t.Errorf("title %q", record.Title)
	}
}

// papers2/0267 (amsart): the title ends with a \thanks mark set as a raised formula ($\S$) and is printed in capitals:
// the title typed from its role leaves the mark out, and TrimTitleMark does the same for a title typed from its blocks.
func TestRoleRecordTitleLeavesItsRaisedFormulaMark(t *testing.T) {
	record := storeRecord(t, "papers2-0267")
	if !strings.HasSuffix(record.Title, "protection zone") {
		t.Fatalf("title %q", record.Title)
	}
	if got := TrimTitleMark("effect of a protection zone§"); got != "effect of a protection zone" {
		t.Errorf("trimmed title %q", got)
	}
}

// A title that merely ends with a symbol its class does not raise is left whole.
func TestRoleRecordKeepsATitleWithNoRaisedMark(t *testing.T) {
	raised := RoleFact{Typed: TypedProbe{Text: "Learning with §", Scripts: "--------------^"}}
	flat := RoleFact{Typed: TypedProbe{Text: "Learning with §", Scripts: "---------------"}}
	if !raisedNoteMark(raised) || raisedNoteMark(flat) {
		t.Error("only a raised note symbol at the end is a mark")
	}
}

// papers/0021 (revtex): the title and names are the printed ones, each author with the address and e-mail its marks
// bind; the title is role text, so role_fields names it.
func TestRoleRecordRevtexTypesEveryField(t *testing.T) {
	record := storeRecord(t, "papers-0021")
	if record.Title == "" || record.TitleFormula || !slices.Contains(record.Fields, "title") {
		t.Fatalf("title %q (formula %v), fields %v", record.Title, record.TitleFormula, record.Fields)
	}
	_, affiliations, emails := recordAuthor(t, record, 0)
	if !slices.Equal(emails, []string{"erin64xxxxx@example.org"}) || len(affiliations) != 1 {
		t.Errorf("first author: %v %v", affiliations, emails)
	}
	if len(record.Unobserved) != 0 {
		t.Errorf("unobserved %v", record.Unobserved)
	}
}

// papers6/0933 (elsarticle): names that print the same labels got different addresses, so the marks bind nothing: no
// address and no e-mail is typed, and both losses are declared; the names stay.
func TestRoleRecordDeclaresMarksThatDoNotBind(t *testing.T) {
	record := storeRecord(t, "papers6-0933")
	if len(record.Authors) != 7 {
		t.Fatalf("authors %d", len(record.Authors))
	}
	for index := range record.Authors {
		if _, affiliations, emails := recordAuthor(t, record, index); len(affiliations) != 0 || len(emails) != 0 {
			t.Errorf("author %d: %v %v", index, affiliations, emails)
		}
	}
	joined := strings.Join(record.Unobserved, "\n")
	if !strings.Contains(joined, "affiliations: names that print the same marks") || !strings.Contains(joined, "emails: one author got several") {
		t.Errorf("unobserved %v", record.Unobserved)
	}
	// Each address the marks bind to nobody is declared with its printed text, which the observed check accepts as the loss.
	if !strings.Contains(joined, "an address the marks bind to no author is printed and not typed; printed text «School of Computer and Communication Engineering") {
		t.Errorf("addresses not declared with their printed text: %v", record.Unobserved)
	}
}

// papers2/0454 (amsart): the class prints the title and names in capitals; they are typed as printed and the case is
// declared unobserved, never read from the source; no capitals are role_fields.
func TestRoleRecordAmsartDeclaresTheCapitals(t *testing.T) {
	record := storeRecord(t, "papers2-0454")
	if record.Title != strings.ToUpper(record.Title) || slices.Contains(record.Fields, "title") {
		t.Errorf("title %q fields %v", record.Title, record.Fields)
	}
	if !slices.ContainsFunc(record.Unobserved, func(reason string) bool { return strings.HasPrefix(reason, "title: the class prints it in") }) {
		t.Errorf("unobserved %v", record.Unobserved)
	}
}

// papers5/1463 (amsart): one \author names four authors and each \address opens with its author's name, in another order
// than the names ("Do Duc Thuan" before "Bao Quoc Tang"), no colon: every author keeps only the address that opens with
// the name.
func TestRoleRecordBindsAddressesThatOpenWithTheirAuthorsName(t *testing.T) {
	record := storeRecord(t, "papers5-1463")
	for index, want := range []string{"Klemens Fellner", "Stefanie Sonner", "Bao Quoc Tang", "Do Duc Thuan"} {
		name, affiliations, _ := recordAuthor(t, record, index)
		if name != want || len(affiliations) != 1 || !strings.HasPrefix(affiliations[0], want) {
			t.Errorf("%s: %q", name, affiliations)
		}
	}
}

// \author{} prints nothing: no loss is declared. An authors role that ran and printed no name still declares it, and so
// does one whose tap never ran though a value was set.
func TestAnEmptyAuthorIsNoLoss(t *testing.T) {
	for why, none := range map[string]bool{"empty value": true, "no glyphs": false, "tap not executed": false} {
		record := RoleFront{Profile: "kernel", roles: map[string]roleState{"authors": {why: why}}}.Record()
		declared := slices.ContainsFunc(record.Unobserved, func(line string) bool { return strings.HasPrefix(line, "authors:") })
		if record.NoAuthors != none || declared == none {
			t.Errorf("%s: NoAuthors %v, declared %q", why, record.NoAuthors, record.Unobserved)
		}
	}
}

// An author block a conference style prints as rows set by hand (lines "handset") proves no name: none is typed, and each
// printed line is declared (papers3/0802 read "Wei Dong \quad Han Zhou" as one author).
func TestAHandsetAuthorBlockTypesNoName(t *testing.T) {
	records, _ := roleFixture(t, "role-store-papers2-0254.json")
	for _, record := range records {
		if record["role"] == "authors" {
			record["lines"] = "handset"
		}
	}
	shadow, _ := RoleShadow(records)
	record := shadow.Record()
	if len(shadow.authorLines) == 0 || len(record.Authors) != 0 || record.NoAuthors {
		t.Fatalf("lines %q, authors %v, no authors %v", shadow.authorLines, record.Authors, record.NoAuthors)
	}
	declared := strings.Join(record.Unobserved, "\n")
	for _, want := range append([]string{"no name is typed"}, shadow.authorLines...) {
		if !strings.Contains(declared, markText(want)) {
			t.Errorf("%q is not declared in %q", want, declared)
		}
	}
}

// A declared line is the line as printed: the comma inside a mark ("Wanli Ouyang" raised "1,2") is kept, so the observed
// check finds the text (papers5/1524, whose names were declared as "Wanli Ouyang12" and refused as undeclared).
func TestADeclaredAuthorLineKeepsTheCommaInAMark(t *testing.T) {
	line := "Ada Byron" + markOpen + "1" + markComma + "2" + markClose + ", Emmy Noether" + markOpen + "2" + markClose
	record := RoleRecord{}
	record.declareAuthorLines(RoleFront{authorLines: []string{line}})
	if want := "«Ada Byron1,2, Emmy Noether2»"; len(record.Unobserved) != 1 || !strings.Contains(record.Unobserved[0], want) {
		t.Errorf("declared %q, want %s", record.Unobserved, want)
	}
}

// No entry of the authors role is a text of the role (jmlr sets the name and the address behind it in one piece): the record says that no name is
// typed, so that the title is typed alone.
func TestWhenNoEntryIsANameTheRecordSaysSo(t *testing.T) {
	front := RoleFront{Profile: "jmlr", Authors: []RoleAuthor{{Name: "A. Author Somewhere"}}, roles: map[string]roleState{}}
	record := front.Record()
	declared := strings.Join(record.Unobserved, "\n")
	if len(record.Authors) != 0 || !strings.Contains(declared, "is no text of the authors role") || !strings.Contains(declared, "no name is typed") {
		t.Errorf("authors %v, declared %q", record.Authors, record.Unobserved)
	}
}

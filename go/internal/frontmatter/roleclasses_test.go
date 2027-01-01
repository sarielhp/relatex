package frontmatter

import (
	"slices"
	"strings"
	"testing"
)

// papers2/0254 (wlscirep, authblk): the class's \@maketitle prints the title and the names but no date, so the kernel
// profile reads it; each author gets the \affil lines its marks name (Camerin 1 and 2, the others 1 and 3). The
// starred \affil lists two authors' e-mails on one line, which binds to no single author: no e-mail is typed, each is
// declared.
func TestRoleRecordWlscirepBindsTheAffiliationsByMarks(t *testing.T) {
	record := storeRecord(t, "papers2-0254")
	roma := "CNR-ISC, Uos Sapienza, Piazzale A. Moro, 2, 00185, Roma, Italy"
	fisica := "Dipartimento di Fisica, Sapienza Universit"
	if _, affiliations, _ := recordAuthor(t, record, 0); len(affiliations) != 2 || affiliations[0] != roma ||
		!strings.HasPrefix(affiliations[1], "Dipartimento di Scienze di Base") {
		t.Errorf("first author %v", affiliations)
	}
	for index := 1; index < 4; index++ {
		if name, affiliations, emails := recordAuthor(t, record, index); len(affiliations) != 2 || affiliations[0] != roma ||
			!strings.HasPrefix(affiliations[1], fisica) || len(emails) != 0 {
			t.Errorf("%s: %v %v", name, affiliations, emails)
		}
	}
	if !slices.Equal(record.UnboundEmails, []string{"carol42xxxxxxxxx@example.org", "dave43xxxxxxxx@example.org"}) {
		t.Errorf("unbound %q", record.UnboundEmails)
	}
}

// The classes of the second migration wave (docs/reviews/collector-2026-11.md, "Classes without a profile"). The beamer
// profile: \titlepage (beamer has no \maketitle of the kernel's kind) sets the title page templates, which mark
// the title, the names and the institutes; the sidebars and footlines print the short forms outside them.

// slides/0001: a title and one name (a chapter line typed as the author).
func TestRoleBeamerReadsTheTitlePage(t *testing.T) {
	shadow := storeShadow(t, "slides-0001")
	if shadow.Profile != "beamer" || shadow.Title.Text != "Lecture 14: Hypothesis Testing Part I" {
		t.Fatalf("profile %q title %q", shadow.Profile, shadow.Title.Text)
	}
	if !slices.Equal(names(shadow.Authors), []string{"Chapter 4.3"}) {
		t.Errorf("names %q", names(shadow.Authors))
	}
}

// papers2/0320 (ceb-l, which loads amsart, with hyperref): hyperref's \maketitle calls amsart's as \HyOrg@maketitle, and
// the amsart profile reads it; the e-mail comes from the \email list. The stored stream predates the typed copy of the
// names, so the name is typed in the printed capitals and its case declared unobserved.
func TestRoleRecordCebTypesTheEmail(t *testing.T) {
	record := storeRecord(t, "papers2-0320")
	if name, affiliations, emails := recordAuthor(t, record, 0); name != "DAVID BEN-ZVI" || !slices.Equal(emails, []string{"erin4@example.org"}) ||
		!slices.Equal(affiliations, []string{"University of Texas at Austin"}) {
		t.Errorf("%q %v %v", name, affiliations, emails)
	}
	if !strings.Contains(strings.Join(record.Unobserved, "\n"), "authors: the class prints the names in uppercase") {
		t.Errorf("unobserved %v", record.Unobserved)
	}
}

// The record from the role marks alone (the default path) for the same papers: papers2/0254's four names with the \affil
// lines their marks bind and the starred e-mail line declared; slides/0001's title and name.
func TestRoleRecordOfTheSecondWaveClasses(t *testing.T) {
	record := storeRecord(t, "papers2-0254")
	if len(record.Authors) != 4 {
		t.Fatalf("papers2-0254: %d authors", len(record.Authors))
	}
	if name, affiliations, emails := recordAuthor(t, record, 1); name != "N. Gnan" || len(affiliations) != 2 || len(emails) != 0 {
		t.Errorf("papers2-0254: %q %v %v", name, affiliations, emails)
	}
	if !strings.Contains(strings.Join(record.Unobserved, "\n"), "emails") {
		t.Errorf("papers2-0254: unobserved %v", record.Unobserved)
	}
	record = storeRecord(t, "slides-0001")
	if record.Title != "Lecture 14: Hypothesis Testing Part I" || len(record.Authors) != 1 {
		t.Errorf("slides-0001: %q %v", record.Title, record.Authors)
	}
	// slides/0016: one \author entry (no \and) prints the name, an e-mail, a web address and the institute in one block,
	// which reads as four names; beamer prints one name per entry, so none is typed and the loss is declared.
	record = storeRecord(t, "slides-0016")
	if len(record.Authors) != 0 || !strings.Contains(strings.Join(record.Unobserved, "\n"), "one name per author entry") {
		t.Errorf("slides-0016: %v %v", record.Authors, record.Unobserved)
	}
}

// A beamer \institute's date and version lines ("Last updated on" then \today, slides/0005) are no affiliation; an
// institute line is.
func TestDateLine(t *testing.T) {
	for _, line := range []string{"November 21, 2026", "27th December 2026", "December 1st, 2026", "21 ottobre 2026", "Last updated on", "Updated:", "2026-11-21", "Version 1.2"} {
		if !dateLine(line) {
			t.Errorf("%q is a date line", line)
		}
	}
	for _, line := range []string{"Auburn University", "Department of Mathematics, May Hall", "CISPA Helmholtz Center", "Mayo Clinic"} {
		if dateLine(line) {
			t.Errorf("%q is no date line", line)
		}
	}
	front := RoleFront{Profile: "beamer"}
	if got := front.institutes([]string{"Last updated on", "November 21, 2026", "LAMBDA"}); !slices.Equal(got, []string{"LAMBDA"}) {
		t.Errorf("institutes %q", got)
	}
	if got := (RoleFront{Profile: "kernel"}).institutes([]string{"May 2020"}); len(got) != 1 {
		t.Errorf("kernel %q", got)
	}
}

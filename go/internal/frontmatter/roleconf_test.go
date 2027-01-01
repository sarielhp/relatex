package frontmatter

import (
	"slices"
	"strings"
	"testing"
)

// papers3/0593 (vldb): three names set apart by \qquad read as one six-word name; the record declares it and types no
// author, so the front matter stays untyped and declared.
func TestRoleRecordDeclaresNamesSetApartBySpace(t *testing.T) {
	record := storeRecord(t, "papers3-0593")
	if len(record.Authors) != 0 {
		t.Fatalf("authors %v", record.Authors)
	}
	if !slices.ContainsFunc(record.Unobserved, func(reason string) bool { return strings.Contains(reason, "apart by space alone") }) {
		t.Errorf("unobserved %q", record.Unobserved)
	}
}

// The conference classes (docs/reviews/collector-2026-11.md, "Front matter migration"), on stored streams with the old
// reader's front matter of a run made before the class had a profile.

// papers/0017 (ieeeconf, IEEEtran 1.6b): the addresses are \thanks notes labelled by the names' numbers; each author
// gets the address of its number; the addresses of the note's e-mail list are dealt out to them.
func TestRoleRecordIeeeconfTypesTheNumberedNoteAddresses(t *testing.T) {
	record := storeRecord(t, "papers-0017")
	typed := typedFront(record)
	for index, want := range []string{"MOBOTS Lab, EPFL, Lausanne, Switzerland", "ECAL, Lausanne, Switzerland"} {
		if name, affiliations, _ := typedAuthor(t, typed, index); !slices.Equal(affiliations, []string{want}) {
			t.Errorf("%s: %q", name, affiliations)
		}
	}
	if _, _, emails := typedAuthor(t, typed, 1); !slices.Equal(emails, []string{"frank45xxxxxxxxxx@example.org"}) {
		t.Errorf("Hernández: %q", emails)
	}
}

// A numbered note is no address where the profile does not say so: the same notes under the kernel profile.
func TestNumberedNotesAreAddressesOnlyWhereTheProfileSaysSo(t *testing.T) {
	authors := []RoleAuthor{{Name: "Ann", Marks: []string{"1"}}, {Name: "Bob", Marks: []string{"2"}}}
	notes := []string{"1 Somewhere University ann@example.org", "∗ Supported by a grant"}
	bindNoteEmails(authors, notes, false)
	if len(authors[0].Affiliations) != 0 || !slices.Equal(authors[0].Emails, []string{"ann@example.org"}) {
		t.Errorf("kernel: %+v", authors[0])
	}
	bindNoteEmails(authors, notes, true)
	if !slices.Equal(authors[0].Affiliations, []string{"Somewhere University"}) || len(authors[1].Affiliations) != 0 {
		t.Errorf("IEEEtran: %+v", authors)
	}
}

// An unmarked "The authors are with …" note that names its e-mails by the authors' names (papers6/1367) binds them and still
// gives every author the address, as printed.
func TestAllAuthorsNoteWithNamedEmailsTypesTheAddress(t *testing.T) {
	authors := []RoleAuthor{{Name: "Wenzhe Fan"}, {Name: "Shengheng Liu"}, {Name: "Chunguo Li"}}
	note := "The authors are with the School of Engineering, Southeast University, Nanjing, China, and also with the Purple " +
		"Mountain Laboratories, Nanjing, China (email: {wfan, s.liu, chunguoli}@seu.edu.cn)."
	bindNoteEmails(authors, []string{note}, true)
	want := note[:len(note)-len(" (email: {wfan, s.liu, chunguoli}@seu.edu.cn).")]
	for _, author := range authors {
		if !slices.Equal(author.Affiliations, []string{want}) {
			t.Errorf("%s: %q", author.Name, author.Affiliations)
		}
	}
}

// IEEE note sentences: "A and B are with …" stays whole, as printed (papers6/0926: the observed check holds "T.H. Cao is with" to it); an unmarked note with the only
// author's e-mail is that author's address (papers4/1015), an unmarked note without one (funding) is not.
func TestNoteAddressesOfIEEESentencesAndContactNotes(t *testing.T) {
	authors := []RoleAuthor{{Name: "Parker B. Edwards", Marks: []string{"1"}}, {Name: "Aravind Baskar", Marks: []string{"2"}}}
	bindNoteEmails(authors, []string{"1 Parker B. Edwards and C. Hills are with Department of Mathematics, Notre Dame"}, true)
	if !slices.Equal(authors[0].Affiliations, []string{"Parker B. Edwards and C. Hills are with Department of Mathematics, Notre Dame"}) {
		t.Errorf("sentence: %+v", authors[0])
	}
	// The sentence before the note's e-mail is its address, one run of printed text: neither the e-mail's place nor the
	// funding sentence after it (papers5/1185).
	pair := []RoleAuthor{{Name: "Zhenyuan Yuan", Marks: []string{"1"}}, {Name: "Minghui Zhu", Marks: []string{"1"}}}
	bindNoteEmails(pair, []string{"1 Zhenyuan Yuan and Minghui Zhu are with School of EECS, Pennsylvania State University, " +
		"University Park, PA 16802, USA (email: {zqy5086,muz16}@psu.edu). This work was partially supported by NSF grants."}, true)
	want := []string{"Zhenyuan Yuan and Minghui Zhu are with School of EECS, Pennsylvania State University, University Park, PA 16802, USA"}
	if !slices.Equal(pair[0].Affiliations, want) || !slices.Equal(pair[1].Affiliations, want) {
		t.Errorf("sentence before its e-mail: %+v", pair)
	}
	// A note whose text before its e-mail holds no letter gives no address.
	bare := []RoleAuthor{{Name: "Ann Lee", Marks: []string{"1"}}}
	bindNoteEmails(bare, []string{"1 (email: ann@example.org). Supported by a grant."}, true)
	if len(bare[0].Affiliations) != 0 {
		t.Errorf("e-mail alone: %+v", bare[0])
	}
	alone := []RoleAuthor{{Name: "Wei Gao"}}
	bindNoteEmails(alone, []string{"Supported by a grant.", "Mech-Mind Robotics. Email: grace46xx@example.org"}, true)
	if !slices.Equal(alone[0].Affiliations, []string{"Mech-Mind Robotics."}) || !slices.Equal(alone[0].Emails, []string{"grace46xx@example.org"}) {
		t.Errorf("contact: %+v", alone[0])
	}
}

// papers/0057 (INTERSPEECH 2023): addresses by their marks; the one e-mail printed unmarked under seven names is
// nobody's for sure, so no e-mail is typed.
func TestRoleRecordInterspeechTypesNoEmailSharedByMoreAuthorsThanItHas(t *testing.T) {
	record := storeRecord(t, "papers-0057")
	typed := typedFront(record)
	for index, want := range map[int]string{0: "Data Science Research Center", 4: "Mashang Consumer Finance"} {
		name, affiliations, emails := typedAuthor(t, typed, index)
		if len(affiliations) != 1 || !strings.HasPrefix(affiliations[0], want) || len(emails) != 0 {
			t.Errorf("%s: %q %q", name, affiliations, emails)
		}
	}
}

// papers/1176 (Interspeech 2025): \author[affiliation=1]{Maksim}{Borisov} prints "Maksim Borisov"; the old reader kept
// the first name only, and the printed names complete it.
func TestRoleRecordInterspeechCompletesTheNames(t *testing.T) {
	record := storeRecord(t, "papers-1176")
	typed := typedFront(record)
	for index, want := range []string{"Maksim Borisov", "Egor Spirin", "Daria Diatlova"} {
		if name, affiliations, _ := typedAuthor(t, typed, index); name != want || len(affiliations) != 1 {
			t.Errorf("%q, want %q: %q", name, want, affiliations)
		}
	}
}

// papers4/1021 (LIPIcs): one author per \author entry, each with its own affiliation.
func TestRoleRecordLipicsBindsEachEntry(t *testing.T) {
	record := storeRecord(t, "papers4-1021")
	typed := typedFront(record)
	if name, affiliations, _ := typedAuthor(t, typed, 1); len(affiliations) != 1 || !strings.HasPrefix(affiliations[0], "Instituto de Matemáticas") { //nolint:misspell // Spanish institution
		t.Errorf("%s: %q", name, affiliations)
	}
}

// papers/0098 (ieeecolor): one name per line, each with its mark and its own e-mail, then the labelled addresses; each
// author gets its own e-mail and the address its mark names.
func TestRoleShadowReadsOneNamePerLine(t *testing.T) {
	records, _ := roleFixture(t, "role-store-papers-0098.json")
	shadow, _ := RoleShadow(records)
	if len(shadow.Authors) != 7 {
		t.Fatalf("authors %+v", shadow.Authors)
	}
	first, fifth := shadow.Authors[0], shadow.Authors[4]
	if first.Name != "Kazi Rafat" || !slices.Equal(first.Emails, []string{"heidi47xxxxx@example.org"}) ||
		len(first.Affiliations) != 1 || !strings.HasPrefix(first.Affiliations[0], "Department of Electrical") {
		t.Errorf("first %+v", first)
	}
	if fifth.Name != "Fuad Rahman" || !slices.Equal(fifth.Affiliations, []string{"Apurba Technologies Limited, Dhaka, Bangladesh"}) {
		t.Errorf("fifth %+v", fifth)
	}
}

// ifacconf: "Technische Universität Ilmenau, … Germany (ivan48x@example.org)." leaves no lone period.
func TestExtractEmailsLeavesNoLonePeriod(t *testing.T) {
	rest, emails := extractEmails("Somewhere University, Germany (ann@example.org).")
	if rest != "Somewhere University, Germany" || !slices.Equal(emails, []string{"ann@example.org"}) {
		t.Errorf("%q %q", rest, emails)
	}
}

// An unmarked IEEE note that says "The authors are with …" is every author's address, as printed (papers5/1297, 1377); a
// note about some other subject, or one that names no e-mail, is none.
func TestAnIEEENoteThatPlacesAllTheAuthorsGivesThemItsAddress(t *testing.T) {
	pair := func() []RoleAuthor { return []RoleAuthor{{Name: "Foad Sohrabi"}, {Name: "Wei Yu"}} }
	note := "The authors are with The Edward S. Rogers Sr. Department of Electrical and Computer Engineering, University of Toronto, " +
		"10 King's College Road, Toronto, Ontario M5S 3G4, Canada (e-mails: {fsohrabi, weiyu}@comm.utoronto.ca)."
	want := []string{"The authors are with The Edward S. Rogers Sr. Department of Electrical and Computer Engineering, University of Toronto, " +
		"10 King's College Road, Toronto, Ontario M5S 3G4, Canada"}
	authors := pair()
	bindNoteEmails(authors, []string{note}, true)
	for _, author := range authors {
		if !slices.Equal(author.Affiliations, want) {
			t.Errorf("%s: %q", author.Name, author.Affiliations)
		}
	}
	other := pair()
	bindNoteEmails(other, []string{"Some of us are with Acme Corp. (e-mails: {a, b}@acme.example)."}, true)
	if len(other[0].Affiliations) != 0 || len(other[1].Affiliations) != 0 {
		t.Errorf("another subject: %+v", other)
	}
}

// Address lines whose marks no name carries (llncs's \institute{A \and B} under names with no \inst) are kept apart on the
// entry's first author, so the record declares them by their printed text (papers5/1392); a mark claims its own line, and a
// single name takes every line.
func TestAddressLinesNoNameClaimsAreKeptApart(t *testing.T) {
	mark := func(text string) string { return markOpen + text + markClose }
	authors, _ := bindAuthors([]string{"Ann Author" + mark("1") + " and Bob Writer" + mark("2"),
		mark("1") + "University of Innsbruck, Austria", mark("3") + "Radboud University, Nijmegen"}, nil)
	if len(authors) != 2 || !slices.Equal(authors[0].Affiliations, []string{"University of Innsbruck, Austria"}) || len(authors[1].Affiliations) != 0 {
		t.Fatalf("typed: %+v", authors)
	}
	if want := []string{"Radboud University, Nijmegen"}; !slices.Equal(authors[0].Unclaimed, want) {
		t.Errorf("unclaimed: %q", authors[0].Unclaimed)
	}
	alone, _ := bindAuthors([]string{"Ann Author", "University of Innsbruck, Austria"}, nil)
	if len(alone[0].Unclaimed) != 0 || len(alone[0].Affiliations) != 1 {
		t.Errorf("one name: %+v", alone[0])
	}
}

package frontmatter

import (
	"slices"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/frontpage"
)

// The values the role marks type (rolevalues.go, rolerecord.go) on stored streams: each author's printed name with the
// addresses and e-mails the marks bind, and what the record declares where they do not bind.

// typedFront returns the authors typed from role marks.
func typedFront(record RoleRecord) []FrontAuthor { return record.Authors }

func typedAuthor(t *testing.T, authors []FrontAuthor, index int) (name string, affiliations, emails []string) {
	t.Helper()
	if index >= len(authors) {
		t.Fatalf("missing author %d in %v", index, authors)
	}
	author := authors[index]
	return author.Name, author.Affiliations, author.Emails
}

// unobserved is whether the record declares a loss that names text.
func unobserved(record RoleRecord, text string) bool {
	return slices.ContainsFunc(record.Unobserved, func(reason string) bool { return strings.Contains(reason, text) })
}

// papers/0021 (revtex, grouped addresses): the addresses and the \email notes come from the role marks, each bound to
// its author; the typed authors validate.
func TestRoleRecordRevtexTypesAddressesAndEmails(t *testing.T) {
	typed := typedFront(storeRecord(t, "papers-0021"))
	name, affiliations, emails := typedAuthor(t, typed, 0)
	if name != "André Schella" || !slices.Equal(emails, []string{"erin64xxxxx@example.org"}) || len(affiliations) != 1 {
		t.Errorf("first author %q %q %q", name, affiliations, emails)
	}
	_, affiliations, _ = typedAuthor(t, typed, 2)
	if !slices.Equal(affiliations, []string{"Institute for Multiscale Simulation, Nägelsbachstrasse 49b, 91052 Erlangen, Germany"}) {
		t.Errorf("third author's affiliations %q", affiliations)
	}
	if err := frontpage.ValidateAuthorsTyped(typed); err != nil {
		t.Fatal(err)
	}
}

// papers/0024 (revtex, superscriptaddress): the numbered addresses go to the names their marks give.
func TestRoleRecordRevtexBindsByMarks(t *testing.T) {
	typed := typedFront(storeRecord(t, "papers-0024"))
	strasbourg := []string{"Strasbourg University, CNRS-IPHC, BP28 67037 Strasbourg Cedex 2, France"}
	_, first, _ := typedAuthor(t, typed, 0)
	_, third, _ := typedAuthor(t, typed, 2)
	if !slices.Equal(first, strasbourg) || !slices.Equal(third, strasbourg) {
		t.Errorf("affiliations %q %q", first, third)
	}
}

// A printed value that cannot be a typed value is not typed: a title with a formula is typed from its blocks (by the
// caller), a malformed e-mail is left out and declared; a valid one is typed once, and an address the marks bind loses
// its note symbol. papers4/0882: an address put together from an address line and another role's word is not text of
// one role, and is declared.
func TestRoleRecordTypesOnlyValuesThatCanStand(t *testing.T) {
	shadow := RoleFront{Profile: "revtex", Title: RoleText{Text: "Fast " + formulaMark + " methods"},
		Authors: []RoleAuthor{{Name: "Ada Lovelace", Affiliations: []string{}, Emails: []string{"ada@lab"}}},
		roles:   map[string]roleState{"title": {observed: true}, "authors": {observed: true}},
		printed: map[string][]string{"title": {"Fast", "methods"}, "authors": {"AdaLovelace∗", "ada@lab"}}}
	record := shadow.Record()
	if !record.TitleFormula || slices.Contains(record.Fields, "title") {
		t.Errorf("a title with a formula: %q %v", record.Title, record.Fields)
	}
	if _, _, emails := typedAuthor(t, typedFront(record), 0); len(emails) != 0 || !unobserved(record, `e-mail: "ada@lab"`) {
		t.Errorf("a malformed e-mail: %q %v", emails, record.Unobserved)
	}
	shadow.Title = RoleText{Text: "Fast methods"}
	shadow.Authors[0].Emails = []string{"bob71@x.org", "bob71@x.org"}
	shadow.Authors[0].Affiliations = []string{"∗Analytical Engine Lab"}
	shadow.roles["address"] = roleState{observed: true}
	shadow.printed = map[string][]string{"title": {"Fast", "methods"}, "authors": {"AdaLovelace∗", "bob71@x.org"},
		"address": {"∗AnalyticalEngine", "Engine", "Lab"}}
	record = shadow.Record()
	if record.Title != "Fast methods" || !slices.Equal(record.Fields, []string{"title"}) {
		t.Fatalf("title %q fields %v", record.Title, record.Fields)
	}
	if _, affiliations, emails := typedAuthor(t, typedFront(record), 0); !slices.Equal(affiliations, []string{"Analytical Engine Lab"}) ||
		!slices.Equal(emails, []string{"bob71@x.org"}) {
		t.Errorf("author %q %q", affiliations, emails)
	}
	shadow.Authors[0].Affiliations = []string{"Analytical Engine Lab retired"}
	shadow.printed["thanks"] = []string{"retired"}
	record = shadow.Record()
	if _, affiliations, _ := typedAuthor(t, typedFront(record), 0); len(affiliations) != 0 || !unobserved(record, "Analytical Engine Lab retired") {
		t.Errorf("an address of two roles was typed: %q %v", affiliations, record.Unobserved)
	}
}

// papers/0123 (IEEEtran): the printed names are the typed ones ("IEEE Senior Member" is no author); names the class
// prints in capitals are typed as printed and their case is declared unobserved.
func TestRoleRecordTypesThePrintedNames(t *testing.T) {
	shadow := RoleFront{Profile: "IEEEtran", Authors: []RoleAuthor{{Name: "Ada Lovelace", Affiliations: []string{"Lab"}}},
		roles:   map[string]roleState{"authors": {observed: true}},
		printed: map[string][]string{"authors": {"AdaLovelace,SeniorMember,IEEE", "Lab"}}}
	if record := shadow.Record(); len(record.Authors) != 1 || unobserved(record, "authors:") {
		t.Fatalf("authors %v, unobserved %v", record.Authors, record.Unobserved)
	}
	shadow.Authors[0].Name, shadow.NamesStyle = "ADA LOVELACE", "uppercase"
	shadow.printed["authors"][0] = "ADALOVELACE,SeniorMember,IEEE"
	if record := shadow.Record(); !unobserved(record, "the class prints the names in uppercase") {
		t.Errorf("unobserved %v", record.Unobserved)
	}
}

func TestRoleFieldsValidation(t *testing.T) {
	for _, record := range []any{
		map[string]any{"profile": "revtex", "fields": []any{"decorations"}},
		map[string]any{"profile": "revtex", "fields": []any{"authors", "authors"}},
		map[string]any{"profile": "", "fields": []any{"authors"}},
		map[string]any{"profile": "revtex", "fields": []any{}},
		"revtex",
	} {
		if _, err := frontpage.DecodeRoleFields(record); err == nil {
			t.Errorf("accepted %v", record)
		}
	}
	want := []string{"title", "authors", "abstract"}
	role, err := frontpage.DecodeRoleFields(map[string]any{
		"profile": "revtex", "fields": []any{want[0], want[1], want[2]},
	})
	if err != nil || role.Profile != "revtex" || !slices.Equal(role.Fields, want) {
		t.Fatalf("decoded %+v, %v", role, err)
	}
}

// papers5/1245 (aastex 5): the \altaffiltext notes are the address role; each goes to the names whose \altaffilmark
// gives its number (Davé has three), and the e-mail printed in the first note goes to its author.
func TestRoleRecordAastex5TypesTheAltaffiltextNotes(t *testing.T) {
	record := storeRecord(t, "papers5-1245")
	typed := typedFront(record)
	name, affiliations, emails := typedAuthor(t, typed, 0)
	eso := "Examples Southern Observatory/Joint ALMA Observatory, 3107 Alonso de Cordova, Santiago, Chile"
	if name != "Tommy Wiklind" || !slices.Equal(affiliations, []string{eso}) || !slices.Equal(emails, []string{"alic@example.org"}) {
		t.Errorf("first author %q %q %q", name, affiliations, emails)
	}
	if name, affiliations, _ = typedAuthor(t, typed, 11); name != "Romeel Davé" || len(affiliations) != 3 {
		t.Errorf("%q %q", name, affiliations)
	}
	for i := range typed {
		if _, affiliations, _ := typedAuthor(t, typed, i); len(affiliations) == 0 {
			t.Errorf("author %d has no affiliation", i)
		}
	}
}

// papers5/1359 (elsarticle, labelled \address): the names agree; each author gets the addresses its labels name, which
// the old reader does not type. The e-mail note names its author ("car@example.org (I.S. Burmistrov)"): the e-mail is
// his alone.
func TestRoleRecordElsarticleBindsByLabels(t *testing.T) {
	record := storeRecord(t, "papers5-1359")
	typed := typedFront(record)
	for i, want := range [][]string{{"car@example.org"}, {}, {}, {}} {
		if name, _, emails := typedAuthor(t, typed, i); !slices.Equal(emails, want) {
			t.Errorf("%s: e-mails %q", name, emails)
		}
	}
	landau := "L.D. Landau Institute for Theoretical Physics, Kosygina street 2, 119334 Moscow, Russia"
	want := map[int]int{0: 4, 1: 3, 2: 4, 3: 4}
	for i, count := range want {
		name, affiliations, _ := typedAuthor(t, typed, i)
		if len(affiliations) != count || affiliations[0] != landau {
			t.Errorf("%s: %q", name, affiliations)
		}
	}
	if _, affiliations, _ := typedAuthor(t, typed, 3); affiliations[3] != "Petersburg Nuclear Physics Institute, 188300, St.Petersburg, Russia" {
		t.Errorf("fourth author's last address %q", affiliations[3])
	}
}

// papers6/0933 (elsarticle, one \author of seven names over two lines, hand-made labels): the seven printed names are
// typed, but the reading gives the addresses and e-mails to the second line's names only, though the first line's names
// print the same labels: the marks do not bind, so no name gets an address or an e-mail (rolerecord_test.go holds the
// declarations).
func TestRoleRecordTypesTheNamesWhenTheMarksDoNotBind(t *testing.T) {
	typed := typedFront(storeRecord(t, "papers6-0933"))
	if len(typed) != 7 {
		t.Fatalf("authors %v", typed)
	}
	if name, affiliations, emails := typedAuthor(t, typed, 0); name != "Qikai Wei" || len(affiliations) != 0 || len(emails) != 0 {
		t.Errorf("first author %q %q %q", name, affiliations, emails)
	}
	if name, affiliations, emails := typedAuthor(t, typed, 6); name != "Huansheng Ning" || len(affiliations) != 0 || len(emails) != 0 {
		t.Errorf("last author %q %q %q", name, affiliations, emails)
	}
	if err := frontpage.ValidateAuthorsTyped(typed); err != nil {
		t.Fatal(err)
	}
}

// Names that print the same affiliation labels with different affiliations: the marks do not bind; note symbols and
// unknown formula marks are no labels.
func TestMarksBind(t *testing.T) {
	front := func(authors ...RoleAuthor) RoleFront { return RoleFront{Authors: authors} }
	a := RoleAuthor{Name: "A", Marks: []string{"∗", "a"}, Affiliations: []string{"X"}}
	b := RoleAuthor{Name: "B", Marks: []string{"a"}, Affiliations: []string{}}
	c := RoleAuthor{Name: "C", Marks: []string{"†", "a"}, Affiliations: []string{"X"}}
	d := RoleAuthor{Name: "D", Marks: []string{"∗"}, Affiliations: []string{}}
	if front(a, b).marksBind() || !front(a, c).marksBind() || !front(a, d).marksBind() || !front(d, b).marksBind() {
		t.Error("marksBind")
	}
	// papers5/1318 (aastex63): "4,5" and "5,4" are the same marks; the same two addresses in the other order are the same.
	e := RoleAuthor{Name: "E", Marks: []string{"4", "5"}, Affiliations: []string{"MPE", "USM"}}
	f := RoleAuthor{Name: "F", Marks: []string{"5", "4"}, Affiliations: []string{"USM", "MPE"}}
	g := RoleAuthor{Name: "G", Marks: []string{"5", "4"}, Affiliations: []string{"USM", "Other"}}
	if !front(e, f).marksBind() || front(e, g).marksBind() {
		t.Error("marksBind: addresses compare as a set")
	}
	// A note symbol labels one more address ("John Chisholm1, ∗" with \altaffiliation{Hubble Fellow}); without one, the
	// extra address is a different binding.
	h := RoleAuthor{Name: "H", Marks: []string{"1"}, Affiliations: []string{"UT"}}
	i := RoleAuthor{Name: "I", Marks: []string{"1", "∗"}, Affiliations: []string{"UT", "Hubble Fellow"}}
	j := RoleAuthor{Name: "J", Marks: []string{"1"}, Affiliations: []string{"UT", "Hubble Fellow"}}
	// Near misses stay refused: two extra addresses, an extra address the unnoted name holds, a different address instead.
	k := RoleAuthor{Name: "K", Marks: []string{"1", "∗"}, Affiliations: []string{"UT", "Hubble Fellow", "Other"}}
	l := RoleAuthor{Name: "L", Marks: []string{"1", "∗"}, Affiliations: []string{"UT"}}
	m := RoleAuthor{Name: "M", Marks: []string{"1", "∗"}, Affiliations: []string{"Elsewhere", "Hubble Fellow"}}
	if front(h, k).marksBind() || front(i, h).marksBind() != true || front(l, j).marksBind() || front(h, m).marksBind() {
		t.Error("marksBind: near misses of a note symbol's address")
	}
	if !front(h, i).marksBind() || front(h, j).marksBind() {
		t.Error("marksBind: a note symbol's extra address")
	}
}

// papers4/0958 (acmart): an \affiliation after two \author commands is both authors' (the old reader gave it to the
// second only); every other author has the affiliation of its own block.
func TestRoleRecordAcmartSharesTheAffiliation(t *testing.T) {
	typed := typedFront(storeRecord(t, "papers4-0958"))
	polyu := []string{"Hong Kong Polytechnic University Hong Kong, China"}
	for _, index := range []int{0, 1, 2, 3} {
		if name, affiliations, _ := typedAuthor(t, typed, index); !slices.Equal(affiliations, polyu) {
			t.Errorf("%s: %q", name, affiliations)
		}
	}
	for index, want := range []string{"Beijing University of Posts and Telecommunications Beijing, China",
		"Independent Researcher Hong Kong, China", "Swiss Federal Technology Institute of Lausanne (EPFL) Lausanne, Switzerland",
		"Hong Kong University of Science and Technology (HKUST) Hong Kong, China"} {
		if name, affiliations, _ := typedAuthor(t, typed, index+4); !slices.Equal(affiliations, []string{want}) {
			t.Errorf("%s: %q", name, affiliations)
		}
	}
}

// papers/0044 (IEEEtran, one \IEEEauthorblockA for three names): the names agree; the block's rows, which the old reader
// does not type, become every author's affiliations; the brace list of e-mails is no address.
func TestRoleRecordIEEEtranTypesTheSharedBlock(t *testing.T) {
	record := storeRecord(t, "papers-0044")
	typed := typedFront(record)
	rows := []string{"Department of Applied Mathematics and Computer Science", "Technical University of Denmark", "Lyngby, Denmark"}
	for i := range 3 {
		if _, affiliations, emails := typedAuthor(t, typed, i); !slices.Equal(affiliations, rows) || len(emails) != 0 {
			t.Errorf("author %d: %q %q", i, affiliations, emails)
		}
	}
}

// papers5/1207 (IEEEtran, \IEEEauthorrefmark): the affiliation goes to the names whose mark it carries; the author whose
// mark names only an e-mail list gets none.
func TestRoleRecordIEEEtranBindsByRefmarks(t *testing.T) {
	typed := typedFront(storeRecord(t, "papers5-1207"))
	usc := []string{"University of Southern California"}
	for i, want := range [][]string{usc, usc, {}, usc} {
		if name, affiliations, _ := typedAuthor(t, typed, i); !slices.Equal(affiliations, want) {
			t.Errorf("%s: %q", name, affiliations)
		}
	}
}

// papers4/1105 (llncs): the one \institute's lines and its \email are the author's; the old reader typed neither.
func TestRoleRecordLlncsTypesTheInstitute(t *testing.T) {
	record := storeRecord(t, "papers4-1105")
	typed := typedFront(record)
	lines := []string{"Theoretical Computer Science, ETH Zürich", "CH-8092 Zürich, Switzerland"}
	if name, affiliations, emails := typedAuthor(t, typed, 0); !slices.Equal(affiliations, lines) ||
		!slices.Equal(emails, []string{"dave73xx@example.org"}) {
		t.Errorf("%s: %q %q", name, affiliations, emails)
	}
}

// papers6/0584 (llncs): the \email brace list broken over two lines is no affiliation; every author keeps the
// institute only.
func TestRoleRecordDropsThePiecesOfAnEmailList(t *testing.T) {
	typed := typedFront(storeRecord(t, "papers6-0584"))
	for index := range typed {
		name, affiliations, _ := typedAuthor(t, typed, index)
		if len(affiliations) != 1 || !strings.HasPrefix(affiliations[0], "National Key Laboratory") {
			t.Errorf("%s: %q", name, affiliations)
		}
	}
}

// papers2/0339 (llncs, ECCV): the source keeps the review copy's "Anonymous ECCV submission" beside the printed names;
// the names are the printed ones, each with its institute.
func TestRoleRecordLlncsTypesThePrintedNames(t *testing.T) {
	record := storeRecord(t, "papers2-0339")
	typed := typedFront(record)
	want := map[string]string{"Haoran Wang": "ETH Zürich", "Tong Shen": "JD AI Research", "Wei Zhang": "JD AI Research",
		"Ling-Yu Duan": "Peking University", "Tao Mei": "JD AI Research"}
	authors := typed
	if len(authors) != len(want) {
		t.Fatalf("%d authors", len(authors))
	}
	for index := range authors {
		if name, affiliations, _ := typedAuthor(t, typed, index); !slices.Equal(affiliations, []string{want[name]}) {
			t.Errorf("%s: %q", name, affiliations)
		}
	}
}

// Names the reading cannot cut are declared, never typed whole: papers2/0310 sets its names apart with \quad, so no
// author is typed (and the record is none); papers/0069 (kernel) joins a name with its address line. papers6/1231
// (llncs) breaks its \author with \\: the four printed names are typed, each with its institutes.
func TestRoleRecordDeclaresNamesItCannotCut(t *testing.T) {
	record := storeRecord(t, "papers2-0310")
	if len(record.Authors) != 0 || !unobserved(record, "reads as several names the page sets apart by space alone") {
		t.Errorf("papers2-0310: %v %v", record.Authors, record.Unobserved)
	}
	// papers/0069 prints "Akriti Sinha*, Sarvesh Mangla and Abhirup Datta Indian Institute of Technology Indore, India"
	// as one line of the authors role: the third name runs into its address, and the address's tail "India" would read as
	// a fourth author. No cut of that line is proven, so no name is typed (never "India").
	record = storeRecord(t, "papers-0069")
	if len(record.Authors) != 0 ||
		!unobserved(record, `"Abhirup Datta Indian Institute of Technology Indore" reads as several names`) ||
		!unobserved(record, "no name is typed") {
		t.Errorf("papers-0069: %v %v", record.Authors, record.Unobserved)
	}
	for _, line := range record.Unobserved {
		if strings.Contains(line, `"India"`) {
			t.Errorf("papers-0069: %q", line)
		}
	}
	typed := typedFront(storeRecord(t, "papers6-1231"))
	for index, want := range []string{"Daniel Marczak", "Bartłomiej Twardowski", "Tomasz Trzciński", "Sebastian Cygert"} {
		if name, affiliations, _ := typedAuthor(t, typed, index); name != want || len(affiliations) < 2 {
			t.Errorf("papers6-1231: %q %q", name, affiliations)
		}
	}
}

// papers/0147 (kernel): the old reader filed the second and third lines of names as an affiliation; the printed names
// are twelve, each with Microsoft Research.
func TestRoleRecordKernelTypesThePrintedNames(t *testing.T) {
	record := storeRecord(t, "papers-0147")
	typed := typedFront(record)
	authors := typed
	if len(authors) != 12 {
		t.Fatalf("%d authors", len(authors))
	}
	if name, affiliations, _ := typedAuthor(t, typed, 3); name != "Rasika Chakravarthy" ||
		!slices.Equal(affiliations, []string{"Microsoft Research"}) {
		t.Errorf("%s: %q", name, affiliations)
	}
}

// papers2/0390 (mnras, kernel profile): the old reader split the first labelled address line into six more "names"
// ("¹ Department of Astronomy", "Yale University", ...); the printed names are the eleven real ones, each with the
// addresses of its marks, and those pieces may go: each lies inside an address the marks bound.
func TestRoleRecordDropsTheAddressPiecesTheOldReaderTookForNames(t *testing.T) {
	typed := typedFront(storeRecord(t, "papers2-0390"))
	authors := typed
	if len(authors) != 11 {
		t.Fatalf("%d authors", len(authors))
	}
	if name, affiliations, _ := typedAuthor(t, typed, 2); name != "Dante Minniti" || len(affiliations) != 3 ||
		!strings.HasPrefix(affiliations[2], "Vatican Observatory") {
		t.Errorf("%s: %q", name, affiliations)
	}
	if name, affiliations, _ := typedAuthor(t, typed, 10); name != "Valentin D. Ivanov" ||
		!slices.Equal(affiliations, []string{"Examples Southern Observatory, Karl-Schwarzschild-Straße 2, D-85748 Garching bei München, Germany."}) {
		t.Errorf("%s: %q", name, affiliations)
	}
	// The \thanks note (set at \end{keywords}, the mnras profile) repeats the ★ printed right after the marks "1, 2".
	if name, _, emails := typedAuthor(t, typed, 0); !slices.Equal(emails, []string{"erin74xxxxxxx@example.org"}) {
		t.Errorf("%s: e-mails %q", name, emails)
	}
	if name, _, emails := typedAuthor(t, typed, 1); len(emails) != 0 {
		t.Errorf("%s: e-mails %q", name, emails)
	}
}

// papers3/0629 (iopart): the \footnote inside \author is a note, not the names' line; each author gets the address of
// its mark. The unlabelled \ead line prints no mark, so its e-mail binds to nobody and is not typed.
func TestRoleRecordIopTypesTheAddressesOfTheMarks(t *testing.T) {
	typed := typedFront(storeRecord(t, "papers3-0629"))
	names := []string{"Sebastian Krinner", "Tilman Esslinger", "Jean-Philippe Brantut"}
	for index, want := range []string{"Institute for Quantum Electronics", "Institute for Quantum Electronics", "Institute of Physics, EPFL"} {
		name, affiliations, emails := typedAuthor(t, typed, index)
		if name != names[index] || len(affiliations) != 1 || !strings.HasPrefix(affiliations[0], want) || len(emails) != 0 {
			t.Errorf("%s: %q %q", name, affiliations, emails)
		}
	}
}

// papers/0045 (jpconf): the unlabelled e-mail line under the labelled addresses went to all five authors; an e-mail two
// authors got is bound to none, so no e-mail is typed. The addresses follow the marks.
func TestRoleRecordTypesNoEmailEveryAuthorGot(t *testing.T) {
	record := storeRecord(t, "papers-0045")
	typed := typedFront(record)
	for index, count := range []int{1, 1, 1, 2, 2} {
		if name, affiliations, emails := typedAuthor(t, typed, index); len(affiliations) != count || len(emails) != 0 {
			t.Errorf("%s: %q %q", name, affiliations, emails)
		}
	}
}

// papers2/0414 (cas-sc): the e-mail note names each address's author ("heidi37xxxxx@example.org (M. Boreale); ...").
func TestRoleRecordCasBindsTheEmailsTheNoteNames(t *testing.T) {
	record := storeRecord(t, "papers2-0414")
	typed := typedFront(record)
	for index, want := range []string{"heidi37xxxxx@example.org", "ivan38xxxx@example.org", "frank75xxxxxxxxxx@example.org"} {
		if name, affiliations, emails := typedAuthor(t, typed, index); len(affiliations) != 1 || !slices.Equal(emails, []string{want}) {
			t.Errorf("%s: %q %q", name, affiliations, emails)
		}
	}
}

// papers6/1383 (gOMS2e, interact): the old reader typed one author, the four names and the addresses joined; the
// printed names are four, each with the address of its letter.
func TestRoleRecordInteractTypesThePrintedNames(t *testing.T) {
	record := storeRecord(t, "papers6-1383")
	typed := typedFront(record)
	for index, want := range []string{"John D Pryce", "Nedialko S Nedialkov", "Guangning Tan", "Xiao Li"} {
		if name, affiliations, _ := typedAuthor(t, typed, index); name != want || len(affiliations) != 1 {
			t.Errorf("%s: %q", name, affiliations)
		}
	}
}

// papers6/0759 (kernel): the names print with no separator but their marks ("Weichuan Deng𝑎 Ronakdilip Shah𝑎 ...");
// a mark then a space then a letter ends a name, so the four names are read and agree with the old reader's, and each
// author gets the addresses of its marks (the old reader gave every author all three).
func TestRoleRecordSplitsNamesAfterTheirMarks(t *testing.T) {
	record := storeRecord(t, "papers6-0759")
	typed := typedFront(record)
	for index, count := range []int{1, 1, 2, 1} {
		if name, affiliations, _ := typedAuthor(t, typed, index); len(affiliations) != count {
			t.Errorf("%s: %q", name, affiliations)
		}
	}
	if name, _, emails := typedAuthor(t, typed, 2); !slices.Equal(emails, []string{"grace76xxxxxxx@example.org"}) {
		t.Errorf("%s: e-mails %q", name, emails)
	}
}

// papers2/0297 (elsart): each \author is set where it is called and the source's commas are outside the role, so the
// names print apart only by their marks ("R.A. Laing^{a,b} J.R. Canvin^{a} A.H. Bridle^{c}"); each gets the
// addresses its labels name.
func TestRoleRecordElsartBindsByLabels(t *testing.T) {
	record := storeRecord(t, "papers2-0297")
	typed := typedFront(record)
	for index, want := range [][]string{{"Astrophysics", "Space Science"}, {"Astrophysics"}, {"National Radio"}} {
		name, affiliations, _ := typedAuthor(t, typed, index)
		if len(affiliations) != len(want) {
			t.Fatalf("%s: %q", name, affiliations)
		}
		for at, prefix := range want {
			if !strings.HasPrefix(affiliations[at], prefix) {
				t.Errorf("%s: %q", name, affiliations)
			}
		}
	}
}

// papers5/1489 (iopart, blocks): each \author is followed by its own \address and \ead lines; every call of \author is
// the next author (each_call), and the lines after it are that author's.
func TestRoleRecordIopBindsEachBlock(t *testing.T) {
	record := storeRecord(t, "papers5-1489")
	typed := typedFront(record)
	for index, want := range []struct {
		affiliations int
		emails       []string
	}{{1, []string{"heidi7@example.org"}}, {2, []string{}}, {1, []string{}}, {1, []string{}}} {
		if name, affiliations, emails := typedAuthor(t, typed, index); len(affiliations) != want.affiliations || !slices.Equal(emails, want.emails) {
			t.Errorf("%s: %q %q", name, affiliations, emails)
		}
	}
}

func TestNamesAuthor(t *testing.T) {
	for _, c := range []struct {
		short, name string
		want        bool
	}{
		{"M. Boreale", "Michele Boreale", true},
		{"A. Pompa Di Gregorio", "Alessandro Pompa Di Gregorio", true},
		{"I.S. Burmistrov", "I.S. Burmistrov", true},
		{"Michele Boreale", "Michele Boreale", true},
		{"L. Boreale", "Michele Boreale", false},
		{"M. Collodi", "Michele Boreale", false},
		{"M.", "Michele Boreale", false},
	} {
		if got := namesAuthor(c.short, c.name); got != c.want {
			t.Errorf("namesAuthor(%q, %q) = %v", c.short, c.name, got)
		}
	}
}

// papers3/0613 (kernel, hand-made marks): each author has the address of its mark; the old reader gave all both.
func TestRoleRecordKernelBindsByMarks(t *testing.T) {
	record := storeRecord(t, "papers3-0613")
	typed := typedFront(record)
	for index, prefix := range []string{"Astronomical Institute", "Racah Institute", "Astronomical Institute"} {
		if name, affiliations, _ := typedAuthor(t, typed, index); len(affiliations) != 1 ||
			!strings.HasPrefix(affiliations[0], prefix) {
			t.Errorf("%s: %q", name, affiliations)
		}
	}
}

// papers3/0669 (kernel): "Center for Astrophysics $|$ Harvard \& Smithsonian" keeps its bar as text; it opens no
// affiliation.
func TestRoleRecordKernelReadsABarAsText(t *testing.T) {
	record := storeRecord(t, "papers3-0669")
	typed := typedFront(record)
	name, affiliations, _ := typedAuthor(t, typed, 3)
	if name != "J. Leja" || len(affiliations) != 2 ||
		affiliations[1] != "Center for Astrophysics | Harvard & Smithsonian, 60 Garden St. Cambridge, MA 02138, USA" {
		t.Errorf("%s: %q", name, affiliations)
	}
	// The box that measured the line without its bar is a copy of it, not more text of the last address.
	berkeley := []string{"Department of Astronomy, University of California, Berkeley, CA 94720-3411, USA"}
	if name, affiliations, _ := typedAuthor(t, typed, 10); name != "K. Zhang" || !slices.Equal(affiliations, berkeley) {
		t.Errorf("%s: %q", name, affiliations)
	}
}

// papers3/0747 and papers3/0790 (kernel): one line or note lists two authors' e-mails and the reading gives both to
// one author; no e-mail is typed, and each is declared.
func TestRoleRecordDeclaresTheEmailsOneAuthorTakesAll(t *testing.T) {
	for paper, want := range map[string][]string{"papers3-0747": {"ivan68xxx@example.org", "judy69x@example.org"},
		"papers3-0790": {"ivan@example.org", "judy7@example.org", "alic@example.org"}} {
		record := storeRecord(t, paper)
		for index := range record.Authors {
			if name, _, emails := recordAuthor(t, record, index); len(emails) != 0 {
				t.Errorf("%s %s: %q", paper, name, emails)
			}
		}
		if !slices.Equal(record.UnboundEmails, want) || !unobserved(record, "emails: one author got several e-mails") {
			t.Errorf("%s: unbound %q, unobserved %v", paper, record.UnboundEmails, record.Unobserved)
		}
	}
}

func TestEmailsBind(t *testing.T) {
	for _, test := range []struct {
		emails [][]string
		want   bool
	}{
		{[][]string{{}, {"a@x.org", "b@x.org"}}, false},
		{[][]string{{"a@x.org"}, {"b@x.org", "c@x.org"}}, true},
		{[][]string{{}, {"b@x.org"}}, true},
		// papers6/0618: a list of all the e-mails held whole by every author is bound to none of them.
		{[][]string{{"a@x.org", "b@x.org"}, {"a@x.org", "b@x.org"}}, false},
	} {
		var front RoleFront
		for _, emails := range test.emails {
			front.Authors = append(front.Authors, RoleAuthor{Emails: emails})
		}
		if front.emailsBind() != test.want {
			t.Errorf("%q: %v", test.emails, !test.want)
		}
	}
}

// amsart prints its title and names in capitals, a style and never a value: streams stored before the typed copy of
// them type the printed capitals and declare the case unobserved (papers2/0454, papers/0144); no capitals are
// role_fields.
func TestRoleRecordAmsartDeclaresTheCase(t *testing.T) {
	for _, paper := range []string{"papers2-0454", "papers-0144"} {
		record := storeRecord(t, paper)
		if len(record.Fields) != 0 || record.Title != strings.ToUpper(record.Title) || !unobserved(record, "title: the class prints it in uppercase") {
			t.Errorf("%s: %q %v %v", paper, record.Title, record.Fields, record.Unobserved)
		}
	}
}

// papers5/1444 (amsart): one \author names three authors and its three \address lines open with their names' labels
// ("Y.Komori: Department of Mathematics, …"); the old reader gave every address to the last author. Each label binds its
// line, and the e-mail printed in it, to the author it names.
func TestRoleRecordAmsartBindsAddressesByTheirNameLabels(t *testing.T) {
	record := storeRecord(t, "papers5-1444")
	typed := typedFront(record)
	for index, label := range []string{"Y.Komori:", "K.Matsumoto:", "H.Tsumura:"} {
		name, affiliations, emails := typedAuthor(t, typed, index)
		if len(affiliations) != 1 || !strings.HasPrefix(affiliations[0], label) || len(emails) != 1 {
			t.Errorf("%s: %q %q", name, affiliations, emails)
		}
	}
}

// papers4/1054 (amsproc, amsart's profile): the class sets the title and the names as typed, which the lower-case
// letters they print show, so they are no capitals; each \author's address and e-mail are its own (the old reader typed
// none), and the web address on the e-mail's line is no address.
func TestRoleRecordAmsprocTypesItsAddresses(t *testing.T) {
	record := storeRecord(t, "papers4-1054")
	typed := typedFront(record)
	for index, want := range []string{"Universidad de Cantabria", "Southern Illinois University"} {
		name, affiliations, emails := typedAuthor(t, typed, index)
		if len(affiliations) != 1 || !strings.Contains(affiliations[0], want) || len(emails) != 1 {
			t.Errorf("%s: %q %q", name, affiliations, emails)
		}
	}
}

// papers/0027 (kernel): each numbered address prints over two lines, the first ending in a comma ("¹School of
// Mathematics and Statistics," then "Northwestern Polytechnical University, …"); the value keeps the comma, so it is
// text TeX set, and the marks give each author their own (the old reader gave every author all four).
func TestRoleRecordKeepsTheCommaOfAnAddressOverTwoLines(t *testing.T) {
	record := storeRecord(t, "papers-0027")
	typed := typedFront(record)
	name, affiliations, _ := typedAuthor(t, typed, 1)
	if !slices.Equal(affiliations, []string{"Department of Computer Science, Durham University, Durham DH1 3LE, UK"}) {
		t.Errorf("%s: %q", name, affiliations)
	}
}

func TestLabelledName(t *testing.T) {
	names := []nameMark{{name: "YASUSHI KOMORI"}, {name: "Kohji Matsumoto"}, {name: "Hirofumi Tsumura"}}
	for text, want := range map[string]int{
		"Y.Komori: Department of Mathematics":    0,
		"K. Matsumoto: Graduate School":          1,
		"Hirofumi Tsumura: Department":           2,
		"X. Tsumura: Department":                 -1,
		"Department of Mathematics: Analysis, …": -1,
		"Tokyo Metropolitan University":          -1,
	} {
		if got := labelledName(text, names); got != want {
			t.Errorf("%q: %d, want %d", text, got, want)
		}
	}
}

// papers5/1333 (kernel): the unmarked e-mail line prints under every author's affiliations; it is no affiliation, and an
// e-mail every author got binds to none: it is not typed, and is declared.
func TestRoleRecordKeepsAnUnmarkedEmailLineOutOfTheAffiliations(t *testing.T) {
	record := storeRecord(t, "papers5-1333")
	typed := typedFront(record)
	for index := range typed {
		name, affiliations, emails := typedAuthor(t, typed, index)
		if len(affiliations) == 0 || len(emails) != 0 ||
			slices.ContainsFunc(affiliations, func(value string) bool { return strings.Contains(value, "@") }) {
			t.Errorf("%s: %q %q", name, affiliations, emails)
		}
	}
	if !slices.Equal(record.UnboundEmails, []string{"bob81xxxxxxxxxxx@example.org"}) {
		t.Errorf("unbound %q", record.UnboundEmails)
	}
}

func TestEmailFragment(t *testing.T) {
	for text, want := range map[string]bool{
		"{deepzheng, changlongj":            true,
		"hang_xu, yantingbing}@hust.edu.cn": true,
		"ETH Zürich":                        false,
	} {
		if emailFragment(text) != want {
			t.Errorf("%q: %v", text, !want)
		}
	}
}

// An ampersand set as a formula between words ("University of Science $\&$ Technology", papers4/1038) is text, no
// mark, and the role's text items lack it, as they lack a formula's bar; a letter formula stays a mark.
func TestAmpersandFormulaIsASeparator(t *testing.T) {
	if !separatorFormula("&") || separatorFormula("a") {
		t.Error("separatorFormula")
	}
	if compositionKey("Science & Technology, Hisar") != compositionKey("Science Technology, Hisar") {
		t.Error("compositionKey keeps the ampersand")
	}
}

// A line that is only the word joining two addresses ("Jagellonian University, Cracow \\ and \\ Institute of Nuclear
// Physics, Cracow", papers4/0969) is no address; an address holding the word stays one.
func TestTypedAddressesDropAJoinLine(t *testing.T) {
	got := typedAddresses([]string{"Jagellonian University, Cracow", "and", " AND ", "&", "Institute of Nuclear Physics, Cracow",
		"Physics and Mechanics"})
	want := []string{"Jagellonian University, Cracow", "Institute of Nuclear Physics, Cracow", "Physics and Mechanics"}
	if !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
}

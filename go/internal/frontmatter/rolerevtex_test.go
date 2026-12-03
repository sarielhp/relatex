package frontmatter

import (
	"slices"
	"strings"
	"testing"
)

// Collector step 6, the revtex profile: fixtures of stored revtex papers (testdata/role-store-*.json).

// papers/0024, superscriptaddress: "V. Pangon,¹ S. Nagy,² J. Polonyi,¹ and K. Sailer²": the mark set after the comma
// belongs to the name before it, and the numbered affiliations go to the names their marks give.
func TestRoleRevtexMarksAfterTheComma(t *testing.T) {
	shadow := storeShadow(t, "papers-0024")
	wantNames(t, shadow, "V. Pangon", "S. Nagy", "J. Polonyi", "K. Sailer")
	if shadow.Title.Text != "Symmetry breaking and the functional RG scheme" {
		t.Errorf("title %q", shadow.Title.Text)
	}
	if want := []string{"V. Pangon", "S. Nagy", "J. Polonyi", "K. Sailer"}; !slices.Equal(names(shadow.Authors), want) {
		t.Fatalf("names %q, want %q", names(shadow.Authors), want)
	}
	strasbourg := []string{"Strasbourg University, CNRS-IPHC, BP28 67037 Strasbourg Cedex 2, France"}
	if !slices.Equal(shadow.Authors[0].Affiliations, strasbourg) || !slices.Equal(shadow.Authors[2].Affiliations, strasbourg) {
		t.Errorf("affiliations %q, %q", shadow.Authors[0].Affiliations, shadow.Authors[2].Affiliations)
	}
	if !slices.Equal(shadow.Authors[1].Marks, []string{"2"}) {
		t.Errorf("second author %+v", shadow.Authors[1])
	}
}

// papers/0021, grouped addresses: the \email notes of every group are set after the last group; each goes to the author
// whose symbol it repeats, and "Electronic address:" is no affiliation.
func TestRoleRevtexGivesTheNotesToTheirAuthors(t *testing.T) {
	shadow := storeShadow(t, "papers-0021")
	wantNames(t, shadow, "André Schella", "Stephan Herminghaus", "Matthias Schröter")
	if want := []string{"André Schella", "Stephan Herminghaus", "Matthias Schröter"}; !slices.Equal(names(shadow.Authors), want) {
		t.Fatalf("names %q, want %q", names(shadow.Authors), want)
	}
	if !slices.Equal(shadow.Authors[0].Emails, []string{"erin64xxxxx@example.org"}) ||
		!slices.Equal(shadow.Authors[2].Emails, []string{"frank65xxxxxx@example.org"}) {
		t.Errorf("e-mails %q, %q", shadow.Authors[0].Emails, shadow.Authors[2].Emails)
	}
	if !slices.Equal(shadow.Authors[2].Affiliations, []string{"Institute for Multiscale Simulation, Nägelsbachstrasse 49b, 91052 Erlangen, Germany"}) {
		t.Errorf("third author %+v", shadow.Authors[2])
	}
}

// papers2/0412: the corresponding author's note is typeset ahead of the names; it is no names line, and its label is
// no affiliation.
func TestRoleRevtexNoteBeforeTheNames(t *testing.T) {
	shadow := storeShadow(t, "papers2-0412")
	wantNames(t, shadow, "Seth T. Rittenhouse", "P. Giannakeas", "Nirav P. Mehta")
	if want := []string{"Seth T. Rittenhouse", "P. Giannakeas", "Nirav P. Mehta"}; !slices.Equal(names(shadow.Authors), want) {
		t.Fatalf("names %q, want %q", names(shadow.Authors), want)
	}
	first := shadow.Authors[0]
	if !slices.Equal(first.Emails, []string{"grace@example.org"}) || len(first.Affiliations) != 1 {
		t.Errorf("first author %+v", first)
	}
}

// papers3/0555, superscriptaddress: "Hyeonjun Yeo\orcidA{}" sets a TikZ icon whose node text "ID" is the picture's own
// (its items carry the link the drawing's pieces carry): no name, and no author of the role. The names stay the names.
func TestRoleRevtexOrcidIconIsNoName(t *testing.T) {
	shadow := storeShadow(t, "papers3-0555")
	if want := []string{"Hyeonjun Yeo", "Ha Eum Kim", "Kabgyun Jeong"}; !slices.Equal(names(shadow.Authors), want) {
		t.Fatalf("names %q, want %q", names(shadow.Authors), want)
	}
	if len(shadow.Authors[0].Affiliations) != 1 || len(shadow.Authors[2].Affiliations) != 2 {
		t.Errorf("affiliations %+v, %+v", shadow.Authors[0], shadow.Authors[2])
	}
}

// papers6/0811, AIP style: affiliations numbered "1)", the corresponding author's note "a)" with more text than the
// names line; the note is no names line and its labels are no affiliation.
func TestRoleRevtexAIPNote(t *testing.T) {
	shadow := storeShadow(t, "papers6-0811")
	wantNames(t, shadow, "F. Scazza", "G. Del Pace", "L. Pieri", "R. Concas", "W. J. Kwon", "G. Roati")
	if len(shadow.Authors) != 6 || shadow.Authors[0].Name != "F. Scazza" || shadow.Authors[5].Name != "G. Roati" {
		t.Fatalf("names %q", names(shadow.Authors))
	}
	first := shadow.Authors[0]
	if !slices.Equal(first.Emails, []string{"heidi67x@example.org"}) || len(first.Affiliations) != 2 {
		t.Errorf("first author %+v", first)
	}
	if !slices.Equal(shadow.Authors[2].Affiliations, []string{"Radioteknos, 50142 Firenze, Italy"}) {
		t.Errorf("third author %+v", shadow.Authors[2])
	}
}

// papers/0209: "Koji Kudo$^{1,2}$": the formula comes as three items, its text "1,2" is one mark, read once.
func TestRoleRevtexReadsAFormulaMarkOnce(t *testing.T) {
	shadow := storeShadow(t, "papers-0209")
	if len(shadow.Authors) != 3 || !slices.Equal(shadow.Authors[0].Marks, []string{"1", "2", "∗"}) ||
		!slices.Equal(shadow.Authors[1].Marks, []string{"1", "†"}) {
		t.Fatalf("authors %+v", shadow.Authors)
	}
	if len(shadow.Authors[0].Affiliations) != 2 || len(shadow.Authors[1].Affiliations) != 1 {
		t.Errorf("affiliations %q, %q", shadow.Authors[0].Affiliations, shadow.Authors[1].Affiliations)
	}
}

func TestSplitNamesTakesTheMarkAfterTheComma(t *testing.T) {
	line := "Ann Author," + markOpen + "1" + markComma + "2" + markClose + " Bob Writer," + markOpen + "2" + markClose +
		" and Carol Third" + markOpen + "1" + markClose
	got := splitNames(line)
	if len(got) != 3 || !slices.Equal(got[0].marks, []string{"1", "2"}) || !slices.Equal(got[1].marks, []string{"2"}) ||
		!slices.Equal(got[2].marks, []string{"1"}) {
		t.Fatalf("names %+v", got)
	}
}

func TestExtractEmailsTakesTheRevtexLabels(t *testing.T) {
	for _, line := range []string{"Electronic address: ann@x.org", "Corresponding author: ann@x.org",
		"Author to whom correspondence should be addressed. Electronic mail: ann@x.org"} {
		if rest, emails := extractEmails(line); rest != "" || !slices.Equal(emails, []string{"ann@x.org"}) {
			t.Errorf("%q: rest %q, e-mails %q", line, rest, emails)
		}
	}
	if rest, _ := extractEmails("Department of Electronic Engineering"); rest != "Department of Electronic Engineering" {
		t.Errorf("rest %q", rest)
	}
}

// papers6/1495: "G. C. Levine*, B. A. Friedman† and M. J. Bantegui*" over "*Department of Physics and Astronomy, Hofstra
// University, … and †Department of Physics, Sam Houston State University, …", the star set at the text size: it labels
// the Hofstra address as the raised dagger labels the other, and Friedman has only his.
func TestRoleRecordRevtexReadsANoteSymbolAtTheTextSize(t *testing.T) {
	record := storeRecord(t, "papers6-1495")
	typed := typedFront(record)
	for index, want := range []string{"Hofstra", "Sam Houston", "Hofstra"} {
		name, affiliations, _ := typedAuthor(t, typed, index)
		if len(affiliations) != 1 || !strings.Contains(affiliations[0], want) {
			t.Errorf("%s: %q, want %s", name, affiliations, want)
		}
	}
}

// papers/0226: Proment's \email note ("∗ davideproment[at]gmail.com; http://…") prints in his group above his
// \affiliation: a note's contacts, no address, and no line his address goes on from.
func TestRoleRecordRevtexKeepsANoteOfContactsApart(t *testing.T) {
	record := storeRecord(t, "papers-0226")
	typed := typedFront(record)
	name, affiliations, _ := typedAuthor(t, typed, 2)
	if len(affiliations) != 1 || !strings.HasPrefix(affiliations[0], "School of Mathematics, University of East Anglia") {
		t.Errorf("%s: %q", name, affiliations)
	}
}

// revtex4-2 sets \altaffiliation and \thanks/\email notes of earlier authors inside the last author's group:
// each note moves to the author carrying its note symbol, and an unmatched note text stays Unclaimed.
func TestBindAuthorsCrossGroupForeignNotes(t *testing.T) {
	mark := func(text string) string { return markOpen + text + markClose }
	first, firstNotes := bindAuthors([]string{"Alice Smith" + mark("∗"), "Example University"}, nil)
	second, secondNotes := bindAuthors([]string{
		"Bob Jones" + mark("†"),
		mark("∗") + "alice@example.org; Supported by a grant.",
		mark("∗") + "Also at Other Institute.",
		mark("‡") + "Unmatched note.",
		"Other Lab",
	}, nil)
	authors := slices.Concat(first, second)
	bindForeignNotes(authors, []foreignNotes{
		{notes: firstNotes, from: 0, to: len(first)},
		{notes: secondNotes, from: len(first), to: len(authors)},
	})
	if !slices.Equal(authors[0].Emails, []string{"alice@example.org"}) {
		t.Errorf("Alice emails %q", authors[0].Emails)
	}
	wantAlice := []string{"Example University", "Also at Other Institute.", "Supported by a grant."}
	if !slices.Equal(authors[0].Affiliations, wantAlice) {
		t.Errorf("Alice affiliations %q, want %q", authors[0].Affiliations, wantAlice)
	}
	wantBob := []string{"Other Lab"}
	if len(authors[1].Emails) != 0 || !slices.Equal(authors[1].Affiliations, wantBob) ||
		!slices.Equal(authors[1].Unclaimed, []string{"Unmatched note."}) {
		t.Errorf("Bob %+v, want affiliations %q and unclaimed [\"Unmatched note.\"]", authors[1], wantBob)
	}
}

// papers6/1382 (emulateapj/revtex): a * footnote on the title (\altaffilmark{*} / \altaffiltext{*}{...})
// has no owner among the authors (owners == 0); it must stay Unclaimed (declared by printed text) and
// never be attached to every author as an affiliation.
func TestBindAuthorsUnmatchedTitleStarNote(t *testing.T) {
	mark := func(text string) string { return markOpen + text + markClose }
	authors, notes := bindAuthors([]string{
		"Alice Smith" + mark("1") + ", Bob Jones" + mark("2"),
		mark("*") + "Based on observations obtained at the W. M. Keck Observatory.",
		mark("1") + "Yale University",
		mark("2") + "Harvard-Smithsonian",
	}, nil)
	bindForeignNotes(authors, []foreignNotes{{notes: notes, from: 0, to: len(authors)}})
	if !slices.Equal(authors[0].Affiliations, []string{"Yale University"}) ||
		!slices.Equal(authors[1].Affiliations, []string{"Harvard-Smithsonian"}) {
		t.Fatalf("unexpected affiliations: %+v", authors)
	}
	wantUnclaimed := []string{"Based on observations obtained at the W. M. Keck Observatory."}
	if !slices.Equal(authors[0].Unclaimed, wantUnclaimed) || len(authors[1].Unclaimed) != 0 {
		t.Fatalf("unexpected unclaimed: %+v", authors)
	}
	front := RoleFront{
		Profile: "revtex",
		Title:   RoleText{Text: "A Paper Title"},
		Authors: authors,
		printed: map[string][]string{
			"title":   {"APaperTitle"},
			"authors": {"AliceSmithBobJonesBasedonobservationsobtainedattheW.M.KeckObservatory.YaleUniversityHarvard-Smithsonian"},
		},
		upper: map[string]bool{},
		roles: map[string]roleState{},
	}
	record := front.Record()
	joined := strings.Join(record.Unobserved, "\n")
	if !strings.Contains(joined, "; printed text «Based on observations obtained at the W. M. Keck Observatory.»") {
		t.Errorf("expected unclaimed declaration in unobserved, got %q", record.Unobserved)
	}
}

package frontmatter

import (
	"slices"
	"testing"
)

// The fixtures are the role facts and flow candidates of the runs of stored papers (testdata/role-store-*.json), with
// the font sizes of the stream (the front matter the retired source reader typed is kept in them, read by no test): the
// author blocks as the pages print them.

func storeShadow(t *testing.T, paper string) RoleFront {
	t.Helper()
	records, _ := roleFixture(t, "role-store-"+paper+".json")
	shadow, ok := RoleShadow(records)
	if !ok {
		t.Fatalf("%s: no profile", paper)
	}
	return shadow
}

// wantNames checks the printed names, in order.
func wantNames(t *testing.T, shadow RoleFront, want ...string) {
	t.Helper()
	if got := names(shadow.Authors); !slices.Equal(got, want) {
		t.Errorf("names %q, want %q", got, want)
	}
}

func names(authors []RoleAuthor) []string {
	var list []string
	for _, author := range authors {
		list = append(list, author.Name)
	}
	return list
}

// papers/0018: one \author argument prints "E.D. Kosov and V.N. Temlyakov": two names, split at " and ".
func TestRoleAuthorsSplitAtAnd(t *testing.T) {
	shadow := storeShadow(t, "papers-0018")
	if want := []string{"E.D. Kosov", "V.N. Temlyakov"}; !slices.Equal(names(shadow.Authors), want) {
		t.Errorf("names %q, want %q", names(shadow.Authors), want)
	}
}

// papers/0139 (article, \documentstyle): "Departamento de F\'{\i}sica" sets the dotless ı of the í in a box of its own,
// which the collector captures as an owner of the authors role: it is no line, and the names stay the names.
func TestAnAccentsBaseBoxIsNoLine(t *testing.T) {
	shadow := storeShadow(t, "papers-0139")
	wantNames(t, shadow, "A. Pe\u0301rez-Lorenzana", "D. E. Jaramillo", "William A. Ponce", "Arnulfo Zepeda")
	records, _ := roleFixture(t, "role-store-papers-0139.json")
	data := DecodeStreamData(records)
	_, facts := roleFactsTyped(data.RoleFacts)
	owners, sizes := flowItemsTyped(data.Flows), printingOfTyped(data)
	for _, span := range factSpans(facts["authors"], owners, sizes, true) {
		if compact(span.text) == "ı" {
			t.Errorf("the box of ı is a line: %+v", span)
		}
	}
	// A one-letter box no other line prints under an accent stays.
	lone := roleSpan{owner: 1, text: "x"}
	if accentBase(lone, []roleSpan{lone, {owner: 2, text: "Física"}}, printing{boxes: map[int64]bool{1: true}}) {
		t.Error("x is no accent's base here")
	}
}

// papers/0059: "Wei Zhang1, Qizhai Li1, and Peng Ding*2" with the affiliations "1State Key ..." and "2Department ..." under
// them: the raised digits are marks (their size), not name text; they link names and affiliations, and the e-mail in the
// note the star repeats is Peng Ding's.
func TestRoleAuthorsMarksLinkNamesAndAffiliations(t *testing.T) {
	shadow := storeShadow(t, "papers-0059")
	if want := []string{"Wei Zhang", "Qizhai Li", "Peng Ding"}; !slices.Equal(names(shadow.Authors), want) {
		t.Fatalf("names %q, want %q", names(shadow.Authors), want)
	}
	first, last := shadow.Authors[0], shadow.Authors[2]
	if !slices.Equal(first.Marks, []string{"1"}) || !slices.Equal(last.Marks, []string{"∗", "2"}) {
		t.Errorf("marks %q and %q", first.Marks, last.Marks)
	}
	if len(first.Affiliations) != 1 || first.Affiliations[0][:9] != "State Key" || !slices.Equal(first.Affiliations, shadow.Authors[1].Affiliations) {
		t.Errorf("first affiliations %q", first.Affiliations)
	}
	if len(last.Affiliations) != 1 || last.Affiliations[0][:13] != "Department of" || !slices.Equal(last.Emails, []string{"judy39xxxxxx@example.org"}) {
		t.Errorf("last author %+v", last)
	}
}

// papers/0042 (amsart): "LONG JIN, AN ZHANG AND HONG ZHANG" is one author argument printed in capitals; it splits at ", "
// and "AND", and keeps the printed style.
func TestRoleAuthorsSplitCapitalsAndKeepTheStyle(t *testing.T) {
	shadow := storeShadow(t, "papers-0042")
	if want := []string{"LONG JIN", "AN ZHANG", "HONG ZHANG"}; !slices.Equal(names(shadow.Authors), want) || shadow.NamesStyle != "uppercase" {
		t.Errorf("names %q style %q", names(shadow.Authors), shadow.NamesStyle)
	}
}

// papers/0144 (amsart): the brace-grouped e-mail printed inside the line of names is an e-mail, by its form.
func TestRoleAuthorsTakeAnEmailOutOfTheNameLine(t *testing.T) {
	shadow := storeShadow(t, "papers-0144")
	if want := []string{"MARCUS SELLERS", "IAN ROSS", "MARTIN KELLY"}; !slices.Equal(names(shadow.Authors), want) {
		t.Errorf("names %q", names(shadow.Authors))
	}
	if !slices.Equal(shadow.Authors[0].Emails, []string{"{msellers, narot, mkellyyy}@microsoft.com"}) || len(shadow.Authors[0].Affiliations) != 0 {
		t.Errorf("author %+v", shadow.Authors[0])
	}
}

// papers3/0697: a star after the name, repeated at the foot of the page before "E-mail: ...": the note's e-mail is the
// author's, and the box of the mark alone is not a line of the block.
func TestRoleAuthorsBindANoteEmailByItsMark(t *testing.T) {
	shadow := storeShadow(t, "papers3-0697")
	if len(shadow.Authors) != 1 || shadow.Authors[0].Name != "I. V. Romanovski" {
		t.Fatalf("authors %+v", shadow.Authors)
	}
	author := shadow.Authors[0]
	if !slices.Equal(author.Affiliations, []string{"Belarusian State University"}) || !slices.Equal(author.Emails, []string{"alice@example.org"}) {
		t.Errorf("author %+v", author)
	}
}

func TestSplitNamesKeepsSuffixesAndDropsConjunctions(t *testing.T) {
	got := splitNames("Ann Author, Jr., Bob Writer " + markOpen + "1" + markComma + "2" + markClose + ", and Carol Third & Dan Fourth")
	want := []nameMark{{"Ann Author, Jr.", nil}, {"Bob Writer", []string{"1", "2"}}, {"Carol Third", nil}, {"Dan Fourth", nil}}
	if len(got) != len(want) {
		t.Fatalf("names %+v", got)
	}
	for index := range want {
		if got[index].name != want[index].name || !slices.Equal(got[index].marks, want[index].marks) {
			t.Errorf("name %d is %+v, want %+v", index, got[index], want[index])
		}
	}
}

func TestExtractEmailsTakesTheFormAndTheLabel(t *testing.T) {
	rest, emails := extractEmails("Carnegie Mellon University e-mail: {a,b}@andrew.cmu.edu; c@b.org")
	if rest != "Carnegie Mellon University" || !slices.Equal(emails, []string{"{a,b}@andrew.cmu.edu", "c@b.org"}) {
		t.Errorf("rest %q emails %q", rest, emails)
	}
}

// papers4/0971 (KM3NeT): the addresses are labelled a, …, z, aa, ab; a name's mark "aa" is one label, so the author marked "a"
// gets no "aa" address. Where no address is labelled by a run of letters, a run in a mark ("ab") is two labels.
func TestAMarkOfTwoLettersIsOneLabelWhereAddressesAreLabelledByRuns(t *testing.T) {
	mark := func(text string) string { return markOpen + text + markClose }
	authors, _ := bindAuthors([]string{"Ann Author" + mark("a") + ", Bob Writer" + mark("aa"), mark("a") + "Lab One", mark("aa") + "Lab Double"}, nil)
	if len(authors) != 2 || !slices.Equal(authors[0].Affiliations, []string{"Lab One"}) || !slices.Equal(authors[1].Affiliations, []string{"Lab Double"}) {
		t.Errorf("authors %+v", authors)
	}
	authors, _ = bindAuthors([]string{"Ann Author" + mark("a") + ", Bob Writer" + mark("ab"), mark("a") + "Lab One", mark("b") + "Lab Two"}, nil)
	if len(authors) != 2 || !slices.Equal(authors[0].Affiliations, []string{"Lab One"}) || !slices.Equal(authors[1].Affiliations, []string{"Lab One", "Lab Two"}) {
		t.Errorf("authors %+v", authors)
	}
}

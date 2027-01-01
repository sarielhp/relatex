package frontmatter

import (
	"slices"
	"testing"

	"github.com/sarielhp/relatex/internal/frontpage"
)

// The fixtures (testdata/note-store-*.json) are the role facts, the note records and the footnote flows of local
// conversions of stored papers, with the front matter typed before the e-mails of the title notes were.

func noteEmailsOf(t *testing.T, paper string) (FrontInput, bool, []string) {
	t.Helper()
	data, front := noteEmailFixture(t, paper)
	added, unbound := NoteEmailsTyped(data, &front)
	return front, added, unbound
}

func noteEmailFixture(t *testing.T, paper string) (StreamData, FrontInput) {
	t.Helper()
	records, raw := roleFixture(t, "note-store-"+paper+".json")
	authors, err := frontpage.DecodeAuthors(raw["authors"])
	if err != nil {
		t.Fatal(err)
	}
	title, _ := raw["title"].(string)
	front := FrontInput{Title: title, Authors: authors}
	if fields, ok := raw[frontpage.RoleFieldsKey].(map[string]any); ok {
		for _, item := range fields["fields"].([]any) {
			front.RoleFields = append(front.RoleFields, item.(string))
		}
	}
	return DecodeStreamData(records), front
}

func emailsOf(front FrontInput) map[string][]string {
	emails := map[string][]string{}
	for _, author := range front.Authors {
		if len(author.Emails) > 0 {
			emails[author.Name] = append(emails[author.Name], author.Emails...)
		}
	}
	return emails
}

// papers3/0613 (mnras): "Ladislav Šubr1⋆" and the note "⋆ E-mail: subr@…" that mnras sets after the keywords, outside
// every role: TeX's note records link the star of the author block to that note.
func TestNoteEmailsFollowTheNoteRecordsOutsideTheRoles(t *testing.T) {
	front, added, unbound := noteEmailsOf(t, "papers3-0613")
	got := emailsOf(front)
	if !added || len(unbound) > 0 || !slices.Equal(got["Ladislav Šubr"], []string{"carol2xxxxxxxxxxx@example.org"}) || len(got) != 1 {
		t.Errorf("added %v, unbound %q, e-mails %q", added, unbound, got)
	}
}

// papers2/0349 (mnras): "E-mail: dave3xxxxxxxxx@example.org (WJP)": initials name no typed author, so the star the
// note opens with binds the e-mail to the one name that carries it.
func TestNoteEmailsInitialsLeaveTheBindingToTheMark(t *testing.T) {
	front, added, _ := noteEmailsOf(t, "papers2-0349")
	got := emailsOf(front)
	if !added || !slices.Equal(got["William J. Potter"], []string{"dave3xxxxxxxxx@example.org"}) || len(got) != 1 {
		t.Errorf("added %v, e-mails %q", added, got)
	}
}

// papers2/0389 (elsarticle): "Email addresses: erin4xx@example.org (Yunlong Zhu), …": each e-mail goes to the author
// its parentheses name, though only Zuling Chang carries the star of the note above.
func TestNoteEmailsGoToTheAuthorNamedAfterThem(t *testing.T) {
	front, added, unbound := noteEmailsOf(t, "papers2-0389")
	got := emailsOf(front)
	want := map[string]string{"Yunlong Zhu": "erin4xx@example.org", "Zuling Chang": "frank5xxxxx@example.org",
		"Martianus Frederic Ezerman": "grace6xxxx@example.org", "Qiang Wang": "heidi7xxx@example.org"}
	for name, email := range want {
		if !slices.Equal(got[name], []string{email}) {
			t.Errorf("%s: e-mails %q, want %q", name, got[name], email)
		}
	}
	if !added || len(unbound) > 0 {
		t.Errorf("added %v, unbound %q", added, unbound)
	}
}

// papers2/0447 (elsarticle): "Email addresses: ivan8xxxxxxx@example.org, judy9xxxxxxxx@example.org (Md Zahim Hassan),
// …": an \ead of two addresses prints both before the one name; the name binds the whole comma list.
func TestNoteEmailsGoToTheAuthorNamedAfterTheirList(t *testing.T) {
	front, added, unbound := noteEmailsOf(t, "papers2-0447")
	got := emailsOf(front)
	want := map[string][]string{"Md Zahim Hassan": {"ivan8xxxxxxx@example.org", "judy9xxxxxxxx@example.org"},
		"Md. Osama": {"alice10xxx@example.org", "bob11xxxxx@example.org"}, "Muhammad Ashad Kabir": {"carol@example.org"},
		"Md. Saiful Islam": {"dave13xxxx@example.org"}, "Zannatul Naim": {"erin14xxx@example.org"}}
	for name, emails := range want {
		if !slices.Equal(got[name], emails) {
			t.Errorf("%s: e-mails %q, want %q", name, got[name], emails)
		}
	}
	if !added || len(unbound) > 0 {
		t.Errorf("added %v, unbound %q", added, unbound)
	}
}

// Only a comma list is one name's: "a@x.org and b@y.org (Ann Bee)" names the second e-mail, and the first, which no
// name or mark binds, is nobody's.
func TestNamedEmailListIsJoinedByCommasOnly(t *testing.T) {
	binder := noteBinder{authors: []FrontAuthor{{Name: "Ann Bee"}, {Name: "Cy Dee"}}}
	bound := binder.bind(titleNote{text: "Email addresses: a@x.org and b@y.org (Ann Bee)"}, nil)
	want := []boundEmail{{email: "a@x.org", author: -1}, {email: "b@y.org", author: 0}}
	if !slices.Equal(bound, want) {
		t.Errorf("bound %+v, want %+v", bound, want)
	}
	bound = binder.bind(titleNote{text: "Email addresses: a@x.org, b@y.org (Ann Bee), c@b.org (Cy Dee)"}, nil)
	want = []boundEmail{{email: "a@x.org", author: 0}, {email: "b@y.org", author: 0}, {email: "c@b.org", author: 1}}
	if !slices.Equal(bound, want) {
		t.Errorf("bound %+v, want %+v", bound, want)
	}
}

// papers5/1416: each name precedes the address it owns, so the order of the authors binds nothing.
func TestNameBeforeEmailBindsToThatAuthor(t *testing.T) {
	binder := noteBinder{authors: []FrontAuthor{{Name: "Talal Rahwan"}, {Name: "Shuyue Hu"}}}
	bound := binder.bind(titleNote{text: "Corresponding authors: Shuyue Hu (sh@x.org), Talal Rahwan (tr@y.org)"}, nil)
	want := []boundEmail{{email: "sh@x.org", author: 1}, {email: "tr@y.org", author: 0}}
	if !slices.Equal(bound, want) {
		t.Errorf("bound %+v, want %+v", bound, want)
	}
}

// papers/0072: "Koyo Hayashi∗ \quad\quad Hiroshi Hirai†": two names apart only by space; the raised mark ends the first.
func TestSplitNamesAtAMarkBeforeTheNextName(t *testing.T) {
	line := "Koyo Hayashi" + markOpen + "∗" + markClose + " Hiroshi Hirai" + markOpen + "†" + markClose
	names := splitNames(line)
	if len(names) != 2 || names[0].name != "Koyo Hayashi" || names[1].name != "Hiroshi Hirai" ||
		!slices.Equal(names[0].marks, []string{"∗"}) || !slices.Equal(names[1].marks, []string{"†"}) {
		t.Errorf("names %+v", names)
	}
	if names := splitNames("Ann Lee" + markOpen + "1" + markClose + " and Bo Chen" + markOpen + "2" + markClose); len(names) != 2 {
		t.Errorf("names %+v", names)
	}
	// An unmarked text after the mark may be the name's address on its line: no cut.
	if names := splitNames("Ann Lee" + markOpen + "1" + markClose + " University of Oslo"); len(names) != 1 {
		t.Errorf("names %+v", names)
	}
}

// papers6/0244 (jcappub): \maketitle prints "E-mail: springrain@…, rx76@…, yyh1024@…, msaridak@…, yifucai@…", five
// e-mails for five names: each name takes the e-mail of its place.
func TestEmailLineBindsByOrderWhenTheCountsAgree(t *testing.T) {
	front, added, unbound := noteEmailsOf(t, "papers6-0244")
	got := emailsOf(front)
	if !added || len(unbound) > 0 || !slices.Equal(got["Chunyu Li"], []string{"grace16xxxxxxxx@example.org"}) ||
		!slices.Equal(got["Yi-Fu Cai"], []string{"heidi17@example.org"}) || len(got) != 5 {
		t.Errorf("added %v, unbound %q, e-mails %q", added, unbound, got)
	}
}

// papers2/0351 (aastex631): a markless note "Corresponding author: Ayush Pandhi", then the markless note of the e-mail.
func TestMarklessEmailNoteGoesToTheCorrespondingAuthor(t *testing.T) {
	front, added, _ := noteEmailsOf(t, "papers2-0351")
	got := emailsOf(front)
	if !added || !slices.Equal(got["Ayush Pandhi"], []string{"ivan18xxxxxxxxxxxx@example.org"}) || len(got) != 1 {
		t.Errorf("added %v, e-mails %q", added, got)
	}
}

// papers5/1207 (IEEEtran): "∗{judy, alic, caro}@example.org †{bob21xxxxxxxx}@example.org" under the names
// Zhang∗, Parikh∗, Zhang†, Prasanna∗: each list goes, in order, to the names of its entry.
func TestBraceListsBindByOrderWithinTheirEntry(t *testing.T) {
	front, added, unbound := noteEmailsOf(t, "papers5-1207")
	got := emailsOf(front)
	want := map[string]string{"Zuoning Zhang": "judy@example.org", "Dhruv Parikh": "alic@example.org",
		"Youning Zhang": "bob21xxxxxxxx@example.org", "Viktor Prasanna": "caro@example.org"}
	for name, email := range want {
		if !slices.Equal(got[name], []string{email}) {
			t.Errorf("%s: e-mails %q, want %q", name, got[name], email)
		}
	}
	if !added || len(unbound) > 0 {
		t.Errorf("added %v, unbound %q", added, unbound)
	}
}

// papers6/0571 (llncs): "{dave23xxxx,erin2}@example.org" for eleven names: no order binds two e-mails to eleven
// authors, so neither is typed and both are declared.
func TestBraceListOfAnotherCountIsDeclared(t *testing.T) {
	front, added, unbound := noteEmailsOf(t, "papers6-0571")
	if added || len(emailsOf(front)) > 0 || !slices.Equal(unbound, []string{"dave23xxxx@example.org", "erin2@example.org"}) {
		t.Errorf("added %v, unbound %q, e-mails %q", added, unbound, emailsOf(front))
	}
}

// papers/0072: "Koyo Hayashi∗ Hiroshi Hirai†" with the notes "∗Department of Information and System Engineering, Chuo
// University, Tokyo 112-8551, Japan. hayashi@…" and "†Corresponding author, Department of Mathematical Informatics, …
// hirai@…": each note gives its author's e-mail.
func TestAnAuthorsNoteGivesItsEmail(t *testing.T) {
	front, added, unbound := noteEmailsOf(t, "papers-0072")
	got := emailsOf(front)
	if !added || len(unbound) > 0 || !slices.Equal(got["Koyo Hayashi"], []string{"frank25xxxxx@example.org"}) ||
		!slices.Equal(got["Hiroshi Hirai"], []string{"grace26xxxxxxx@example.org"}) {
		t.Fatalf("added %v, unbound %q, e-mails %q", added, unbound, got)
	}
}

// papers/0072: the rest of each author's note is that author's address.
func TestAnAuthorsNoteGivesItsAddress(t *testing.T) {
	front, _, _ := noteEmailsOf(t, "papers-0072")
	want := []string{"Department of Information and System Engineering, Chuo University, Tokyo 112-8551, Japan",
		"Department of Mathematical Informatics, Graduate School of Information Science and Technology, The University of Maths, " +
			"Tokyo, 113-8656, Japan"}
	for index, value := range front.Authors {
		if affiliations := value.Affiliations; len(affiliations) != 1 || affiliations[0] != want[index] {
			t.Errorf("author %d affiliations %q, want %q", index+1, affiliations, want[index])
		}
	}
}

// papers6/0759 (kernel): Paweł Polak carries ∗, whose note prints "Corresponding author at Department of Applied
// Mathematics and Statistics at Stony Brook University, United States. E-mail address: …" while his typed address prints
// "…, Stony Brook University, …": the note's address is typed as printed beside his two, and no other author gets it.
func TestASymbolNoteTypesItsAddressAsPrinted(t *testing.T) {
	front, _, _ := noteEmailsOf(t, "papers6-0759")
	note := "Department of Applied Mathematics and Statistics at Stony Brook University, United States"
	for _, author := range front.Authors {

		affiliations := author.Affiliations
		has := slices.Contains(affiliations, note)
		if want := author.Name == "Paweł Polak"; has != want || want && len(affiliations) != 3 {
			t.Errorf("%s: affiliations %q", author.Name, affiliations)
		}
	}
}

// A note bound by its symbol that introduces no address ("Equal contribution", "Corresponding author.") types none
// beside the author's typed address; a note whose address is a typed one already adds nothing.
func TestASymbolNoteWithoutAnAddressTypesNone(t *testing.T) {
	for _, text := range []string{"∗Equal contribution. ann@x.org", "∗Corresponding author. E-mail: ann@x.org",
		"∗Corresponding author at Lab, Town. ann@x.org"} {
		authors := []FrontAuthor{{Name: "Ann Lee", Affiliations: []string{"Lab, Town"}, Emails: []string{"ann@x.org"}}}
		shadow := RoleFront{Authors: []RoleAuthor{{Name: "Ann Lee", Marks: []string{"∗"}}}}
		typing := emailTyping{authors: authors, shadow: shadow, binder: noteBinder{authors: authors, shadow: shadow}}
		typing.noteAddressBeside(titleNote{label: "∗", text: text, linked: true})
		if affiliations := authors[0].Affiliations; len(affiliations) != 1 || typing.added {
			t.Errorf("%q: affiliations %q", text, affiliations)
		}
	}
}

// Two names carry one note's star and the note prints three e-mails: no order binds them, so none is typed and each
// is declared.
func TestNoteEmailsDeclareWhatNoPrintedEvidenceBinds(t *testing.T) {
	binder := noteBinder{
		authors: []FrontAuthor{{Name: "Ann Lee"}, {Name: "Bo Chen"}},
		shadow:  RoleFront{Authors: []RoleAuthor{{Name: "Ann Lee", Marks: []string{"∗"}}, {Name: "Bo Chen", Marks: []string{"∗"}}}},
	}
	bound := binder.bind(titleNote{label: "∗", linked: true, text: "E-mails: a@x.org, b@x.org, c@x.org"}, nil)
	if len(bound) != 3 || slices.ContainsFunc(bound, func(b boundEmail) bool { return b.author >= 0 }) {
		t.Errorf("bound %+v", bound)
	}
	bound = binder.bind(titleNote{label: "∗", linked: true, text: "E-mails: a@x.org, b@x.org"}, nil)
	if len(bound) != 2 || bound[0].author != 0 || bound[1].author != 1 {
		t.Errorf("by order %+v", bound)
	}
}

// papers6/1049: "Sarah Sachs¹ … Mathias Staudigl⁴", each number the mark of a \thanks note TeX linked to the name
// ("¹Bocconi University, heidi27xxxx@example.org"): the number labels the note, and its address is that author's.
func TestANumberedTitleNoteGivesItsAddress(t *testing.T) {
	front, added, _ := noteEmailsOf(t, "papers6-1049")
	want := []string{"Bocconi University", "Univ. Paris-Saclay, CNRS, CentraleSupélec", "University of Amsterdam", "Universität Mannheim"}
	if !added {
		t.Fatal("nothing added")
	}
	for index, value := range front.Authors {
		if affiliations := value.Affiliations; len(affiliations) != 1 || affiliations[0] != want[index] {
			t.Errorf("author %d affiliations %q, want %q", index+1, affiliations, want[index])
		}
	}
}

// papers3/0829 (IEEEtran): four names carry ∗ and four carry +, and each symbol's note prints an address and a brace
// list of e-mails ("∗Institute of Technology Management, University St. Gallen, Switzerland {alice, …}@example.org"):
// the address is each carrier's.
func TestASymbolsNoteGivesItsAddressToItsCarriers(t *testing.T) {
	front, _, _ := noteEmailsOf(t, "papers3-0829")
	for index, author := range front.Authors {
		want := "Department of Management, Technology and Economics, ETH Zurich, Switzerland"
		if slices.Contains([]int{0, 2, 4, 7}, index) {
			want = "Institute of Technology Management, University St. Gallen, Switzerland"
		}
		if affiliations := author.Affiliations; len(affiliations) != 1 || affiliations[0] != want {
			t.Errorf("%s: %q, want %q", author.Name, affiliations, want)
		}
	}
}

// A note's address ends at its e-mail or a contact number's label (papers/0182: "Corresponding author. Division of
// Information System Design, …, Japan. Email: zzchen@… Phone: …").
func TestNoteAddressText(t *testing.T) {
	for text, want := range map[string]string{
		"Corresponding author. Division of Information System Design, Tokyo Denki University, Japan. Email: ivan28xxxxxx@example.org. Phone: +81-49-296-5249.": "Division of Information System Design, Tokyo Denki University, Japan",
		"Department of Mathematics, Chuo University, Tokyo, Japan. frank25xxxxx@example.org":                                                                   "Department of Mathematics, Chuo University, Tokyo, Japan",
		"at Department of Physics, Kyoto University. Tel: +81 75 753 3700":                                                                                     "Department of Physics, Kyoto University",
		"Institute of Mathematics, Praha, Czech Republic. The work of E.F. was supported by Grant 21-02411S. judy29xx@example.org":                             "Institute of Mathematics, Praha, Czech Republic",
		"Partially supported by a Fellowship. a@b.org":                                                                                                         "",
		// papers2/0425: the bracket opening the e-mail is no address, nor the label left before it.
		"Corresponding author(bob1@example.org).":            "",
		"Institute of Software, Beijing (bob1@example.org).": "Institute of Software, Beijing",
		// A \thanks sentence that opens "Correspondence to ..." or names the corresponding author in its middle
		// is typed whole as printed: neither its opening words nor "corresponding author" are a label to strip
		// (20261210-thanks-correspondence-label).
		"Correspondence to the first author, who can be reached at the address hu-ming@example.org for all questions.": "Correspondence to the first author, who can be reached at the address",
		"Please write to the corresponding author of this short note at ann.lee@example.org for all questions.":        "Please write to the corresponding author of this short note at",
	} {
		if got := noteAddressText(text); got != want {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
}

// A contact label is dropped only where the text opens with it as a label: separated by its punctuation, standing
// alone, or introducing an address with "at" (kept for the caller). Mid-sentence words are never cut, and a note
// symbol printed before the label stays (papers/0060).
func TestWithoutLeadingContactLabel(t *testing.T) {
	for text, want := range map[string]string{
		"Corresponding author. Division of X, Japan":                                    "Division of X, Japan",
		"Corresponding author, Department of X":                                         "Department of X",
		"Corresponding author: ann@x.org":                                               "ann@x.org",
		"Corresponding author at Department of X":                                       "at Department of X",
		"Author to whom correspondence should be addressed. Electronic mail: ann@x.org": "Electronic mail: ann@x.org",
		"*Correspondence address: judy4@x.org":                                          "* judy4@x.org",
		"Correspondence to the first author, who can be reached":                        "Correspondence to the first author, who can be reached",
		"Please write to the corresponding author of this short note at":                "Please write to the corresponding author of this short note at",
		"Department of Correspondence, University of X":                                 "Department of Correspondence, University of X",
	} {
		if got := squeeze(withoutLeadingContactLabel(text)); got != want {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
	// In extractEmails a leading label alone before the addresses leaves only the symbol that labelled the line.
	if rest, emails := extractEmails("*Correspondence address: judy4@x.org"); rest != "*" || len(emails) != 1 {
		t.Errorf("extractEmails: %q %q, want \"*\" and the one e-mail", rest, emails)
	}
	if rest, _ := extractEmails("Please write to the corresponding author at ann@x.org"); rest != "Please write to the corresponding author at" {
		t.Errorf("extractEmails mid-sentence: %q", rest)
	}
}

// The & of a company's name has no blank beside it; the one between two authors has, or stands behind the mark of the first.
func TestAnAmpersandWithinAName(t *testing.T) {
	for line, want := range map[string]int{"AT&T Research": 1, "Ann Lee & Bo Chen": 2, "Ann Lee" + markOpen + "1" + markClose + "&Bo Chen": 2} {
		if names := splitNames(line); len(names) != want {
			t.Errorf("%q: %d names %v, want %d", line, len(names), names, want)
		}
	}
}

package frontmatter

import (
	"slices"
	"testing"
)

// Groups 2, 3, 5 and 6 begin behind an e-mail: more of the first author's, a second author, and a telephone number.
func TestWhatStandsBehindAnEmail(t *testing.T) {
	span := func(inst int64, text string) roleSpan { return roleSpan{inst: inst, text: text, call: inst} }
	spans := map[string][]roleSpan{
		"authors": {span(1, "Ann Author"), span(3, "Bob Writer"), span(4, "Cid Third"), span(5, "Tel. 555 1234")},
		"address": {span(1, "School of Computing"), span(3, "Two University")},
		"email":   {span(1, "ann@x.org"), span(2, "ann@b.org"), span(3, "bob@y.org"), span(4, "cid@b.com"), span(6, "cid@b.org")},
	}
	recorded := spans["authors"]
	authors := roleAuthors(spans, true, RoleFact{Tap: switchedTap, Behind: []int64{2, 3, 5, 6}})
	var names []string
	for _, author := range authors {
		names = append(names, author.Name)
	}
	if want := []string{"Ann Author", "Bob Writer", "Cid Third"}; !slices.Equal(names, want) {
		t.Fatalf("authors %q, want %q", names, want)
	}
	if want := []string{"ann@x.org", "ann@b.org"}; !slices.Equal(authors[0].Emails, want) {
		t.Errorf("e-mails %q, want %q", authors[0].Emails, want)
	}
	if want := []string{"Tel. 555 1234"}; !slices.Equal(authors[2].Unclaimed, want) {
		t.Errorf("nobody's: %q, want %q", authors[2].Unclaimed, want)
	}
	if recorded[3].text != "Tel. 555 1234" {
		t.Error("the record itself was changed")
	}
}

func TestAMarkMayLabelAnAddressOfAnotherGroup(t *testing.T) {
	one, two := "School of Computing", "Two University"
	lines := map[int64][]string{1: {markOpen + "1" + markClose + one}, 2: {markOpen + "2" + markClose + two}}
	authors := []RoleAuthor{
		{Name: "Ann Author", Marks: []string{"1"}, Affiliations: []string{one}},
		{Name: "Bob Writer", Marks: []string{"1", "2", "*"}, Affiliations: []string{two}},
	}
	bindMarksAcross(authors, []foreignNotes{{from: 0, to: 1}, {from: 1, to: 2}}, lines)
	if !slices.Equal(authors[0].Affiliations, []string{one}) || !slices.Equal(authors[1].Affiliations, []string{one, two}) {
		t.Errorf("affiliations %q and %q", authors[0].Affiliations, authors[1].Affiliations)
	}
}

// An address in a group of its own (\AND \addr …) may be everybody's or the last author's: nobody gets it, and the alert quotes it.
func TestAnAddressWithoutAName(t *testing.T) {
	spans := map[string][]roleSpan{
		"authors": {{inst: 1, call: 1, text: "Ann Author"}, {inst: 2, call: 2, text: "Bob Writer"}},
		"address": {{inst: 3, call: 3, text: "School of Computing"}},
	}
	authors := roleAuthors(spans, true, RoleFact{Tap: switchedTap})
	if len(authors) != 2 || len(authors[1].Affiliations) > 0 || !slices.Equal(authors[1].Unclaimed, []string{"School of Computing"}) {
		t.Errorf("authors %+v", authors)
	}
}

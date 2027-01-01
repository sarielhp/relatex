package frontmatter

import (
	"strings"
	"testing"
)

// The spans of papers/0042 and papers6/1032 (amsart): several names in one \author, then each \address with the \email of its
// authors under it, every address read for every author.
func TestDealTheAddressesTheirEmailsPrintUnder(t *testing.T) {
	at := func(owner int64, text string) roleSpan { return roleSpan{owner: owner, first: 1, inst: 1, text: text} }
	entry := func(names ...string) []RoleAuthor {
		authors := make([]RoleAuthor, len(names))
		for index, name := range names {
			authors[index] = RoleAuthor{Name: name, Affiliations: []string{"Lab", "Yard"}}
		}
		return authors
	}
	addresses := []roleSpan{at(1, "Lab"), at(4, "Yard")}
	for _, test := range []struct {
		what   string
		names  []string
		emails []roleSpan
		want   [][2]string // each author's addresses and e-mails, joined
	}{
		{"two under the first", []string{"Ada Lovelace", "Al Hopper", "Grace Hopper"},
			[]roleSpan{at(2, "lovelace@x.org"), at(3, "grace@x.org"), at(5, "alhopper@x.org")},
			[][2]string{{"Lab", "lovelace@x.org"}, {"Yard", "alhopper@x.org"}, {"Lab", "grace@x.org"}}},
		{"one address spells no name", []string{"Ada Lovelace", "Alan Turing"}, []roleSpan{at(2, "lovelace@x.org"), at(5, "k17@x.org")},
			[][2]string{{"Lab", "lovelace@x.org"}, {"Yard", "k17@x.org"}}},
		{"no address spells a name", []string{"Ada Lovelace", "Alan Turing"}, []roleSpan{at(2, "q4@x.org"), at(5, "k17@x.org")},
			[][2]string{{"Lab Yard", ""}, {"Lab Yard", ""}}},
		{"an address without an e-mail", []string{"Ada Lovelace", "Alan Turing"}, []roleSpan{at(5, "lovelace@x.org"), at(6, "turing@x.org")},
			[][2]string{{"Lab Yard", "lovelace@x.org"}, {"Lab Yard", "turing@x.org"}}},
	} {
		authors := entry(test.names...)
		dealListed(authors, test.emails)
		dealAddresses(authors, addresses, test.emails)
		for index, want := range test.want {
			got := [2]string{strings.Join(authors[index].Affiliations, " "), strings.Join(authors[index].Emails, " ")}
			if got != want {
				t.Errorf("%s: %s: %q, want %q", test.what, authors[index].Name, got, want)
			}
		}
	}
}

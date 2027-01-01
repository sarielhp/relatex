package frontmatter

import (
	"slices"
	"testing"
)

func namesOf(authors []RoleAuthor) []string {
	names := []string{}
	for _, author := range authors {
		names = append(names, author.Name)
	}
	return names
}

func TestNamesThatHoldAnAndOrASuffix(t *testing.T) {
	cases := map[string][]string{
		"ARTS AND HUMANITIES RESEARCH COUNCIL":    {"ARTS AND HUMANITIES RESEARCH COUNCIL"},
		"Office of Science and Technology Policy": {"Office of Science and Technology Policy"},
		"Ada Lee and the Planck Institute":        {"Ada Lee", "the Planck Institute"},
		"Lee and West":                            {"Lee", "West"},
		"JOHN SMITH, JR":                          {"JOHN SMITH, JR"},
	}
	for line, want := range cases {
		got := []string{}
		for _, name := range splitNames(line) {
			got = append(got, name.name)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%q: %q, want %q", line, got, want)
		}
	}
}

// A line that ends with "and" goes on with names, though it has one; one that ends with a comma may go on with the address.
func TestALineThatEndsWithAndGoesOnWithNames(t *testing.T) {
	authors, _ := bindAuthors([]string{"Alice North and", "Bob West"}, nil)
	if names := namesOf(authors); !slices.Equal(names, []string{"Alice North", "Bob West"}) {
		t.Errorf("names %q", names)
	}
	authors, _ = bindAuthors([]string{"Alice North,", "North University"}, nil)
	if names := namesOf(authors); !slices.Equal(names, []string{"Alice North"}) {
		t.Errorf("names %q", names)
	}
}

func TestAnAddressGoesToTheAuthorPrintedBeforeIt(t *testing.T) {
	text := func(words string) FlowItem { return FlowItem{Type: "text", Text: words} }
	owners := map[int64][]FlowItem{
		1: {text("ADA LEE AND"), text("BEN FOX")}, 2: {text("(ADA LEE)"), text("North University")}, 3: {text("Email address, Ada Lee:"), text("ada@x.org")},
		4: {text("(formerly)"), text("South University")},
	}
	spans := map[string][]roleSpan{
		"authors": {{owner: 1, first: 1, last: 1, inst: 1, text: "ADA LEE AND"}, {owner: 1, first: 2, last: 2, inst: 2, text: "BEN FOX"}},
		"address": {{owner: 2, first: 2, last: 2, inst: 2, text: "North University"}, {owner: 4, first: 2, last: 2, inst: 2, text: "South University"}},
		"email":   {{owner: 3, first: 2, last: 2, inst: 2, text: "ada@x.org"}},
	}
	ofNamedAuthors(spans, owners)
	if spans["address"][0].inst != 1 || spans["address"][1].inst != 2 || spans["email"][0].inst != 1 {
		t.Errorf("%+v", spans)
	}
}

func TestTwoLinesOfOneParagraphAreNoCopies(t *testing.T) {
	apart := []roleSpan{{owner: 5, first: 1, last: 1, text: "Search"}, {owner: 5, first: 2, last: 3, text: "Beyond Search"}}
	if got := dedupe(apart); len(got) != 2 {
		t.Errorf("%+v", got)
	}
	nested := []roleSpan{{owner: 5, first: 1, last: 1, text: "Search"}, {owner: 6, first: 1, last: 3, text: "Beyond Search"}}
	if got := dedupe(nested); len(got) != 1 || got[0].text != "Beyond Search" {
		t.Errorf("%+v", got)
	}
}

func TestWordsOfASentenceAreNoAddress(t *testing.T) {
	for text, want := range map[string]bool{"Data available on request": true, "Google Zurich": false, "Institute of advanced study": false,
		"Rue de la paix": false, "with thanks to many colleagues, Rome": false} {
		if plainWords(text) != want {
			t.Errorf("%q", text)
		}
	}
}

func TestAMailboxMayHoldASign(t *testing.T) {
	if rest, emails := extractEmails("a!lee@x.org, o'neil@x.org"); rest != "" || !slices.Equal(emails, []string{"a!lee@x.org", "o'neil@x.org"}) {
		t.Errorf("%q %q", rest, emails)
	}
}

package frontmatter

import (
	"slices"
	"testing"
)

// The lines of an author's address as the role marks give them (ws4 typed_metadata lane, 2026-11-23): what the printed
// page shows, kept apart from the copies the nested captures make.

func lineTexts(spans []roleSpan) []string {
	var texts []string
	for _, span := range spans {
		texts = append(texts, span.text)
	}
	return texts
}

// papers4/1084 (amsart): the line "India" ends each address; "Indian Institute of Technology, Delhi" holds its letters
// but not as words, so it is no copy of it.
func TestALineWhoseLettersStartAnotherLinesWordIsNoCopy(t *testing.T) {
	spans := []roleSpan{
		{owner: 6204, text: "Lalit Mohan:"}, {owner: 6205, text: "Department of Mathematics"},
		{owner: 6206, text: "Indian Institute of Technology, Delhi"}, {owner: 6207, text: "India"},
		{owner: 6208, text: "E-mail address: alice60xxxx@example.org"},
	}
	got := lineTexts(outerCopy(spans))
	if !slices.Contains(got, "India") {
		t.Errorf("lines %q lack the line India", got)
	}
	// The same text as whole words of a line of the owner is still its copy.
	copied := []roleSpan{{owner: 1, text: "Indian Institute of Technology, Delhi"}, {owner: 2, text: "Technology, Delhi"}}
	if got := lineTexts(outerCopy(copied)); len(got) != 1 {
		t.Errorf("lines %q: the box of whole words is a copy", got)
	}
	if !wordsIn("Technology, Delhi", " Indian Institute of Technology, Delhi") || wordsIn("India", " Indian Institute") {
		t.Error("wordsIn does not tell whole words from the letters of a longer word")
	}
}

// papers4/0996 (revtex): the second author's address ends on "Universidad Nacional de Colombia, Bogotá, Colombia", which
// the first author's address (a line captured before it) holds whole. Another owner's line sits between them: it is a
// line of its own, not the first address's copy.
func TestALineAfterAnotherOwnersLineIsNoCopy(t *testing.T) {
	spans := []roleSpan{
		{owner: 37, text: "Departamento de Física, Universidad Nacional de Colombia, Bogotá, Colombia"},
		{owner: 41, text: "Observatorio Astronómico Nacional"},
		{owner: 42, text: "Universidad Nacional de Colombia, Bogotá, Colombia"},
	}
	got := lineTexts(outerCopy(spans))
	if !slices.Contains(got, "Universidad Nacional de Colombia, Bogotá, Colombia") {
		t.Errorf("lines %q lack the second address's last line", got)
	}
}

// papers3/0747 (article): "e-mails: ann@x.org and bob@y.org" leaves its "and" behind; it is no affiliation text.
func TestTheAndBetweenTwoEmailsIsNoAffiliation(t *testing.T) {
	rest, emails := extractEmails("e-mails: ann@x.org and bob@y.org")
	if rest != "" || !slices.Equal(emails, []string{"ann@x.org", "bob@y.org"}) {
		t.Errorf("rest %q, e-mails %q", rest, emails)
	}
	if rest, _ := extractEmails("Somewhere University and ann@x.org"); rest != "Somewhere University and" {
		t.Errorf("rest %q", rest)
	}
}

// papers4/0882 (revtex4): \homepage then \altaffiliation print "URL: http://…; 2056 Appletree Street, …": the web
// address is no part of the address.
func TestAWebAddressBeforeAnAddressIsNoAffiliationText(t *testing.T) {
	segments := affiliationSegments("URL: http://www.sas.upenn.edu/~soberman; 2056 Appletree Street, Philadelphia, PA 19103")
	if len(segments) != 1 || segments[0].text != "2056 Appletree Street, Philadelphia, PA 19103" {
		t.Errorf("segments %+v", segments)
	}
}

// papers6/0471 (amsart): a box that measured the "FO" of a title's second line "FOR SMALL DENOMINATORS PROBLEMS" is a
// copy of it, though "FO" is no whole word of the line; "India" (a word) is still no copy of "Indian Institute".
func TestAFragmentOfAWordIsACopy(t *testing.T) {
	spans := []roleSpan{{owner: 24, text: "FIXED POINT THEOREMS"}, {owner: 25, text: "FO"}, {owner: 28, text: "FOR SMALL DENOMINATORS PROBLEMS"}}
	if got := lineTexts(dedupe(spans)); len(got) != 2 || got[1] != "FOR SMALL DENOMINATORS PROBLEMS" {
		t.Errorf("lines %q: the fragment FO is a copy of the line", got)
	}
	words := []roleSpan{{owner: 1, text: "India"}, {owner: 2, text: "Indian Institute of Technology"}}
	if got := lineTexts(dedupe(words)); len(got) != 2 {
		t.Errorf("lines %q: the word India is no copy of Indian", got)
	}
}

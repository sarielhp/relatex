package frontmatter

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// TitleEmailsTyped are the e-mail addresses printed in what \maketitle typeset, in order printed, each once.
func TitleEmailsTyped(data StreamData) []string {
	owners := flowItemsTyped(data.Flows)
	var emails []string
	for _, fact := range data.RoleFacts {
		if fact.Role != "frontmatter" || fact.Tap != "maketitle" {
			continue
		}
		for _, span := range fact.Spans {
			text := spanItemsText(owners[span.Owner], span.First, span.Last)
			for _, email := range printedEmail.FindAllString(text, -1) {
				if !slices.Contains(emails, email) {
					emails = append(emails, email)
				}
			}
		}
	}
	return emails
}

// bindContactEmails gives each e-mail printed in the contact note (the profile's contact role: acmart's journal formats
// print the e-mails only in the "Authors' Contact Information" note \@mkauthorsaddresses sets, "Ann Lee, Univ, Town,
// alice@x.org; Bob Ray, …", papers5/1226) to the author whose name the note prints right before it: the text between
// the previous e-mail (or the note's start) and this one holds that author's name, as the title prints it or in the
// author's case, as a whole word, and no other author's. An e-mail that no name or several names precede, one another
// role already gave an author, or one for an author who has an e-mail already is not bound: the record declares it
// (frontmatter.email_unbound), never guesses.
func (s *RoleFront) bindContactEmails(note string) { //nolint:recvcheck // Mutates s.Authors emails.
	if strings.TrimSpace(note) == "" {
		return
	}
	text := squeeze(note)
	typed := s.ownCaseNames()
	from := 0
	for _, at := range printedEmail.FindAllStringIndex(text, -1) {
		segment, email := text[from:at[0]], text[at[0]:at[1]]
		from = at[1]
		owner := s.namedIn(segment, typed)
		if owner < 0 || len(s.Authors[owner].Emails) > 0 || slices.ContainsFunc(s.Authors, func(author RoleAuthor) bool {
			return slices.Contains(author.Emails, email)
		}) {
			continue
		}
		s.Authors[owner].Emails = []string{email}
	}
}

// namedIn is the index of the one author whose name the text holds as a whole word (printed, or typed in the author's
// case), -1 when none or several do.
func (s RoleFront) namedIn(text string, typed []string) int {
	owner := -1
	for index, author := range s.Authors {
		names := []string{author.Name}
		if index < len(typed) && typed[index] != "" {
			names = append(names, typed[index])
		}
		if !slices.ContainsFunc(names, func(name string) bool { return holdsWord(text, squeeze(name)) }) {
			continue
		}
		if owner >= 0 {
			return -1
		}
		owner = index
	}
	return owner
}

// holdsWord is whether text holds want with no letter or digit right before or after it.
func holdsWord(text, want string) bool {
	if want == "" {
		return false
	}
	for start := 0; ; {
		at := strings.Index(text[start:], want)
		if at < 0 {
			return false
		}
		at += start
		before, _ := utf8.DecodeLastRuneInString(text[:at])
		after, _ := utf8.DecodeRuneInString(text[at+len(want):])
		if !wordRune(before) && !wordRune(after) {
			return true
		}
		start = at + 1
	}
}

func wordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

// EmailTyped is whether a printed e-mail is among the typed ones; a printed brace list ("{ann,bob}@example.org") is typed
// when each of its addresses is.
func EmailTyped(printed string, typed []string) bool {
	if !strings.HasPrefix(printed, "{") {
		return slices.Contains(typed, printed)
	}
	list, host, ok := strings.Cut(strings.TrimPrefix(printed, "{"), "}@")
	if !ok {
		return false
	}
	for local := range strings.SplitSeq(list, ",") {
		if !slices.Contains(typed, strings.TrimSpace(local)+"@"+host) {
			return false
		}
	}
	return true
}

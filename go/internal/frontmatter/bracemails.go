package frontmatter

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/frontpage"
)

// printedBraceList is a brace list of e-mails, "{jiaq, says, lkai}@dtu.dk": the local parts, the domain.
var printedBraceList = frontpage.BraceList

// braceMember splits a list's local parts (commas or spaces, a line break between two of them included).
var braceMember = frontpage.BraceMember

// expandBraces are the e-mails a brace list means, in the order it prints them.
func expandBraces(parts, domain string) []string {
	var emails []string
	for _, local := range braceMember.FindAllString(parts, -1) {
		emails = append(emails, local+"@"+domain)
	}
	return emails
}

// braceLists are the brace lists of e-mails the author block's roles print, each once, with the authors of the role
// reading that hold it (the authors of its entry); a list broken over two lines is read whole.
func braceLists(shadow RoleFront, spans map[string][]roleSpan) []braceList {
	var texts []string
	for _, role := range []string{"authors", "address", "curraddr", "email", "thanks"} {
		for _, span := range dedupe(spans[role]) {
			texts = append(texts, withoutMarkText(span.text))
		}
	}
	var lists []braceList
	seen := map[string]bool{}
	for _, match := range printedBraceList.FindAllStringSubmatch(strings.Join(texts, ",\n"), -1) {
		emails := expandBraces(match[1], match[2])
		key := strings.Join(emails, " ")
		if len(emails) == 0 || seen[key] {
			continue
		}
		seen[key] = true
		list := braceList{emails: emails}
		for _, author := range shadow.Authors {
			if slices.ContainsFunc(author.Emails, func(email string) bool {
				return strings.HasPrefix(email, "{") && slices.Equal(expandBraces(strings.Trim(strings.SplitN(email, "@", 2)[0], "{}"), match[2]), emails)
			}) {
				list.holders = append(list.holders, author.Name)
			}
		}
		lists = append(lists, list)
	}
	return lists
}

// braceList is a printed brace list's e-mails and the names of the entry that printed it.
type braceList struct {
	emails  []string
	holders []string
}

// bindBraces binds a brace list's e-mails to the authors of its entry when they are as many as its e-mails, else to every
// typed author when they are, otherwise to none: by order, unless the addresses spell the names in another one (listOwners).
func (b noteBinder) bindBraces(list braceList) []boundEmail {
	var authors []int
	for _, name := range list.holders {
		if index := b.authorNamed(name); index >= 0 {
			authors = append(authors, index)
		}
	}
	if len(authors) != len(list.emails) || len(authors) != len(list.holders) {
		authors = nil
		if len(b.authors) == len(list.emails) {
			for index := range b.authors {
				authors = append(authors, index)
			}
		}
	}
	owners := b.ownersAmong(list.emails, authors)
	bound := make([]boundEmail, len(list.emails))
	for at, email := range list.emails {
		bound[at] = boundEmail{email: email, author: owners[at]}
	}
	return bound
}

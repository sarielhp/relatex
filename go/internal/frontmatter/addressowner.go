package frontmatter

import (
	"cmp"
	"slices"
)

// dealAddresses gives each address of an entry of several authors to those whose e-mails print under it, where the page
// says so of all of them: papers/0042 (amsart) has three names in one \author, and at its end an address, the e-mails of two
// of them, another address and the e-mail of the third. Without it every author gets every address.
func dealAddresses(authors []RoleAuthor, addresses, emails []roleSpan) {
	if len(authors) < 2 || len(addresses) < 2 || len(emails) != len(authors) {
		return
	}
	places := make([]int, len(authors))
	taken := make([]bool, len(addresses))
	for at, author := range authors {
		place := addressAbove(author, addresses, emails)
		if place < 0 || len(author.Affiliations) != len(addresses) {
			return
		}
		places[at], taken[place] = place, true
	}
	if slices.Contains(taken, false) {
		return
	}
	for at := range authors {
		authors[at].Affiliations = slices.Clone(authors[at].Affiliations[places[at] : places[at]+1])
	}
}

// dealListed deals the e-mails the class sets by themselves (amsart's \email), one for each name of an entry, where one of
// them spells its author's name: the others then follow the order too (papers6/1032: victor.kleptsyn@…, fquintin@… under
// "Victor Kleptsyn, Fernando Quintino").
func dealListed(authors []RoleAuthor, spans []roleSpan) {
	var listed []string
	for _, span := range spans {
		_, printed := extractEmails(span.text)
		listed = append(listed, printed...)
	}
	names := authorNames(authors)
	named := slices.ContainsFunc(spelledOwners(listed, names), func(owner int) bool { return owner >= 0 })
	if len(authors) < 2 || len(listed) != len(authors) || !named || !holdOnly(authors, listed) {
		return
	}
	holders := make([]*RoleAuthor, len(authors))
	for at := range authors {
		holders[at] = &authors[at]
		holders[at].Emails, holders[at].Unowned = nil, nil
	}
	deal(holders, listed, listOwners(listed, names))
}

// holdOnly is whether the authors hold no e-mail outside a list.
func holdOnly(authors []RoleAuthor, listed []string) bool {
	return !slices.ContainsFunc(authors, func(author RoleAuthor) bool {
		return slices.ContainsFunc(slices.Concat(author.Emails, author.Unowned), func(email string) bool { return !slices.Contains(listed, email) })
	})
}

// addressAbove is the place of the last address printed before the one e-mail an author has, -1 when there is none.
func addressAbove(author RoleAuthor, addresses, emails []roleSpan) int {
	if len(author.Emails) != 1 {
		return -1
	}
	at := slices.IndexFunc(emails, func(span roleSpan) bool {
		_, printed := extractEmails(span.text)
		return slices.Equal(printed, author.Emails)
	})
	if at < 0 {
		return -1
	}
	place := -1
	for index, address := range addresses {
		if printsBefore(address, emails[at]) {
			place = index
		}
	}
	return place
}

func printsBefore(one, other roleSpan) bool {
	return cmp.Or(cmp.Compare(one.owner, other.owner), cmp.Compare(one.first, other.first)) < 0
}

func ofInstance(spans []roleSpan, inst int64) []roleSpan {
	return slices.DeleteFunc(slices.Clone(spans), func(span roleSpan) bool { return span.inst != inst })
}

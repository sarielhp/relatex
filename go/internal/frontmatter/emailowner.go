package frontmatter

import (
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Whose an e-mail address is. The page tells it by a mark, by the author entry that prints the address, by a name beside
// it, or by the order of a list that has one address for each name. The address itself speaks too: its local part often
// spells a name. papers6/1386 prints "Luca Celotti, Simon Brodeur, Jean Rouat" and under them "{Simon.Brodeur, Luca.Celotti,
// Jean.Rouat}@…": the order is not that of the names. So an address goes to nobody against the name it spells, and the
// order of a list binds only while no address of the list spells the name of another author than the one at its place.

// plainLetters are the letters whose decomposition holds no plain letter, as addresses spell them.
var plainLetters = strings.NewReplacer("ø", "o", "ł", "l", "đ", "d", "ı", "i", "ß", "ss", "æ", "ae", "œ", "oe")

// letterRuns are the runs of letters of a text, in lower case and without accents.
func letterRuns(text string) []string {
	plain := strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		return unicode.ToLower(r)
	}, norm.NFKD.String(text))
	return strings.FieldsFunc(plainLetters.Replace(plain), func(r rune) bool { return !unicode.IsLetter(r) })
}

// spelledWord is the fewest letters of a word of a name that an address spells beside other letters ("ruiz" in "ruizca");
// two letters count only where they stand alone ("ye.liu").
const spelledWord = 3

// spelledLetters is how many letters of a name the local part of an address spells, each word of the name once, or the whole
// name in one run ("anzhang", whose first word alone is too short). A brace list of several local parts spells none.
func spelledLetters(email, name string) int {
	local, _, _ := strings.Cut(email, "@")
	if strings.HasPrefix(local, "{") {
		return 0
	}
	runs, count := letterRuns(local), 0
	words := letterRuns(name)
	if whole := strings.Join(words, ""); slices.Contains(runs, whole) {
		return len([]rune(whole))
	}
	slices.Sort(words)
	for _, word := range slices.Compact(words) {
		size := len([]rune(word))
		if slices.ContainsFunc(runs, func(run string) bool {
			return run == word && size > 1 || size >= spelledWord && (strings.HasPrefix(run, word) || strings.HasSuffix(run, word))
		}) {
			count += size
		}
	}
	return count
}

// spelledAuthor is the index of the one name an address spells better than every other, -1 when there is none.
func spelledAuthor(email string, names []string) int {
	best, owner := 0, -1
	for at, name := range names {
		switch letters := spelledLetters(email, name); {
		case letters > best:
			best, owner = letters, at
		case letters == best:
			owner = -1
		}
	}
	return owner
}

// spellsAnother is whether an address spells nothing of the name at a place and something of another one.
func spellsAnother(email string, names []string, at int) bool {
	return spelledLetters(email, names[at]) == 0 &&
		slices.ContainsFunc(names, func(name string) bool { return spelledLetters(email, name) > 0 })
}

// listOwners are the places in names of the authors a printed list of addresses belongs to: by order when the list has as
// many addresses as there are names and no address spells the name of another place, else each address by the one name it
// spells, -1 for an address that spells none.
func listOwners(emails, names []string) []int {
	owners, ordered := spelledOwners(emails, names), len(emails) == len(names)
	for at, owner := range owners {
		ordered = ordered && (owner < 0 || owner == at)
	}
	if ordered {
		for at := range owners {
			owners[at] = at
		}
	}
	return owners
}

// authorNames are the authors' printed names.
func authorNames(authors []RoleAuthor) []string {
	names := make([]string, len(authors))
	for at := range authors {
		names[at] = authors[at].Name
	}
	return names
}

// spelledOwners are the places in names of the one name each address spells, -1 for an address that spells none.
func spelledOwners(emails, names []string) []int {
	owners := make([]int, len(emails))
	for at, email := range emails {
		owners[at] = spelledAuthor(email, names)
	}
	return owners
}

// deal gives each address of a list its holders share to the one it belongs to; an address that belongs to none is kept as
// Unowned, so the record declares it.
func deal(holders []*RoleAuthor, emails []string, owners []int) {
	for at, owner := range owners {
		if owner < 0 {
			holders[0].Unowned = addNew(holders[0].Unowned, emails[at:at+1])
			continue
		}
		holders[owner].Emails = addNew(holders[owner].Emails, emails[at:at+1])
	}
}

// dealShared deals the list of addresses that every author of an entry holds.
func dealShared(authors []RoleAuthor, owners []int) {
	shared, holders := authors[0].Emails, make([]*RoleAuthor, len(authors))
	for at := range authors {
		authors[at].Emails, holders[at] = nil, &authors[at]
	}
	deal(holders, shared, owners)
}

// sharesList is whether every author of an entry of several holds the same list, one address for each of them.
func sharesList(authors []RoleAuthor) bool {
	return len(authors) > 1 && len(authors[0].Emails) == len(authors) &&
		!slices.ContainsFunc(authors, func(author RoleAuthor) bool { return !slices.Equal(author.Emails, authors[0].Emails) })
}

// disownMisplaced takes from each author the address only that author holds and that spells the name of another one:
// papers2/0464 sets F. Sahraoui's address after the entry of M. L. Goldstein, papers6/1460 A. Ruiz's in the institute of
// F. J. Carrera alone. The entry says one author and the address another, so it is nobody's and the record declares it.
func (s *RoleFront) disownMisplaced() { //nolint:recvcheck // Mutates s.Authors emails.
	names, holders := authorNames(s.Authors), emailHolders(s.Authors)
	for at := range s.Authors {
		author := &s.Authors[at]
		author.Emails = slices.DeleteFunc(author.Emails, func(email string) bool {
			misplaced := holders[email] == 1 && spellsAnother(email, names, at)
			if misplaced {
				author.Unowned = append(author.Unowned, email)
			}
			return misplaced
		})
	}
}

// emailHolders is how many authors hold each address.
func emailHolders(authors []RoleAuthor) map[string]int {
	holders := map[string]int{}
	for _, author := range authors {
		for _, email := range addNew(nil, author.Emails) {
			holders[email]++
		}
	}
	return holders
}

package frontmatter

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// A note that names each e-mail's author after it ("heidi37xxxxx@example.org (M. Boreale); ivan38xxxx@example.org (L.
// Collodi)": Elsevier's CAS classes, papers2/0414) binds each e-mail to the one author that name names, and only so.
//
// With addresses (the IEEEtran profile: a conference paper prints its addresses as notes, "¹MOBOTS Lab, EPFL, Lausanne"),
// the text of a note labelled by a number is also the address of the authors whose mark names that number, and so is the
// text of an unmarked note that gives the only author's e-mail (papers4/1015: "Mech-Mind Robotics. Email: …"). A note
// symbol marks a note (funding, contact), never an address, and an unmarked note without an e-mail (funding) gives none.
func bindNoteEmails(authors []RoleAuthor, notes []string, addresses bool) {
	for _, note := range notes {
		bindNote(authors, note, addresses)
	}
}

// bindNote binds one note's e-mails and, with addresses, its address to the authors it names.
func bindNote(authors []RoleAuthor, note string, addresses bool) {
	label, body := "", note
	if match := printedNoteLabel.FindStringSubmatch(note); match != nil {
		label, body = match[1], match[2]
	}
	if named, ok := namedEmails(authors, body); ok {
		bindNamedNote(authors, body, label, addresses, named)
		return
	}
	address, emails := extractEmails(body)
	address, numbered := numberedNoteAddress(body, address, label, emails, addresses)
	address, contact := contactNoteAddress(len(authors), body, address, label, emails, addresses)
	var holders []*RoleAuthor
	for at := range authors {
		if noteEmailsAuthor(label, authors[at].Marks, len(authors) == 1) {
			holders = append(holders, &authors[at])
		}
		if noteAddressAuthor(numbered, label, authors[at].Marks, contact) {
			authors[at].Affiliations = addNew(authors[at].Affiliations, []string{address})
		}
	}
	giveNoteEmails(holders, emails)
}

// giveNoteEmails gives a note's e-mails to the authors that carry its mark: a list of one or more for each of them is dealt
// out (papers/0017: "¹MOBOTS Lab, EPFL" with the e-mails of its four authors), fewer are bound to all and so to nobody
// (emailsBind).
func giveNoteEmails(holders []*RoleAuthor, emails []string) {
	if len(holders) > 1 && len(emails) >= len(holders) {
		names := make([]string, len(holders))
		for at, author := range holders {
			names[at] = author.Name
		}
		deal(holders, emails, listOwners(emails, names))
		return
	}
	for _, author := range holders {
		author.Emails = addNew(author.Emails, emails)
	}
}

// bindNamedNote gives the e-mails a note names the authors of, and its address to all of them where it still gives one
// ("The authors are with …, also with … (email: {wzfan, s.liu}@seu.edu.cn)", papers6/1367).
func bindNamedNote(authors []RoleAuthor, body, label string, addresses bool, named map[int][]string) {
	for at, emails := range named {
		authors[at].Emails = addNew(authors[at].Emails, emails)
	}
	if address := noteAddressBeforeEmail(body); addresses && label == "" && len(authors) > 1 && address != "" &&
		printedAllAuthors.MatchString(body) {
		for at := range authors {
			authors[at].Affiliations = addNew(authors[at].Affiliations, []string{address})
		}
	}
}

// numberedNoteAddress is the address of a note labelled by a number, when the note's address has an e-mail after it.
func numberedNoteAddress(body, address, label string, emails []string, addresses bool) (string, bool) {
	numbered := addresses && address != "" && label != "" && strings.Trim(label, "0123456789") == ""
	if numbered && len(emails) > 0 {
		address = noteAddressBeforeEmail(body)
		numbered = address != ""
	}
	return address, numbered
}

// contactNoteAddress is the address of an unmarked note that gives the only author's e-mail, or the whole entry's address.
func contactNoteAddress(count int, body, address, label string, emails []string, addresses bool) (string, bool) {
	contact := addresses && address != "" && label == "" && len(emails) > 0 && (count == 1 || printedAllAuthors.MatchString(body))
	if contact && count > 1 {
		address = noteAddressBeforeEmail(body)
		contact = address != ""
	}
	return address, contact
}

// hasMark reports whether marks contains label up to ASCII/Unicode asterisk folding.
func hasMark(marks []string, label string) bool {
	want := strings.ReplaceAll(label, "*", "∗")
	return slices.ContainsFunc(marks, func(mark string) bool {
		return strings.ReplaceAll(mark, "*", "∗") == want
	})
}

// noteEmailsAuthor is whether a note labelled by a mark gives its e-mails to the author carrying it, or to the only one.
func noteEmailsAuthor(label string, marks []string, single bool) bool {
	return label != "" && hasMark(marks, label) || label == "" && single
}

// noteAddressAuthor is whether an address note gives its address to the author carrying its number, or to all of them.
func noteAddressAuthor(numbered bool, label string, marks []string, contact bool) bool {
	return numbered && hasMark(marks, label) || contact
}

// namedEmails are, by author, the e-mails a note names the authors of; false unless the note has e-mails and every one
// is followed by a name that names exactly one author.
func namedEmails(authors []RoleAuthor, body string) (map[int][]string, bool) {
	_, emails := extractEmails(body)
	pairs := printedNamedEmail.FindAllStringSubmatch(body, -1)
	if len(emails) == 0 || len(pairs) != len(emails) {
		return nil, false
	}
	named := map[int][]string{}
	for _, pair := range pairs {
		matches := slices.Collect(func(yield func(int) bool) {
			for at, author := range authors {
				if namesAuthor(pair[2], author.Name) && !yield(at) {
					return
				}
			}
		})
		if len(matches) != 1 {
			return nil, false
		}
		named[matches[0]] = append(named[matches[0]], pair[1])
	}
	return named, true
}

// namesAuthor is whether a short name ("M. Boreale", "A. Pompa Di Gregorio") names an author: its words after the
// initials end the author's name, and its first initial is the name's first letter.
func namesAuthor(short, name string) bool {
	words := strings.Fields(short)
	rest := slices.DeleteFunc(slices.Clone(words), func(word string) bool { return strings.HasSuffix(word, ".") })
	full := strings.Fields(name)
	if len(rest) == 0 || len(rest) > len(full) || !slices.Equal(full[len(full)-len(rest):], rest) {
		return false
	}
	if len(rest) == len(words) {
		return true
	}
	initial, _ := utf8.DecodeRuneInString(words[0])
	first, _ := utf8.DecodeRuneInString(name)
	return initial == first
}

// addNew appends the values the list lacks (a note captured twice, as a box and its paragraph, gives its e-mail once).
func addNew(list, values []string) []string {
	for _, value := range values {
		if !slices.Contains(list, value) {
			list = append(list, value)
		}
	}
	return list
}

// outerCopy keeps, of the copies the nested captures made of a block's lines, the lines of the one owner that holds the
// most text (the paragraph around the cells), in their order; spans of another owner whose text that owner lacks follow.
// A box that measured a line without its mark (elsarticle sets a long address in a box first) gives way to the line.
// So does the counting copy of a block (countingCopies).
func outerCopy(spans []roleSpan) []roleSpan {
	spans = countingCopies(slices.DeleteFunc(slices.Clone(spans), func(span roleSpan) bool { return markedCopyOf(span, spans) }))
	spans = headCopies(spans)
	best := bestOwner(spans)
	kept, texts := ownerLines(spans, best)
	bestText := texts.triplet()
	// A box of a mark captured on its own (the raised "st" of IEEE's "1st") is inside the owner's text with its marks.
	// A line the owner lacks (a box of its own in a cell: a minipage under IEEEtran's names) is kept once (a class that
	// typesets the title more than once, IEEEtran's \IEEEquantizevspace, captures it as often). The owner's lines stand
	// where their first copy was captured: the cells of a row are captured before the boxes of later rows, the
	// paragraph around them after.
	at := best
	for _, span := range spans {
		if span.owner == best {
			continue
		}
		after := lineAfterOther(span, best, spans, bestText)
		if copiedIn(span, bestText[0], bestText[1], bestText[2]) && !after {
			if !isMarkLine(span.text) {
				at = min(at, span.owner)
			}
			continue
		}
		if !texts.holds(span) || after {
			kept = append(kept, span)
			texts.add(span)
		}
	}
	place := func(span roleSpan) int64 {
		if span.owner == best {
			return at
		}
		return span.owner
	}
	slices.SortStableFunc(kept, func(a, b roleSpan) int {
		return cmp.Or(cmp.Compare(place(a), place(b)), cmp.Compare(a.owner, b.owner), cmp.Compare(a.first, b.first))
	})
	return kept
}

// copyTexts accumulates an owner's lines in the three forms copiedIn compares.
type copyTexts struct {
	all, marked, spaced strings.Builder
}

func (c *copyTexts) add(span roleSpan) {
	c.all.WriteString(copyKey(withoutMarkText(span.text)))
	c.marked.WriteString(copyKey(markText(span.text)))
	c.spaced.WriteString(" " + withoutMarkText(span.text))
}

func (c *copyTexts) triplet() [3]string {
	return [3]string{c.all.String(), c.marked.String(), c.spaced.String()}
}

func (c *copyTexts) holds(span roleSpan) bool {
	return copiedIn(span, c.all.String(), c.marked.String(), c.spaced.String())
}

// bestOwner is the owner holding the most text.
func bestOwner(spans []roleSpan) int64 {
	length := map[int64]int{}
	for _, span := range spans {
		length[span.owner] += len(compact(withoutMarkText(span.text)))
	}
	best := int64(-1)
	for owner, size := range length {
		if best < 0 || size > length[best] || size == length[best] && owner > best {
			best = owner
		}
	}
	return best
}

// ownerLines keeps the owner's lines, in order, and accumulates their text.
func ownerLines(spans []roleSpan, best int64) ([]roleSpan, *copyTexts) {
	var kept []roleSpan
	texts := &copyTexts{}
	for _, span := range spans {
		if span.owner == best {
			kept = append(kept, span)
			texts.add(span)
		}
	}
	return kept, texts
}

// lineAfterOther: the span follows the owner's, with another owner's text between them.
func lineAfterOther(span roleSpan, best int64, spans []roleSpan, bestText [3]string) bool {
	if span.owner <= best {
		return false
	}
	for _, other := range spans {
		if other.owner > best && other.owner < span.owner && !copiedIn(other, bestText[0], bestText[1], bestText[2]) {
			return true
		}
	}
	return false
}

// markOnly is a line that is no more than a mark: the box of a raised mark captured on its own ("2", "1,2", AIP's "a)").
// elsarticle labels its affiliations with letters ("b", "a,b").
var markOnly = regexp.MustCompile(`\A(?:[0-9*∗⋆†‡§¶,\s]{0,4}|\s*[a-z](?:\s*,\s*[a-z])*\s*|\s*[0-9∗*⋆†‡§¶]{1,2}(?:\s*,\s*[0-9∗*⋆†‡§¶]{1,2})+\s*|\s*[0-9a-z]{1,2}\)\s*)\z`)

func isMarkLine(line string) bool {
	text, _ := withoutMarks(line)
	return markOnly.MatchString(text)
}

// bindAuthors makes the authors of one author entry: the names of its first line, each with the affiliations (the

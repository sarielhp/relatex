package frontmatter

import (
	"cmp"
	stdmaps "maps"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/fold"
	"github.com/sarielhp/relatex/internal/frontpage"
)

// The values the role reading may type (RoleFront.Record): a value is typed only where it is text TeX set in a role that
// can hold it (composed), it exports as text (no formula, no case the class imposed, a valid e-mail address), and the
// marks bind it to its author (marksBind, emailsBind).

// RoleFieldsKey is the front matter's record of the fields the role marks typed: {profile, fields}.
const RoleFieldsKey = frontpage.RoleFieldsKey

// exportable is whether a printed text can stand as a typed value: it has text, holds no formula or mark placeholder,
// and prints as typed (a class's capitals are a style, never a value).
func exportable(text RoleText) bool {
	return text.Style == "" && plainValue(text.Text)
}

func plainValue(text string) bool {
	return strings.TrimSpace(text) != "" && utf8.ValidString(text) &&
		!strings.ContainsAny(text, formulaMark+markOpen+markClose+markComma)
}

// emailsBind is whether the role reading bound the e-mails to their authors: no author has several while another has
// none. A line or note that lists several authors' e-mails goes to one author whole: papers3/0747 (kernel) prints
// "e-mails: ivan68xxx@example.org and judy69x@example.org" unmarked and the reading gives both to Peterin; papers3/0790
// one ∗ note for two names, both e-mails to the second. Of the 160 stored papers with role marks it holds on these two
// and papers6/0933 (which marksBind already catches); the e-mails then keep the old values.
//
// Nor is an e-mail bound that two authors got, unless they got it in one list of as many e-mails as the authors that
// share it. An e-mail is one person's: an unlabelled e-mail line under labelled addresses (papers/0045, jpconf:
// "E-mail: alice70xxxxxxxxxxxx@example.org" under the five authors' addresses) went to every author, and so did Ming
// Li's "ming.li369@…", printed unmarked under seven names (papers/0057, INTERSPEECH 2023); no mark says whose it is.
// A list shared whole by no more authors than it has e-mails stays (papers/0017, ieeeconf: the note "¹MOBOTS Lab, EPFL"
// with the e-mails of its four authors).
func (s RoleFront) emailsBind() bool {
	several := slices.ContainsFunc(s.Authors, func(author RoleAuthor) bool { return len(author.Emails) > 1 })
	none := slices.ContainsFunc(s.Authors, func(author RoleAuthor) bool { return len(author.Emails) == 0 })
	return (!several || !none) && s.emailsOwned()
}

// emailsOwned is whether every e-mail two authors got came to them in one shared list (the same e-mails, in order)
// that has at least as many e-mails as the authors sharing it.
func (s RoleFront) emailsOwned() bool {
	lists, holders := map[string]string{}, map[string]int{}
	for _, author := range s.Authors {
		if len(author.Emails) == 0 {
			continue
		}
		list := strings.Join(author.Emails, "\n")
		holders[list]++
		for _, email := range author.Emails {
			if seen, ok := lists[email]; ok && seen != list {
				return false
			}
			lists[email] = list
		}
	}
	// A list every author holds whole belongs to no one in particular (papers6/0618, llncs: the per-address e-mail lines
	// gave all four e-mails to all four authors): no mark says whose each is, so none is typed and the record declares them
	// with their printed text.
	for list, count := range holders {
		if count > len(strings.Split(list, "\n")) || count > 1 && count == len(s.Authors) {
			return false
		}
	}
	return true
}

// marksBind is whether the role reading bound the addresses by the printed marks: two names that print the same
// affiliation labels (note symbols and unknown formulas aside) get the same affiliations. papers6/0933 prints one
// \author of seven names over two lines with hand-made labels; the reading gives the unlabelled addresses to the
// names of the second line only, though the first line's names print the same labels.
func (s RoleFront) marksBind() bool {
	type reading struct {
		affiliations []string
		noted        bool
	}
	seen := map[string]reading{}
	for _, author := range s.Authors {
		labels := affiliationLabels(author.Marks)
		if labels == "" {
			continue
		}
		// The labels are a set ("4,5" and "5,4" are the same marks), so the addresses they name are compared as a set:
		// aastex63 prints the marks in print order, however each \author ordered its \affiliation commands (papers5/1318).
		now := reading{slices.Sorted(slices.Values(author.Affiliations)), hasNoteSymbol(author.Marks)}
		if earlier, ok := seen[labels]; ok && !slices.Equal(earlier.affiliations, now.affiliations) &&
			!(now.noted && !earlier.noted && noteExtra(earlier.affiliations, now.affiliations)) &&
			!(earlier.noted && !now.noted && noteExtra(now.affiliations, earlier.affiliations)) {
			return false
		}
		seen[labels] = now
	}
	return true
}

// hasNoteSymbol is whether a name prints a note symbol among its marks (aastex's \altaffiliation: "John Chisholm1, ∗").
func hasNoteSymbol(marks []string) bool {
	return slices.ContainsFunc(marks, func(label string) bool { return label != "?" && strings.Trim(label, noteSymbols) == "" })
}

// noteExtra is the exact aastex form of a note symbol's address: the noted name's addresses are the other name's, which
// are not none, and exactly one more (\altaffiliation{Hubble Fellow}). No other difference is a note symbol's.
func noteExtra(plain, noted []string) bool {
	return len(plain) > 0 && len(noted) == len(plain)+1 &&
		!slices.ContainsFunc(plain, func(address string) bool { return !slices.Contains(noted, address) })
}

// maxLetterLabels is the most single-letter labels one name prints (elsarticle: "a,b,c").
const maxLetterLabels = 4

// notLetterLabel is whether a label is other than a single letter.
func notLetterLabel(label string) bool {
	first, size := utf8.DecodeRuneInString(label)
	return size != len(label) || !unicode.IsLetter(first)
}

// affiliationLabels are a name's mark labels that can name an affiliation, sorted and joined ("" for none). A run of
// more single letters than a name has labels is a word a symbol prints, no labels: LIPIcs sets a mail symbol after each
// name, whose small glyphs read "Envelope" (papers4/1021).
func affiliationLabels(marks []string) string {
	if len(marks) > maxLetterLabels && !slices.ContainsFunc(marks, notLetterLabel) {
		return ""
	}
	labels := slices.DeleteFunc(slices.Clone(marks), func(label string) bool {
		return label == "?" || strings.Trim(label, noteSymbols) == ""
	})
	slices.Sort(labels)
	return strings.Join(labels, " ")
}

// addressValue is whether a printed address can stand as a typed value: text of an address role (its leading note
// symbols trimmed), or of the title notes where the profile's numbered notes are addresses (noteAddresses). One the
// class prints in capitals is a style and no value; small capitals (amsart) are a face whose text items keep the
// characters TeX set ("Y.Komori: Department of Mathematics, …", papers5/1444), so they are its value.
func (s RoleFront) addressValue(text string) bool {
	text = strings.TrimLeft(text, noteSymbols)
	roles := []string{"authors", "address", "curraddr"}
	if noteAddresses[s.Profile] {
		roles = append(roles, "thanks")
	}
	return s.AddressStyle != "uppercase" && plainValue(text) && s.composed(text, roles...)
}

// emailFragment is a printed address line that holds a piece of an e-mail list the reading could not take apart: a
// brace list broken over two lines (papers6/0584, llncs: "{deepzheng, ..., haohong_kuang" and
// "hang_xu, yantingbing}@hust.edu.cn"). The reading takes whole addresses out of a line, so a brace or an "@" left in
// one is such a piece; it is no affiliation.
func emailFragment(text string) bool { return strings.ContainsAny(text, "@{}") }

// joinLine is an address line that is only the word joining two addresses ("…, Cracow \\ and \\ Institute of …", the
// kernel's \author, papers4/0969, 0935, 1138): no address of its own.
var joinLine = regexp.MustCompile(`\A(?i:and|&)\z`)

// typedAddresses are an author's printed addresses as typed (typedValues), without the pieces of e-mail lists and the
// joining word set on a line of its own.
func typedAddresses(values []string) []string {
	return slices.DeleteFunc(typedValues(values, noteSymbols), func(text string) bool {
		return emailFragment(text) || joinLine.MatchString(strings.TrimSpace(text))
	})
}

// nameValue is whether a printed name can stand as a typed value: text of the authors role.
func (s RoleFront) nameValue(text string) bool {
	return plainValue(text) && s.composed(text, "authors")
}

// emailValue is whether a printed e-mail address can stand as a typed value: a valid address TeX set in some role.
func (s RoleFront) emailValue(text string) bool {
	return validEmail(text) && s.composed(text, slices.Collect(stdmaps.Keys(s.printed))...)
}

// composed is whether a value is text TeX set in one of the roles: made of that role's spans in the order TeX set them,
// some skipped (a copy a nested capture made), starting and ending anywhere inside a span. A value the reading put
// together from lines of two roles (papers4/0882: an address and a note's "retired") is not.
func (s RoleFront) composed(value string, roles ...string) bool {
	key, upper := compositionKey(value), printedKey(value, true)
	return key != "" && slices.ContainsFunc(roles, func(role string) bool {
		if s.upper[role] {
			return composedOf(upper, s.printed[role])
		}
		return composedOf(key, s.printed[role])
	})
}

// upperRoles are the roles whose spans rolePrinted keeps in capitals: the class prints them in capitals or small capitals, so
// a value is compared with them in capitals too.
func upperRoles(facts map[string]RoleFact) map[string]bool {
	upper := map[string]bool{}
	for role, fact := range facts {
		upper[role] = fact.Case == "upper" || fact.Case == "smallcaps"
	}
	return upper
}

func composedOf(text string, spans []string) bool {
	reached := map[int]bool{}
	for _, span := range spans {
		if strings.Contains(span, text) {
			return true
		}
		next := map[int]bool{}
		for at := range reached {
			if strings.HasPrefix(span, text[at:]) {
				return true
			}
			next[at] = true
			if strings.HasPrefix(text[at:], span) {
				next[at+len(span)] = true
			}
		}
		for size := 1; size <= len(span) && size < len(text); size++ {
			if strings.HasPrefix(text, span[len(span)-size:]) {
				next[size] = true
			}
		}
		reached = next
	}
	return false
}

func rolePrinted(facts map[string]RoleFact, owners map[int64][]FlowItem) map[string][]string {
	printed := map[string][]string{}
	for role, fact := range facts {
		spans := slices.Clone(fact.Spans)
		slices.SortStableFunc(spans, func(a, b RoleSpanRef) int {
			return cmp.Or(cmp.Compare(a.Owner, b.Owner), cmp.Compare(a.First, b.First))
		})
		upper := fact.Case == "upper" || fact.Case == "smallcaps"
		for _, span := range spans {
			if text := spanItemsText(owners[span.Owner], span.First, span.Last); text != "" {
				printed[role] = append(printed[role], printedKey(text, upper))
			}
		}
	}
	return printed
}

func printedKey(text string, upper bool) string {
	if upper {
		text = strings.ToUpper(text)
	}
	return compositionKey(text)
}

func compositionKey(text string) string {
	return compact(fold.PrintedText(formulaSeparators.Replace(text)))
}

func spanItemsText(items []FlowItem, first, last int64) string {
	var text strings.Builder
	for at := max(first, 1); at <= last && int(at) <= len(items); at++ {
		if item := items[at-1]; item.Type == "text" {
			text.WriteString(item.Text)
		}
	}
	return text.String()
}

func validEmail(text string) bool { return frontpage.Email.MatchString(text) }

const noteSymbols = "∗*⋆★✉†‡§¶‖ "

func typedValues(values []string, trim string) []string {
	list := []string{}
	for _, value := range values {
		value = strings.TrimLeft(value, trim)
		if value != "" && !slices.Contains(list, value) {
			list = append(list, value)
		}
	}
	return list
}

package frontmatter

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// RoleRecord is the front matter typed from the role marks alone, with no reading of the source.
type RoleRecord struct {
	Title           string
	TitleFormula    bool
	TitleMark       bool
	Authors         []FrontAuthor
	Abstract        string
	AbstractPrinted bool
	Fields          []string
	Unobserved      []string
	UnboundEmails   []string
	// NoAuthors: the paper names no author (\author{}); nothing is lost.
	NoAuthors bool
}

// Record types the front matter from the role reading alone onto Authors.
func (s RoleFront) Record() RoleRecord {
	var record RoleRecord
	record.title(s)
	if record.NoAuthors = s.namesNoAuthor(); !record.NoAuthors {
		record.authors(s)
	}
	record.declareLostAddresses(s)
	if text := strings.TrimSpace(s.Abstract.Text); text != "" {
		record.AbstractPrinted = true
		if exportable(s.Abstract) && s.composed(s.Abstract.Text, "abstract") {
			record.Abstract = s.Abstract.Text
		}
	}
	// Printed front matter the record has no field for is declared, never dropped silently (epl2's PACS lines).
	if text := strings.TrimSpace(s.PACS.Text); text != "" {
		record.declare("pacs: the PACS lines are printed and the record has no field for them%s", PrintedText(text))
	}
	// A line of the date role that is no date (papers/0207 sets its address in \date, above \today).
	for _, line := range s.DateLines {
		if text := strings.TrimSpace(line); text != "" && !dateLine(text) {
			record.declare("date: the date role prints a line that is no date, and the record has no field for it%s", PrintedText(text))
		}
	}
	for _, line := range s.WebLines {
		record.declare("urladdr: an author's web address is printed and the record has no field for it%s", PrintedText(line))
	}
	return record
}

// namesNoAuthor reports that the author value was empty and nothing else gives an author.
func (s RoleFront) namesNoAuthor() bool {
	return len(s.Authors) == 0 && len(s.unnamed) == 0 && s.NamesRunIn == "" && s.roles["authors"].why == emptyValue
}

func (r *RoleRecord) declare(format string, values ...any) {
	r.Unobserved = append(r.Unobserved, fmt.Sprintf(format, values...))
}

// title: a title the class prints in capitals is typed as printed, its case declared unobserved; one with a formula is
// typed from its blocks by the caller.
func (r *RoleRecord) title(s RoleFront) {
	// A note symbol that ends the title is its note's mark (emulateapj's \altaffilmark{*}, papers6/1382), no title text.
	text := strings.TrimSpace(s.Title.Text)
	if !s.TitleSign {
		text = strings.TrimRight(text, noteSymbols)
	}
	if typed := typedTitle(text, trimTypedMark(s.TitleTyped, s.TitleMark)); capitals(strings.ReplaceAll(text, formulaMark, "")) && typed != "" {
		r.Title = typed // the author's case; the class's capitals are a style
		return
	}
	switch {
	case text == "":
		r.declare("title: the %s profile's title role printed no text", s.Profile)
	case !plainValue(text):
		r.Title, r.TitleFormula, r.TitleMark = text, true, s.TitleMark
	default:
		r.Title = text
		switch {
		case s.Title.Style != "":
			r.declare("title: the class prints it in %s, so the author's own case is not observed", s.Title.Style)
		case capitals(text):
			// A style's own \@maketitle that sets the title in capitals (ICASSP's spconf, papers2/0233): no profile records
			// the case, the printed capitals are typed as printed and the author's case declared unobserved.
			r.declare("title: printed in capitals, so the author's own case is not observed")
		case s.composed(text, "title"):
			r.Fields = append(r.Fields, "title")
		}
	}
}

// raisedNoteMark: the role fact's typed text ends with note symbols the scripts record as raised (a run at the end:
// the scripts and the text differ earlier in length where a ligature is one glyph, so only the end is compared).
func raisedNoteMark(fact RoleFact) bool {
	text := strings.TrimRight(fact.Typed.Text, " ")
	scripts := fact.Typed.Scripts
	marks := len([]rune(text)) - len([]rune(strings.TrimRight(text, strings.TrimSpace(noteSymbols))))
	return marks > 0 && len(scripts) >= marks && strings.Trim(scripts[len(scripts)-marks:], "^") == ""
}

// endsInSign: the last of a role's lines, read with its marks, ends with a note symbol that is none of them.
func endsInSign(spans []roleSpan) bool {
	spans = slices.DeleteFunc(slices.Clone(spans), func(span roleSpan) bool { return span.footnote })
	if len(spans) == 0 {
		return false
	}
	last, _ := utf8.DecodeLastRuneInString(strings.TrimSpace(spans[len(spans)-1].text))
	return last != utf8.RuneError && strings.ContainsRune(noteSymbols, last)
}

// TrimTitleMark drops the note symbols that end a title typed from its blocks (TitleMark).
func TrimTitleMark(title string) string {
	return strings.TrimSpace(strings.TrimRight(strings.TrimSpace(title), noteSymbols))
}

// authors: each printed name with the addresses and e-mails the marks bind to it. A name that is no text of the
// authors role is not typed; addresses and e-mails are typed only where the marks bind them (marksBind, emailsBind), and
// a value that is no text TeX set in a role that holds it is left out; each loss is declared.
func (r *RoleRecord) authors(s RoleFront) {
	if r.declaredNames(s) {
		return
	}
	typedNames := s.ownCaseNames()
	if s.NamesStyle != "" && typedNames == nil {
		r.declare("authors: the class prints the names in %s, so the authors' own case is not observed", s.NamesStyle)
	}
	bound, emailsBound := s.marksBind(), s.emailsBind()
	if !bound {
		r.declare("affiliations: names that print the same marks got different addresses; the marks do not bind them, no address is typed")
		r.declareUnboundAddresses(s.Authors)
	}
	if state := s.roles["address"]; strings.HasPrefix(state.why, "untapped: ") {
		r.declare("affiliations: %s, where no role mark reaches them; no address is typed", strings.TrimPrefix(state.why, "untapped: "))
	}
	r.UnboundEmails = unownedEmails(s.Authors)
	if !emailsBound {
		r.UnboundEmails = printedEmails(s.Authors)
		r.declare("emails: one author got several e-mails while another got none, or two authors got one e-mail; the page binds them to nobody, none is typed")
	}
	// Names set apart by space alone (vldb's "Nikolay Yakovets \qquad Parke Godfrey \qquad Jarek Gryz", papers3/0593), or a
	// name with its address run in (papers/0069: "... and Abhirup Datta Indian Institute of Technology Indore, India"),
	// read as one long name the reading cannot cut. The pieces around it are no proven names either ("India" would be
	// typed as an author), so no name is typed: each is declared.
	if long := slices.IndexFunc(s.Authors, func(author RoleAuthor) bool { return len(strings.Fields(author.Name)) > maxNameWords }); long >= 0 {
		r.declare("authors: %q reads as several names the page sets apart by space alone, or a name with text run in; "+
			"the names around it are not proven, no name is typed%s", s.Authors[long].Name, PrintedText(s.Authors[long].Name))
		r.declareAuthorLines(s)
		return
	}
	for index, author := range s.Authors {
		if !s.nameValue(author.Name) {
			r.declare("authors: %q is no text of the authors role and is not typed", author.Name)
			continue
		}
		typed := FrontAuthor{Name: author.Name, Affiliations: []string{}, Emails: []string{}}
		switch {
		case typedNames != nil && typedNames[index] != "":
			typed.Name = typedNames[index]
		case typedNames != nil && capitals(author.Name):
			r.declare("authors: %q is printed in %s and the typed names do not hold it, so its own case is not observed",
				author.Name, s.NamesStyle)
		}
		if bound {
			typed.Affiliations = r.values(s.institutes(author.Affiliations), s.addressValue, "affiliation", noteSymbols)
		}
		if emailsBound {
			typed.Emails = r.values(author.Emails, s.emailValue, "e-mail", "")
		}
		for _, line := range author.Unclaimed {
			r.declare("affiliations: an address line no mark or name binds to an author is printed and the record has no field for it%s", PrintedText(line))
		}
		r.Authors = append(r.Authors, typed)
	}
	if len(r.Authors) == 0 { // the title is typed alone then (jmlr)
		r.declare("authors: none of the %d entries is proven a name; no name is typed", len(s.Authors))
		r.declareAuthorLines(s)
	}
}

// declaredNames declares the names of an author block in which nothing proves a name, and reports whether it did: no name
// is typed then.
func (r *RoleRecord) declaredNames(s RoleFront) bool {
	switch {
	case s.NamesUnproven:
		r.declare("authors: the %s profile prints one name per author entry and an entry reads as several; no name is typed", s.Profile)
		r.declareAuthorLines(s)
	case s.NamesHandset:
		r.declare("authors: the %s profile's author block is rows set by hand, in which nothing proves what is a name; no name is typed", s.Profile)
		r.declareAuthorLines(s)
	case s.NamesRunIn != "":
		r.declare("authors: the names are set with italic text among them (an affiliation run in) that the reading cannot cut from them; no name is typed%s",
			PrintedText(markText(s.NamesRunIn)))
	case len(s.Authors) == 0:
		r.declare("authors: the %s profile's authors role printed no name", s.Profile)
	default:
		return false
	}
	return true
}

// declareAuthorLines names each line the authors role printed, where the entry's names could not be told apart: an
// e-mail or an address set among them is lost with them.
func (r *RoleRecord) declareAuthorLines(s RoleFront) {
	var seen []string
	for _, line := range s.authorLines {
		if text := markText(line); !slices.Contains(seen, text) {
			seen = append(seen, text)
			r.declare("authors: a line of the authors role is printed and not typed%s", PrintedText(text))
		}
	}
}

// declareLostAddresses declares what goes with the authors when no name is typed: the address lines the reading gave
// them have no author to be typed for, so each is named by its printed text, and their e-mails are bound to nobody.
func (r *RoleRecord) declareLostAddresses(s RoleFront) {
	lost := slices.Concat(s.Authors, s.unnamed)
	if len(r.Authors) > 0 || len(lost) == 0 {
		return
	}
	r.declareUnboundAddresses(lost)
	for _, author := range lost {
		for _, line := range author.Unclaimed {
			r.declare("affiliations: an address line no mark or name binds to an author is printed and the record has no field for it%s", PrintedText(line))
		}
	}
	r.UnboundEmails = printedEmails(lost)
}

func (r *RoleRecord) declareUnboundAddresses(authors []RoleAuthor) {
	var seen []string
	for _, author := range authors {
		for _, line := range author.Affiliations {
			if !slices.Contains(seen, line) {
				seen = append(seen, line)
				r.declare("affiliations: an address the marks bind to no author is printed and not typed%s", PrintedText(line))
			}
		}
	}
}

func (r *RoleRecord) values(printed []string, valid func(string) bool, field, trim string) []string {
	var kept []string
	for _, value := range printed {
		if valid(value) {
			kept = append(kept, value)
		} else {
			r.declare("%s: %q is no text TeX set in a role that holds it and is not typed", field, value)
		}
	}
	if field == "affiliation" {
		return typedAddresses(kept)
	}
	return typedValues(kept, trim)
}

// printedEmails are the e-mails printed with any author's entry, each once, in order.
func printedEmails(authors []RoleAuthor) []string {
	var emails []string
	for _, author := range authors {
		emails = addNew(emails, author.Emails)
	}
	return addNew(emails, unownedEmails(authors))
}

// unownedEmails are the e-mails printed with an author's entry that are not the author's, each once.
func unownedEmails(authors []RoleAuthor) []string {
	var emails []string
	for _, author := range authors {
		emails = addNew(emails, author.Unowned)
	}
	return emails
}

// The fewest runes (without white space) and the most runes of an abstract's printed beginning a declaration names
// (AbstractBegins).
const (
	abstractBeginsMin = 30
	abstractBeginsMax = 200
)

// PrintedText names a declared value's printed text in its declaration ("; printed text «…»", white space as one space),
// so the observed check accepts that printed line as a loss the export declares, and no other (FrontmatterMissingRoles,
// declared_texts); "" when the text holds a formula or a guillemet, which no exact printed text names.
func PrintedText(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	if text == "" || strings.ContainsAny(text, "«»"+formulaMark) {
		return ""
	}
	return "; printed text «" + text + "»"
}

// AbstractBegins names the printed beginning of an abstract the record does not type ("; printed abstract begins «…»"):
// its text before the first formula, at most abstractBeginsMax runes, so the observed check finds exactly where the
// declared abstract prints; "" when that beginning has fewer than abstractBeginsMin runes besides white space.
func AbstractBegins(text string) string {
	if at := strings.Index(text, formulaMark); at >= 0 {
		text = text[:at]
	}
	runes := []rune(strings.Join(strings.Fields(text), " "))
	if len(runes) > abstractBeginsMax {
		runes = runes[:abstractBeginsMax]
	}
	begins := strings.TrimSpace(string(runes))
	if len([]rune(compact(begins))) < abstractBeginsMin || strings.ContainsAny(begins, "«»") {
		return ""
	}
	return "; printed abstract begins «" + begins + "»"
}

// FormulaMark stands for a formula in a printed text that names it (PrintedAbstract).
const FormulaMark = formulaMark

// abstractMax is the most runes (without white space) of an abstract a declaration names in full (PrintedAbstract).
const abstractMax = 6000

// PrintedAbstract names the full printed text of an abstract the record does not type ("; printed abstract «…»"): its
// paragraphs in order, white space as one space, each formula as FormulaMark, so the observed check accepts the loss
// only when the declared text is the printed abstract in full (author's ruling, 2026-11-22); "" when the text has fewer
// than abstractBeginsMin or more than abstractMax runes besides white space, or holds a guillemet.
func PrintedAbstract(paragraphs []string) string {
	text := strings.Join(strings.Fields(strings.Join(paragraphs, " ")), " ")
	if size := len([]rune(compact(text))); size < abstractBeginsMin || size > abstractMax || strings.ContainsAny(text, "«»") {
		return ""
	}
	return "; printed abstract «" + text + "»"
}

// Clip is a text cut to at most n runes, for a message.
func Clip(text string, n int) string {
	if runes := []rune(text); len(runes) > n {
		return string(runes[:n]) + "…"
	}
	return text
}

// trimTypedMark is the typed text without the note symbols that end it when they are raised marks.
func trimTypedMark(typed string, marked bool) string {
	if marked {
		return TrimTitleMark(typed)
	}
	return typed
}

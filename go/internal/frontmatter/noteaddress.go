package frontmatter

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// printedNoteAddressLead is what a note may say before the address it gives ("Corresponding author at …").
var printedNoteAddressLead = regexp.MustCompile(`\A(?i:at|is\s+with|are\s+with)\s+`)

// printedNoteSentence is a note that says something of its authors rather than giving an address.
var printedNoteSentence = regexp.MustCompile(`(?i)\s(?:is|are)\s+with\s|\b(?:supported|funded|grant)\b`)

// printedPlace is a word of an address, and printedPlainWord one of a sentence.
var (
	printedPlace     = regexp.MustCompile(`(?i)universi|institu|depart|laborat|\blabs?\b|cent(?:er|re)|school|college|academ|facult|research|observat|hospital|division|\d|,`)
	printedPlainWord = regexp.MustCompile(`(?:\A|\s)\p{Ll}{4,}`)
)

// plainWords: a note that names no place and has words of a sentence ("Data available on request") gives no address.
func plainWords(text string) bool {
	return !printedPlace.MatchString(text) && len(printedPlainWord.FindAllString(text, 2)) == 2
}

// printedNoteContact is where a note's address ends: its e-mail's label or a telephone or fax number's ("Email: …",
// "E-mail address: …", papers6/0759; "Phone: +81-…", papers/0182).
var printedNoteContact = regexp.MustCompile(`(?i)(?:\b(?:e[.\-]?mails?(?:\s+address(?:es)?)?|electronic\s+mail(?:\s+address(?:es)?)?|phone|tel(?:ephone)?|fax|url|homepage|web\s*page)\b\.?\s*:|\b(?:phone|tel|fax)\b\.?\s*\+?\d)`)

// printedNoteFunding is a sentence of a note that names a grant; printedSentenceEnd ends the sentence before it.
var (
	printedNoteFunding = regexp.MustCompile(`(?i)\b(?:supported|funded|grant)\b`)
	printedSentenceEnd = regexp.MustCompile(`\.\s+\p{Lu}`)
)

// beforeFunding is a note's text cut before the sentence that names a grant ("…, Czech Republic. The work of E.F. was
// supported by …", papers2/0286): the address is the sentences before it, none when the first sentence names it.
func beforeFunding(text string) string {
	at := printedNoteFunding.FindStringIndex(text)
	if at == nil {
		return text
	}
	cut := -1
	for _, end := range printedSentenceEnd.FindAllStringIndex(text[:at[0]], -1) {
		cut = end[0]
	}
	if cut < 0 {
		return ""
	}
	return text[:cut]
}

// noteAddressText is the address a note prints before its e-mail and contact numbers, without its lead
// ("Corresponding author. Division of …, Japan. Email: zzchen@… Phone: …" is "Division of …, Japan", papers/0182): the
// text between them is no part of the address, and what follows them is not either.
func noteAddressText(text string) string {
	if at := printedEmail.FindStringIndex(text); at != nil {
		text = text[:at[0]]
	}
	if at := printedNoteContact.FindStringIndex(text); at != nil {
		text = text[:at[0]]
	}
	text = strings.Trim(withoutLeadingContactLabel(beforeFunding(text)), " ,;.:")
	// The bracket that opens the e-mail ("Corresponding author(bob1@example.org).", papers2/0425) is no part of the
	// address; what holds no letter is no address.
	text = strings.Trim(printedNoteAddressLead.ReplaceAllString(squeeze(text), ""), " ,;.:([{<")
	if !strings.ContainsFunc(text, unicode.IsLetter) {
		return ""
	}
	return text
}

// noteAddressBeforeEmail is the address a numbered IEEE note prints before its first e-mail or contact label, as
// printed: "1 Zhenyuan Yuan and Minghui Zhu are with School of …, PA 16802, USA (email: {zqy5086,muz16}@psu.edu). This
// work was partially supported by …" gives "Zhenyuan Yuan and Minghui Zhu are with School of …, PA 16802, USA"
// (papers5/1185), one run of printed text, where the note less its e-mails is not (the e-mail's place and the funding
// sentence stay in it). The sentence keeps its names and lead as an IEEE note's address does (papers6/0926).
func noteAddressBeforeEmail(text string) string {
	if at := printedEmail.FindStringIndex(text); at != nil {
		text = text[:at[0]]
	}
	if at := printedNoteContact.FindStringIndex(text); at != nil {
		text = text[:at[0]]
	}
	text = strings.Trim(squeeze(beforeFunding(text)), " ,;:([{<")
	if !strings.ContainsFunc(text, unicode.IsLetter) {
		return ""
	}
	return text
}

// noteAddress types the rest of an author's note as that author's affiliation: a note that gives an e-mail and is
// linked to its authors, by the symbol (or the number TeX recorded as its mark) their names carry or by its one e-mail
// ("∗Department of …, Japan. hayashi@…", papers/0072; "∗Institute of Technology Management, University St. Gallen,
// Switzerland {bernhard.gahr, kevin.koch, …}@unisg.ch" for the four names that carry ∗, papers3/0829), when none of them
// has a typed affiliation and the role marks did not type the affiliations (their text must be an address role's).
//
// A profile whose numbered notes are addresses (noteAddresses: IEEEtran) has its numbered notes bound by the role
// reading (bindNoteEmails), the one place that binds them; this typing keeps the notes a symbol labels (papers3/0829).
func (t *emailTyping) noteAddress(note titleNote, bound []boundEmail) {
	if t.roleAffiliations || noteAddresses[t.shadow.Profile] && noteNumberLabel.MatchString(note.label) || !printedEmail.MatchString(note.text) {
		return
	}
	owners := t.noteOwners(note, bound)
	if len(owners) == 0 {
		return
	}
	if slices.ContainsFunc(owners, func(index int) bool {
		return len(t.authors[index].Affiliations) > 0
	}) {
		t.noteAddressBeside(note)
		return
	}
	rest := noteAddressText(note.text)
	// A sentence about the authors ("M. A and M. B are with the Department …", papers3/0790) is no address.
	if !plainValue(rest) || printedNoteSentence.MatchString(rest) || plainWords(rest) {
		return
	}
	for _, index := range owners {
		t.authors[index].Affiliations = []string{rest}
	}
	t.added = true
}

// noteAddressBeside: where the note's authors have typed affiliations already, a note bound by its symbol to the
// authors whose names carry it, which introduces an address ("Corresponding author at Department of Applied Mathematics and Statistics at
// Stony Brook University, United States. E-mail address: …", papers6/0759, whose typed address prints "…, Stony Brook
// University, …"), types that address as printed for each of them, beside their typed ones, unless one of theirs is the
// same text. Only a note that says "at", "is with" or "are with" before the address gives one: a note without that lead
// ("Equal contribution", "Corresponding author") gives no address.
func (t *emailTyping) noteAddressBeside(note titleNote) {
	if !note.linked || !noteSymbolLabel.MatchString(note.label) {
		return
	}
	carriers, ok := t.binder.carriers(note.label)
	lead := strings.Trim(squeeze(withoutLeadingContactLabel(note.text)), " ,;.:")
	rest := noteAddressText(note.text)
	if !ok || len(carriers) == 0 || !printedNoteAddressLead.MatchString(lead) || !plainValue(rest) || printedNoteSentence.MatchString(rest) {
		return
	}
	for _, index := range carriers {
		affiliations := t.authors[index].Affiliations
		if slices.ContainsFunc(affiliations, func(value string) bool { return compact(value) == compact(rest) }) {
			continue
		}
		t.authors[index].Affiliations = append(slices.Clone(affiliations), rest)
		t.added = true
	}
}

// noteOwners are the authors a note belongs to: those whose names carry its label, else the one author its one e-mail
// is bound to; none when neither binds it.
func (t *emailTyping) noteOwners(note titleNote, bound []boundEmail) []int {
	if note.linked && (noteSymbolLabel.MatchString(note.label) || note.recorded && noteNumberLabel.MatchString(note.label)) {
		if carriers, ok := t.binder.carriers(note.label); ok {
			return carriers
		}
	}
	if len(bound) == 1 && bound[0].author >= 0 {
		return []int{bound[0].author}
	}
	return nil
}

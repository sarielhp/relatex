package frontmatter

import (
	"regexp"
	"slices"
	"strings"
)

// extractEmails takes the e-mail addresses out of a printed line (by their form, with the label before them) and
// returns the rest of the line trimmed of the punctuation they leave.
func extractEmails(line string) (string, []string) {
	emails := printedEmail.FindAllString(line, -1)
	rest := printedEmailLabel.ReplaceAllString(printedEmail.ReplaceAllString(line, " "), " ")
	// The braces of a printed list of whole addresses ("{ann@x.org, bob@y.org}") stay behind empty.
	if len(emails) > 0 {
		rest = printedEmptyList.ReplaceAllString(withoutLeadingContactLabel(rest), " ")
		// The period that closed a parenthesized address ("…, Germany (ann@x.org).", ifacconf) stays alone.
		rest = strings.TrimSuffix(squeeze(rest), " .")
		// The "and" between two addresses ("e-mails: ann@x.org and bob@y.org") is left alone: it belongs to no address.
		rest = printedEmailJoin.ReplaceAllString(strings.Trim(rest, " ,;"), "")
	}
	return strings.Trim(squeeze(rest), " ,;"), emails
}

// nameMark is one printed name and the labels of the marks printed after it.
type nameMark struct {
	name  string
	marks []string
}

var (
	// printedOrdinal is the author's place an IEEE template prints before the name: "1" and a raised "st".
	printedOrdinal = regexp.MustCompile(`(?:\A|\s)\d+` + markOpen + `(?:st|nd|rd|th)` + markClose)
	// printedGrade is an IEEE membership grade printed beside a name ("Member, IEEE", "IEEE Senior Member").
	printedGrade = regexp.MustCompile(`,?\s*\b(?:IEEE\s+` + gradeWords + `|` + gradeWords + `,?\s*IEEE)\b,?`)
	// printedTrailingSymbol is a run of note symbols at the end of a name.
	printedTrailingSymbol = regexp.MustCompile(`\s*([∗*⋆★✉†‡§¶‖]+)\z`)
	// printedMarkAfterComma is a mark set right after the comma that ends a name (revtex's superscriptaddress prints
	// "V. Pangon,¹ S. Nagy,²"): it belongs to the name before the comma, and so do the marks set right after it (mnras,
	// papers2/0390: "Thiago Ferreira,$^{1, 2}$\thanks{...}" prints "Thiago Ferreira,¹˒²★").
	printedMarkAfterComma = regexp.MustCompile(`,((?:` + markOpen + `[^` + markClose + `]*` + markClose + `)+)`)
	// printedTrailingJoin is the "and" a class prints between two affiliations of one author (revtex's groups).
	printedTrailingJoin = regexp.MustCompile(`(?:,?\s+and)+\z`)
	// printedMarkBeforeName is a mark after a letter, then space and a capital that opens the next name.
	printedMarkBeforeName = regexp.MustCompile(`(\pL\.?` + markOpen + `[^` + markClose + `]*` + markClose + `)(\s+\p{Lu})`)
)

const gradeWords = `(?:(?:Graduate\s+)?Student\s+|Senior\s+|Life\s+(?:Senior\s+)?)?(?:Member|Fellow)`

// printedInnerAnd is the & of a name, without a blank or a mark beside it (AT&T Research), and innerAnd what stands for it while a line is cut.
var printedInnerAnd = regexp.MustCompile(`(\pL)&(\pL)`)

const innerAnd = "\uE0F8"

// printedCorporateAnd is the and in the name of a body that stands alone (Arts and Humanities Research Council, Office of Science and
// Technology): what stands before it is no person's name, one word or words with "of".
var printedCorporateAnd = regexp.MustCompile(`\A(?i:the\s+)?(?:[\pL-]+|\pL[\pL ]*\s(?i:of|for)\s[\pL ]*\pL)\s(and|AND)\s[\pL ]*(?i:council|institute|society|foundation|` +
	`agency|commission|committee|association|ministry|department|laboratory|centre|center|office|technology|policy)\z`)

var corporateAnd = map[string]string{"and": "\uE0F9", "AND": "\uE0FA"}

var innerAnds = strings.NewReplacer(innerAnd, "&", "\uE0F9", "and", "\uE0FA", "AND")

// splitNames cuts the first line of an author entry into the names it prints, at ", ", " and ", " & " and "AND"; a
// suffix ("Jr.") stays with the name before it; an author's place ("1st") and an IEEE grade are not names.
func splitNames(line string) []nameMark {
	var names []nameMark
	line = printedGrade.ReplaceAllString(printedOrdinal.ReplaceAllString(line, " "), ",")
	line = printedMarkAfterComma.ReplaceAllString(line, "$1,")
	// A raised mark that ends a name and a name after it, apart only by space ("Koyo Hayashi∗ \quad Hiroshi Hirai†",
	// papers/0072): the mark closes the name before it, when every name so cut carries a mark (a mark before an
	// unmarked text may be a name's before its address on the same line).
	if cut := printedMarkBeforeName.ReplaceAllString(line, "${1},${2}"); cut != line && !slices.ContainsFunc(printedSeparator.Split(cut, -1),
		func(piece string) bool { return strings.TrimSpace(piece) != "" && !strings.Contains(piece, markOpen) }) {
		line = cut
	}
	line = printedInnerAnd.ReplaceAllString(line, "${1}"+innerAnd+"${2}")
	if at := printedCorporateAnd.FindStringSubmatchIndex(line); at != nil {
		line = line[:at[2]] + corporateAnd[line[at[2]:at[3]]] + line[at[3]:]
	}
	for _, piece := range printedSeparator.Split(line, -1) {
		name, marks := withoutMarks(innerAnds.Replace(piece))
		// A note symbol set on the line after a name ("Yu Zhang*") is a mark as much as a raised one.
		if symbols := printedTrailingSymbol.FindStringSubmatch(name); symbols != nil && len(symbols[0]) < len(name) {
			name, marks = strings.TrimSpace(name[:len(name)-len(symbols[0])]), append(marks, markLabels(symbols[1])...)
		}
		switch {
		case name == "" || printedConjunction.MatchString(name):
		case printedSuffix.MatchString(name) && len(names) > 0:
			names[len(names)-1].name += ", " + name
		default:
			names = append(names, nameMark{name: name, marks: marks})
		}
	}
	return names
}

// segment is one affiliation: the label of the mark that opened it ("" for none) and its printed text.
type segment struct {
	label, text string
	emails      []string
	// inline: the label is a note symbol printed at the text size before the address (printedLeadingSymbol)
	inline bool
	// tail is the punctuation the line printed after the text (a comma before the line it goes on in)
	tail string
	// named are the e-mails of the segment with the name printed in parentheses before each ("(Porta) ann@x.org"), nil
	// unless every e-mail of the segment has one
	named []namedEmail
}

// namedEmail is an e-mail with the name a line prints in parentheses before it.
type namedEmail struct{ name, email string }

// printedNameBeforeEmail is an e-mail preceded by an author's name in parentheses (amsart's \address{E-mail address:
// (Porta) a@x.org, (Shaul) b@y.org, papers6/0002).
var printedNameBeforeEmail = regexp.MustCompile(`\(([^()@]{2,80})\)\s*,?\s*((?:\{[^}]*\}|[\pL\pN._+-]+)@[\pL\pN-]+(?:\.[\pL\pN-]+)+)`)

// namesBeforeEmails are the e-mails of a line with the names printed before them; nil unless every e-mail has one.
func namesBeforeEmails(line string) []namedEmail {
	pairs := printedNameBeforeEmail.FindAllStringSubmatch(line, -1)
	if len(pairs) == 0 || len(pairs) != len(printedEmail.FindAllString(line, -1)) {
		return nil
	}
	named := make([]namedEmail, len(pairs))
	for at, pair := range pairs {
		named[at] = namedEmail{name: strings.TrimSpace(pair[1]), email: pair[2]}
	}
	return named
}

// emailsOf are the segment's e-mails for the author of that name: its own where every e-mail names one of the names,
// else all of them.
func (s segment) emailsOf(name string, names []nameMark) []string {
	if s.named == nil || !slices.ContainsFunc(s.named, func(pair namedEmail) bool { return namesAuthor(pair.name, name) }) {
		return s.emails
	}
	for _, pair := range s.named {
		if count := slices.IndexFunc(names, func(other nameMark) bool { return namesAuthor(pair.name, other.name) }); count < 0 {
			return s.emails
		}
	}
	var own []string
	for _, pair := range s.named {
		if namesAuthor(pair.name, name) {
			own = append(own, pair.email)
		}
	}
	return own
}

// printedWebAddress is a line of contacts alone: web addresses and e-mail addresses spelled with "[at]" (revtex's note
// "∗ davideproment[at]gmail.com; http://www.uea.ac.uk/~xne12yku/", papers/0226).
var printedWebAddress = regexp.MustCompile(`\A(?i:(?:url|homepage)\s*:?\s*)?` + webContact + `(?:\s*[;,]\s*` + webContact + `)*[.;,]?\z`)

// printedSpelledEmail is an e-mail address spelled with "[at]" or "(at)".
// printedLeadingWeb is the web address a note prints before the address it gives (revtex's \homepage then \altaffiliation:
// "URL: http://www.sas.upenn.edu/~soberman; 2056 Appletree Street, …", papers4/0882): no part of the address.
var printedLeadingWeb = regexp.MustCompile(`\A(?i:(?:url|homepage)\s*:?\s*)?(?:https?://|www\.)\S+?\s*[;,]\s+`)

var printedSpelledEmail = regexp.MustCompile(`\s*[\[(]at[\])]\s*`)

const webContact = `(?:(?:https?://|www\.)\S+?|[\pL\pN._+-]+\s*[\[(]at[\])]\s*[\pL\pN.-]+)`

// printedLeadingSymbol is a run of note symbols that opens a line, and the rest of it.
var printedLeadingSymbol = regexp.MustCompile(`\A([∗*⋆★✉†‡§¶‖]+)\s*(.*)\z`)

// affiliationSegments cut a line after the names at each mark that opens text.
func affiliationSegments(line string) []segment {
	var segments []segment
	last, label := 0, ""
	flush := func(end int) {
		raw := strings.TrimSpace(withoutMarkText(line[last:end]))
		named := namesBeforeEmails(raw)
		if named != nil {
			raw = printedNameBeforeEmail.ReplaceAllString(raw, "$2")
		}
		text, emails := extractEmails(raw)
		text = printedLeadingWeb.ReplaceAllString(text, "")
		text = strings.TrimRight(printedTrailingJoin.ReplaceAllString(text, ""), " ,;")
		tail := ""
		if len(emails) == 0 && strings.HasSuffix(raw, text+",") {
			tail = ","
		}
		// Contacts with an e-mail spelled "[at]" (papers/0226) are no affiliation (a web address alone: strayWebAddresses).
		if printedWebAddress.MatchString(text) && printedSpelledEmail.MatchString(text) {
			text = ""
		}
		// A note symbol printed at the text size before an address labels it as a raised one does ("*Department of Physics …
		// and †Department …", papers6/1495); so does one before e-mails alone, its contact label dropped ("*Correspondence
		// address: …", papers/0060).
		labelled, inline := label, false
		if symbols := printedLeadingSymbol.FindStringSubmatch(text); labelled == "" && symbols != nil && (symbols[2] != "" || len(emails) > 0) {
			labelled, text, inline = symbols[1], symbols[2], true
		}
		if text != "" || len(emails) > 0 {
			segments = append(segments, segment{label: labelled, text: text, emails: emails, inline: inline, tail: tail, named: named})
		}
	}
	for _, at := range markGroup.FindAllStringSubmatchIndex(line, -1) {
		flush(at[0])
		label, last = strings.ReplaceAll(line[at[2]:at[3]], markComma, ","), at[1]
	}
	flush(len(line))
	return segments
}

func withoutMarkText(line string) string {
	text, _ := withoutMarks(line)
	return text
}

// markText is a line as printed, the text of its marks kept.
func markText(line string) string {
	return strings.NewReplacer(markOpen, "", markClose, "", markComma, ",").Replace(line)
}

// linked is whether an affiliation's label names one of the author's marks (a segment without a label is shared).
func (s segment) linked(marks []string) bool {
	if s.label == "" {
		return true
	}
	labels := markLabels(s.label)
	// A note symbol beside a number or letter of an address ("1*", sn-jnl's corresponding address) notes it: only
	// the number or letter links.
	if named := slices.DeleteFunc(slices.Clone(labels), isNoteSymbol); len(named) > 0 {
		labels = named
	}
	// The asterisk typed as text and the raised star of a formula (\ast) are one note symbol.
	star := func(text string) string { return strings.ReplaceAll(text, "*", "∗") }
	for _, label := range labels {
		if slices.ContainsFunc(marks, func(mark string) bool { return star(mark) == star(label) }) {
			return true
		}
	}
	return false
}

func isNoteSymbol(label string) bool { return strings.ContainsAny(label, "∗*⋆✉†‡§¶‖") }

// dedupe drops the spans whose text lies inside another span's: a glyph is captured by every box around it (a table
// cell, then its paragraph), so the same words come back from the inner and the outer owner. The marks are not
// compared (a formula's box may be captured apart from the words); of two copies the one with the marks is kept. Two
// places of one paragraph are no copies: "Search" over "Beyond Search" is a title of two lines.
func dedupe(spans []roleSpan) []roleSpan {
	plain, keys := make([]string, len(spans)), make([]string, len(spans))
	for index, span := range spans {
		plain[index] = withoutMarkText(span.text)
		keys[index] = compact(plain[index])
	}
	var kept []roleSpan
	for index, span := range spans {
		inside := false
		for other, outer := range spans {
			a, b := keys[index], keys[other]
			longer := len(b) > len(a) || len(b) == len(a) && (len(outer.text) > len(span.text) || len(outer.text) == len(span.text) && other < index)
			if other != index && longer && strings.Contains(b, a) && !besideInOwner(span, outer) && wordBound(plain[index], plain[other]) {
				inside = true
				break
			}
		}
		if !inside {
			kept = append(kept, span)
		}
	}
	return kept
}

// besideInOwner: two spans that are apart in one owner's text.
func besideInOwner(a, b roleSpan) bool {
	return a.owner != 0 && a.owner == b.owner && len(a.text) != len(b.text) && (a.last < b.first || b.last < a.first)
}

// printedNoteLabel is the mark a note's body starts with (the author's note mark, repeated at the foot).
var printedNoteLabel = regexp.MustCompile(`\A([∗*⋆★✉†‡§¶‖•+]+|\d{1,2})\s*(.*)\z`)

// bindNoteEmails gives the e-mail addresses printed in the notes of the title (\thanks) to the authors whose note mark
// the note repeats; an unmarked note belongs to the only author, if there is one.
//

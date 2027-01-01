package frontmatter

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
)

// later lines, cut at the marks that open them, and the list roles' lines) and the e-mails printed there or in the
// names' own line. A single name takes every line; several take the lines their marks name and the unlabelled ones. A
// note of e-mails whose symbol no name here carries is returned apart: revtex sets the notes of all groups after the last.
func bindAuthors(lines, extra []string) ([]RoleAuthor, []segment) {
	lines = slices.DeleteFunc(slices.Clone(lines), isMarkLine)
	// A note set before the names (revtex typesets an \email note ahead of its group) is no names line.
	slices.SortStableFunc(lines, func(a, b string) int { return cmp.Compare(boolRank(isNoteLine(a)), boolRank(isNoteLine(b))) })
	lines = joinOpenNames(lines)
	var names []nameMark
	var shared []string
	var groups map[int]string // the collaboration each name belongs to, where its names line is followed by its label
	var own [][]string        // each name's own e-mails, where each name has a line of its own
	if lined, emails, count := nameLines(lines); count > 1 {
		names, own, lines = lined, emails, lines[count:]
	} else if len(lines) > 0 {
		text, emails := extractEmails(lines[0])
		shared, names, lines = emails, splitNames(text), lines[1:]
		names, lines, groups = continuedNames(names, lines)
	}
	if len(names) == 0 {
		names = []nameMark{{}}
	}
	lines = slices.Concat(lines, extra)
	lines = slices.DeleteFunc(lines, func(line string) bool { return isMarkLine(line) || isDateLine(line) })
	names = marksForLabels(names, lines)
	segments, notes := bindSegments(names, lines)
	authors := bindAuthorEntries(names, shared, own, groups, segments)
	return authors, notes
}

// joinOpenNames joins a names list that ends its line on a separator ("..., Minella Bezha," or "... and") to the
// line after it.
func joinOpenNames(lines []string) []string {
	for len(lines) > 1 && printedOpenList.MatchString(withoutMarkText(lines[0])) &&
		(len(splitNames(lines[0])) > 1 || printedOpenAnd.MatchString(withoutMarkText(lines[0])) && len(splitNames(lines[0])) == 1) {
		lines = slices.Concat([]string{lines[0] + " " + lines[1]}, lines[2:])
	}
	return lines
}

// bindSegments reads the address and note lines into the author entry's segments, returning the segments and the
// foreign notes (those whose symbol no name here carries).
func bindSegments(names []nameMark, lines []string) ([]segment, []segment) {
	var segments, notes []segment
	for _, line := range lines {
		for at, seg := range affiliationSegments(line) {
			seg = labelledSegment(seg, names)
			if at == 0 && continuesPrevious(segments, seg) {
				last := len(segments) - 1
				segments[last].text += segments[last].tail + " " + seg.text
				segments[last].tail = seg.tail
				segments[last].emails = append(segments[last].emails, seg.emails...)
				continue
			}
			if seg.foreignNote(names) {
				notes = append(notes, seg)
			} else {
				segments = append(segments, seg)
			}
		}
	}
	return segments, notes
}

// labelledSegment drops the label of an inline address that no name here carries.
func labelledSegment(seg segment, names []nameMark) segment {
	if seg.inline && !slices.ContainsFunc(names, func(name nameMark) bool { return seg.linked(name.marks) }) {
		seg.label = ""
	}
	return seg
}

// continuesPrevious is whether a line that opens with no mark after a labelled address goes on with it (elsarticle's
// "b School of …," then "21 Nanyang Link, Singapore"); a note's symbol labels no address that goes on.
func continuesPrevious(segments []segment, seg segment) bool {
	if len(segments) == 0 || seg.label != "" || seg.text == "" {
		return false
	}
	last := segments[len(segments)-1]
	return last.label != "" && last.text != "" && !printedNoteSymbols.MatchString(strings.ReplaceAll(last.label, ",", ""))
}

// bindAuthorEntries makes one author for each name, giving it the segments it owns, then binds the shared e-mails
// by name and keeps the segments no author claimed.
func bindAuthorEntries(names []nameMark, shared []string, own [][]string, groups map[int]string, segments []segment) []RoleAuthor {
	owners := nameOwners(segments, names)
	claimed := make([]bool, len(segments))
	authors := make([]RoleAuthor, 0, len(names))
	for index := range names {
		authors = append(authors, bindAuthor(index, names, shared, own, groups, owners, segments, claimed))
	}
	emailsByName(authors)
	keepUnclaimed(authors, segments, claimed)
	return authors
}

// bindAuthor makes one author entry from the segments it owns, marking them claimed.
func bindAuthor(index int, names []nameMark, shared []string, own [][]string, groups map[int]string, owners []int, segments []segment, claimed []bool) RoleAuthor {
	name := names[index]
	author := RoleAuthor{Name: name.name, Marks: name.marks, Affiliations: []string{}, Emails: slices.Clone(shared)}
	if shared == nil {
		author.Emails = []string{}
	}
	if own != nil {
		author.Emails = slices.Clone(own[index])
	}
	for at, seg := range segments {
		if len(names) > 1 && !seg.linked(name.marks) || owners != nil && owners[at] >= 0 && owners[at] != index {
			continue
		}
		claimed[at] = true
		if seg.text != "" {
			author.Affiliations = append(author.Affiliations, seg.text)
		}
		author.Emails = append(author.Emails, seg.emailsOf(name.name, names)...)
	}
	author.Affiliations = withGroup(author.Affiliations, groups[index])
	return author
}

// withGroup puts the collaboration an author's names line is labelled with after the author's affiliations.
func withGroup(affiliations []string, group string) []string {
	if group == "" {
		return affiliations
	}
	return append(affiliations, group)
}

// groupLine is a collaboration's own line between name lists ("(MOA Collaboration)"): the group's label, no name and no
// address.
var groupLine = regexp.MustCompile(`\A\([^()]*\b(?:Collaboration|Consortium|Team)\)\z`)

// continuedNames are the names of an author entry that goes on in later lines (aastex5: \author{D. Suzuki^1, ... \\ F. Abe^5,
// ... \\ (MOA Collaboration) \\ M.K. Szymański^2, ...}, papers/0141): a line that opens with no mark and holds two names or
// more, each with a mark, goes on with the names, and a collaboration's own line is its label. The lines left are the
// affiliations.
func continuedNames(names []nameMark, lines []string) ([]nameMark, []string, map[int]string) {
	if len(names) < 2 || slices.ContainsFunc(names, func(name nameMark) bool { return len(name.marks) == 0 }) {
		return names, lines, nil
	}
	groups, from := map[int]string{}, 0
	for len(lines) > 0 {
		line := lines[0]
		if label := strings.TrimSpace(line); groupLine.MatchString(label) {
			for at := from; at < len(names); at++ {
				groups[at] = label
			}
			lines = lines[1:]
			continue
		}
		text, emails := extractEmails(line)
		more := splitNames(text)
		if len(emails) > 0 || strings.HasPrefix(strings.TrimSpace(line), markOpen) || len(more) < 2 ||
			slices.ContainsFunc(more, func(name nameMark) bool { return len(name.marks) == 0 || len(strings.Fields(name.name)) > maxNameWords }) {
			break
		}
		from, names, lines = len(names), append(names, more...), lines[1:]
	}
	return names, lines, groups
}

// linkBesideName is a web address or an ORCID number printed behind a name on its line.
var linkBesideName = regexp.MustCompile(`\s+https?://\S+|\d{4}-\d{4}-\d{4}-\d{3}[\dX]`)

// maxNameWords is the most words a name set on a line of its own has.
const maxNameWords = 5

// nameLines are the names of an author block that sets one name per line, each followed by its mark and perhaps its
// own e-mail (papers/0098, ieeecolor: "Kazi Rafat¹ (kazi.meem@…)," then "Md. Ismail Hossain¹ (…)," …, then the
// labelled addresses): the leading lines that print one short name with a mark and open with no mark, with each
// line's e-mails, and how many lines they are.
func nameLines(lines []string) ([]nameMark, [][]string, int) {
	var names []nameMark
	var emails [][]string
	for _, line := range lines {
		if at := markGroup.FindStringIndex(line); at == nil || strings.TrimSpace(line[:at[0]]) == "" {
			break
		}
		text, found := extractEmails(line)
		split := splitNames(text)
		if len(split) != 1 || len(split[0].marks) == 0 || len(strings.Fields(split[0].name)) > maxNameWords {
			break
		}
		names, emails = append(names, split[0]), append(emails, found)
	}
	return names, emails, len(names)
}

// emailsByName binds a line of e-mails every name of an entry shares ("Emails: a@x, b@y, …", spconf papers2/0233), one for
// each, by the names the addresses spell. Its order tells nothing: the line's names may be no names (papers3/0559 reads an
// institute as the second one). Without an address that spells a name the list stays shared.
func emailsByName(authors []RoleAuthor) {
	if !sharesList(authors) {
		return
	}
	owners := spelledOwners(authors[0].Emails, authorNames(authors))
	if slices.ContainsFunc(owners, func(owner int) bool { return owner >= 0 }) {
		dealShared(authors, owners)
	}
}

// printedNoteSymbols is the mark of a note: note symbols, or AIP's letter "a)" (numbers label affiliations).
var printedNoteSymbols = regexp.MustCompile(`\A(?:[∗*⋆★✉†‡§¶‖]+|[a-z]\))\z`)

// isNoteLine is whether a line is a note giving e-mails: it opens with a mark of note symbols.
func isNoteLine(line string) bool {
	at := markGroup.FindStringSubmatchIndex(line)
	if at == nil || strings.TrimSpace(line[:at[0]]) != "" {
		return false
	}
	_, emails := extractEmails(withoutMarkText(line))
	return len(emails) > 0 && printedNoteSymbols.MatchString(strings.ReplaceAll(markText(line[at[2]:at[3]]), ",", ""))
}

func boolRank(value bool) int {
	if value {
		return 1
	}
	return 0
}

// foreignNote is whether a segment is a note marked by a symbol none of the names carries (e-mails, \thanks, or \altaffiliation).
func (s segment) foreignNote(names []nameMark) bool {
	if (s.text == "" && len(s.emails) == 0) || !printedNoteSymbols.MatchString(strings.ReplaceAll(s.label, ",", "")) {
		return false
	}
	return !slices.ContainsFunc(names, func(name nameMark) bool { return s.linked(name.marks) })
}

// foreignNotes are the notes one author entry set apart, with the authors that entry made (from, to).
type foreignNotes struct {
	notes    []segment
	from, to int
}

// bindForeignNotes gives the e-mails and note text of the notes set apart from their authors to the authors carrying their symbol;
// when no author carries the symbol, its e-mails go back to its own entry and its text is kept as Unclaimed.
func bindForeignNotes(authors []RoleAuthor, entries []foreignNotes) {
	for _, entry := range entries {
		for _, note := range entry.notes {
			applyForeignNote(authors, note, entry.from, entry.to)
		}
	}
}

func applyForeignNote(authors []RoleAuthor, note segment, from, to int) {
	owners := 0
	for index := range authors {
		if note.linked(authors[index].Marks) {
			appendForeignNote(&authors[index], note)
			owners++
		}
	}
	if owners > 0 {
		return
	}
	if note.text != "" && from < to {
		authors[from].Unclaimed = append(authors[from].Unclaimed, note.text)
	}
	for index := from; index < to; index++ {
		authors[index].Emails = append(authors[index].Emails, note.emails...)
	}
}

func appendForeignNote(author *RoleAuthor, note segment) {
	if note.text != "" {
		author.Affiliations = append(author.Affiliations, note.text)
	}
	author.Emails = append(author.Emails, note.emails...)
}

// joinNameLines makes the names lines of an author block whose addresses are another role (acmart: one name per line,
// then the e-mails) one line of names; the e-mail lines follow.
func joinNameLines(lines []string) []string {
	var names, rest []string
	for _, line := range slices.DeleteFunc(slices.Clone(lines), isMarkLine) {
		// An ORCID link beside the name (melba.sty, papers/0161) is no part of it.
		if name := strings.TrimSpace(linkBesideName.ReplaceAllString(line, " ")); name != "" {
			line = name
		}
		// The "and" a style prints before the next author opens their group.
		line = strings.TrimPrefix(line, "and ")
		if text, _ := extractEmails(withoutMarkText(line)); text == "" {
			rest = append(rest, line)
		} else {
			names = append(names, line)
		}
	}
	if len(names) == 0 {
		return rest
	}
	return slices.Concat([]string{strings.Join(names, ", ")}, rest)
}

// openSharedList writes out the brace list every name of an entry holds, {ann,bob}@example.edu, when it has one address per name.
func openSharedList(authors []RoleAuthor) {
	if len(authors) < 2 || len(authors[0].Emails) != 1 {
		return
	}
	list := printedBraceList.FindStringSubmatch(authors[0].Emails[0])
	if list == nil || slices.ContainsFunc(authors, func(author RoleAuthor) bool { return !slices.Equal(author.Emails, authors[0].Emails) }) {
		return
	}
	if emails := expandBraces(list[1], list[2]); len(emails) == len(authors) {
		for at := range authors {
			authors[at].Emails = slices.Clone(emails)
		}
	}
}

// emailsInOrder gives the e-mails a block printed one to each of its names, when it printed one per name: in order, unless
// the addresses spell the names in another one (listOwners).
func emailsInOrder(authors []RoleAuthor) {
	openSharedList(authors)
	if sharesList(authors) {
		dealShared(authors, listOwners(authors[0].Emails, authorNames(authors)))
	}
}

// countingCopies drops the lines of a block's counting copy: llncs (and svjour) set the authors in a box of their own
// first, to count them, where \and prints nothing. When a line prints the text of a later, longer line of another
// owner without its separators, the block was set twice, and every line with a later copy is dropped.
func countingCopies(spans []roleSpan) []roleSpan {
	bare := func(text string) string {
		return compact(printedSeparator.ReplaceAllString(withoutMarkText(text), " "))
	}
	later := func(span roleSpan, longer bool) bool {
		key := bare(span.text)
		return key != "" && slices.ContainsFunc(spans, func(other roleSpan) bool {
			return other.owner > span.owner && bare(other.text) == key &&
				(!longer || len(compact(withoutMarkText(other.text))) > len(compact(withoutMarkText(span.text))))
		})
	}
	if !slices.ContainsFunc(spans, func(span roleSpan) bool { return later(span, true) }) {
		return spans
	}
	return slices.DeleteFunc(slices.Clone(spans), func(span roleSpan) bool { return later(span, false) })
}

// headCopyLetters is the most letters a box that copies the head of a line holds.
const headCopyLetters = 3

// headCopies drops the boxes that hold only the first letters of the next line of another owner: the affiliation lists
// of jheppub and PoS capture each item's first two letters in boxes of their own ("PS" before "PSI Center for Neutron…",
// papers6/1437), which would otherwise read as a line of the address before.
func headCopies(spans []roleSpan) []roleSpan {
	var kept []roleSpan
	for at, span := range spans {
		head := compact(withoutMarkText(span.text))
		next := slices.IndexFunc(spans[at+1:], func(other roleSpan) bool {
			return other.owner != span.owner && !isMarkLine(other.text) && compact(withoutMarkText(other.text)) != head
		})
		if head != "" && len([]rune(head)) <= headCopyLetters && next >= 0 && !isMarkLine(span.text) &&
			strings.HasPrefix(compact(withoutMarkText(spans[at+1+next].text)), head) {
			continue
		}
		kept = append(kept, span)
	}
	return kept
}

// markedCopyOf is whether a span without marks prints the same text as a span of another owner that has them.
func markedCopyOf(span roleSpan, spans []roleSpan) bool {
	text, marks := withoutMarks(span.text)
	if len(marks) > 0 {
		return false
	}
	return slices.ContainsFunc(spans, func(other roleSpan) bool {
		otherText, otherMarks := withoutMarks(other.text)
		return other.owner != span.owner && len(otherMarks) > 0 && compact(otherText) == compact(text)
	})
}

package frontmatter

import "slices"

// switchedTap is how the addresses of an author block set by switches are tapped (jmlr2e's \addr, the old ACM classes' \affaddr; decision 290):
// its authors stand in groups, and the instance of a role is its group.
const switchedTap = "switch"

// joinBehind looks at the groups begun by what stands behind an e-mail of an old ACM class (S.left in relatex-role-switches.lua). One with a name
// and an address or an e-mail is the next author's. One without a name has more of the author's before it, and goes to that group. The text of one with
// neither address nor e-mail (a web page, a telephone number) is nobody's: it is returned by the group.
func joinBehind(spans map[string][]roleSpan, address *RoleFact) map[int64][]string {
	nobodys := map[int64][]string{}
	for _, group := range address.Behind {
		in := func(span roleSpan) bool { return span.inst == group }
		named := slices.ContainsFunc(spans["authors"], func(span roleSpan) bool { return in(span) && !isMarkLine(span.text) })
		owned := slices.ContainsFunc(spans["address"], in) || slices.ContainsFunc(spans["email"], in)
		switch {
		case named && !owned:
			nobodys[group] = byInstance(spans["authors"])[group]
			spans["authors"] = slices.DeleteFunc(slices.Clone(spans["authors"]), in)
		case !named && owned:
			joinGroup(spans, address, group)
		}
	}
	return nobodys
}

// joinGroup gives the addresses and e-mails of a group to the last group before it that has a name, or that an \alignauthor opened.
func joinGroup(spans map[string][]roleSpan, address *RoleFact, group int64) {
	into := group - 1
	for slices.Contains(address.Behind, into) && !slices.ContainsFunc(spans["authors"], func(span roleSpan) bool { return span.inst == into }) {
		into--
	}
	for _, role := range []string{"address", "email"} {
		spans[role] = slices.Clone(spans[role])
		for at := range spans[role] {
			if spans[role][at].inst == group {
				spans[role][at].inst = into
			}
		}
	}
	if slices.Contains(address.Beside, group) {
		address.Beside = append(slices.Clone(address.Beside), into)
	}
}

// leaveUnclaimed keeps lines that are nobody's with the last author before them, whose alert quotes them: those, and the addresses of a group
// without a name that an \AND or an \alignauthor opened (an address that all the authors share, or the last one's).
func leaveUnclaimed(authors []RoleAuthor, lines []string) []RoleAuthor {
	if len(authors) > 0 {
		last := &authors[len(authors)-1]
		last.Unclaimed = append(last.Unclaimed, lines...)
	}
	return authors
}

// bindMarksAcross gives an author the addresses of the other groups that one of their marks labels where none of their own group has it
// ("Bob Writer^{1,2}" over "²Two University", ¹ under the author before). entries are the groups' places in authors, addresses their lines.
func bindMarksAcross(authors []RoleAuthor, entries []foreignNotes, addresses map[int64][]string) {
	segments := make([][]segment, len(entries))
	for at := range entries {
		for _, line := range addresses[int64(at)+1] {
			segments[at] = append(segments[at], affiliationSegments(line)...)
		}
	}
	for at, entry := range entries {
		for index := entry.from; index < entry.to; index++ {
			author := &authors[index]
			marks := slices.DeleteFunc(slices.Clone(author.Marks), func(mark string) bool {
				return isNoteSymbol(mark) || len(labelledBy(segments[at], mark)) > 0
			})
			author.Affiliations = slices.Concat(labelledIn(segments[:at], marks), author.Affiliations, labelledIn(segments[at+1:], marks))
		}
	}
}

// labelledIn are the addresses of the groups that the marks label, mark by mark.
func labelledIn(groups [][]segment, marks []string) []string {
	var found []string
	for _, mark := range marks {
		for _, segments := range groups {
			found = append(found, labelledBy(segments, mark)...)
		}
	}
	return found
}

// labelledBy are the addresses a mark labels.
func labelledBy(segments []segment, mark string) []string {
	var found []string
	for _, seg := range segments {
		if seg.label != "" && seg.text != "" && seg.linked([]string{mark}) {
			found = append(found, seg.text)
		}
	}
	return found
}

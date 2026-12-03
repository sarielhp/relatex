package frontmatter

import (
	"regexp"
	"slices"
	"strings"
)

// marksForLabels are the names' marks read against the labels of the addresses printed after them: a run of letters is one
// label where an address is labelled by such a run, and single letters otherwise.
func marksForLabels(names []nameMark, lines []string) []nameMark {
	if printsLetterRunLabels(lines) {
		return names
	}
	return singleLetterMarks(names)
}

// printedLetterRun is a label of two letters or more ("aa", KM3NeT's twenty-seventh address, papers4/0971).
var printedLetterRun = regexp.MustCompile(`\A\pL{2,}\z`)

// printsLetterRunLabels is whether an address of these lines is labelled by a run of letters: the page then spells its
// labels a, …, z, aa, ab, … and a name's mark "aa" is one label. Without such an address a run of letters in a name's
// mark ("ab") is the labels a and b.
func printsLetterRunLabels(lines []string) bool {
	for _, line := range lines {
		for _, seg := range affiliationSegments(line) {
			if printedLetterRun.MatchString(strings.TrimSpace(seg.label)) {
				return true
			}
		}
	}
	return false
}

// singleLetterMarks cuts each run of letters in the names' marks into single letters.
func singleLetterMarks(names []nameMark) []nameMark {
	out := slices.Clone(names)
	for at, name := range out {
		var marks []string
		for _, mark := range name.marks {
			if printedLetterRun.MatchString(mark) {
				marks = append(marks, strings.Split(mark, "")...)
				continue
			}
			marks = append(marks, mark)
		}
		out[at].marks = marks
	}
	return out
}

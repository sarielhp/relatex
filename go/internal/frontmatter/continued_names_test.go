package frontmatter

import (
	"slices"
	"testing"
)

// aastex5 sets one \author as several name lines, the collaborations' labels between them (papers/0141): every line of
// marked names is names, a collaboration's own line is no affiliation, and the marks still bind the affiliations.
func TestBindAuthorsContinuesNamesInLaterLines(t *testing.T) {
	mark := func(text string) string { return markOpen + text + markClose }
	lines := []string{
		"D. Suzuki" + mark("1") + ", A. Udalski" + mark("2") + ", T. Sumi" + mark("1"),
		"F. Abe" + mark("5") + ", C. Botzler" + mark("6") + ", and P.C.M. Yock" + mark("6"),
		"(MOA Collaboration)",
		"M.K. Szymański" + mark("2") + ", and Ł. Wyrzykowski" + mark("2"),
		"(OGLE Collaboration)",
	}
	extra := []string{mark("1") + "Osaka University", mark("2") + "Warsaw University Observatory", mark("5") + "Nagoya University",
		mark("6") + "University of Auckland"}
	authors, _ := bindAuthors(lines, extra)
	names := []string{}
	for _, author := range authors {
		names = append(names, author.Name)
	}
	want := []string{"D. Suzuki", "A. Udalski", "T. Sumi", "F. Abe", "C. Botzler", "P.C.M. Yock", "M.K. Szymański", "Ł. Wyrzykowski"}
	if !slices.Equal(names, want) {
		t.Fatalf("names %q, want %q", names, want)
	}
	if !slices.Equal(authors[3].Affiliations, []string{"Nagoya University", "(MOA Collaboration)"}) || !slices.Equal(authors[7].Affiliations, []string{"Warsaw University Observatory", "(OGLE Collaboration)"}) {
		t.Errorf("affiliations %q, %q", authors[3].Affiliations, authors[7].Affiliations)
	}
	// An address line that opens with its mark is never a continuation.
	alone, _ := bindAuthors([]string{"A. One" + mark("1") + ", B. Two" + mark("2"), mark("1") + "Dept. X, " + mark("2") + "Dept. Y"}, nil)
	if len(alone) != 2 {
		t.Errorf("authors %+v", alone)
	}
}

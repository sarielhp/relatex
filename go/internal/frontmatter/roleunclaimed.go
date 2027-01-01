package frontmatter

import (
	"regexp"
	"slices"
)

// printedAllAuthors opens an IEEE note that says where all the authors are: "The authors are with …" (papers5/1297, 1377).
var printedAllAuthors = regexp.MustCompile(`(?i)\Athe\s+authors\s+are\s+with\s`)

// keepUnclaimed sets, on the first of several authors, the address lines no name claimed (RoleAuthor.Unclaimed).
func keepUnclaimed(authors []RoleAuthor, segments []segment, claimed []bool) {
	if len(authors) < 2 {
		return
	}
	for at, seg := range segments {
		if !claimed[at] && seg.text != "" {
			authors[0].Unclaimed = append(authors[0].Unclaimed, seg.text)
		}
	}
}

// disownBeside leaves the addresses of several names of one group without an owner where they stand side by side ("School of
// Computing    Two University" under "Ann Author    Bob Writer"): nothing but their places on the page tells whose is whose.
func disownBeside(authors []RoleAuthor) {
	if len(authors) < 2 {
		return
	}
	for _, author := range authors {
		for _, line := range author.Affiliations {
			if !slices.Contains(authors[0].Unclaimed, line) {
				authors[0].Unclaimed = append(authors[0].Unclaimed, line)
			}
		}
	}
	for at := range authors {
		authors[at].Affiliations = []string{}
	}
}

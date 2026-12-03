package frontmatter

import "regexp"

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

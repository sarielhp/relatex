package papersource

import (
	"testing"

	"github.com/sarielhp/relatex/internal/frontmatter"
)

func TestRecordable(t *testing.T) {
	cases := []struct {
		name       string
		title      string
		authors    []frontmatter.FrontAuthor
		unobserved []string
		none       bool
		want       bool
	}{
		{
			name:    "no title with author",
			title:   "",
			authors: []frontmatter.FrontAuthor{{Name: "A"}},
			want:    false,
		},
		{
			name:    "title and author",
			title:   "T",
			authors: []frontmatter.FrontAuthor{{Name: "A"}},
			want:    true,
		},
		{
			name:  "title without authors",
			title: "T",
			want:  false,
		},
		{
			name:  "title of a paper that names no author",
			title: "T",
			none:  true,
			want:  true,
		},
		{
			name:       "title with declared lost authors",
			title:      "T",
			unobserved: []string{"authors: the article profile's authors role printed no name"},
			want:       true,
		},
		{
			name:       "title with undeclared author loss",
			title:      "T",
			unobserved: []string{`authors: "Ann" is printed in small caps and the typed names do not hold it, so its own case is not observed`},
			want:       false,
		},
		{
			name:       "no title with declared lost authors",
			title:      "",
			unobserved: []string{"authors: the article profile's authors role printed no name"},
			want:       false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := recordable(tc.title, frontmatter.RoleRecord{Authors: tc.authors, Unobserved: tc.unobserved, NoAuthors: tc.none}); got != tc.want {
				t.Errorf("recordable(%q, %v, %v) = %v, want %v", tc.title, tc.authors, tc.unobserved, got, tc.want)
			}
		})
	}
}

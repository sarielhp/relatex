package a11ylint

import "testing"

func TestLinkItemsLabels(t *testing.T) {
	const missing = "the link has no visible text"
	const vagueFix = `a text naming the target (\href{…}{the dataset on Zenodo})`
	cases := []struct {
		name    string
		source  string
		line    int
		message string
	}{
		{
			name:    "empty label is not introduced away",
			source:  "The code is available at\n\\href{https://example.com}{}.\n",
			line:    2,
			message: missing,
		},
		{"whitespace only", "\\href{https://example.com}{   }\n", 1, missing},
		{"combining and format only", "\\href{https://example.com}{\u0301\u200b}\n", 1, missing},
		{"braille blank only", "\\href{https://example.com}{\u2800}\n", 1, missing},
		{"tilde only", "\\href{https://example.com}{~}\n", 1, missing},
		{
			name:    "repeated whitespace in vague label",
			source:  "\\href{https://example.com}{Click   Here}\n",
			line:    1,
			message: `the link text "click here" does not say where the link goes`,
		},
		{
			name:    "nonbreaking tilde in vague label",
			source:  "\\href{https://example.com}{read~more}\n",
			line:    1,
			message: `the link text "read more" does not say where the link goes`,
		},
		{
			name:    "bare address without introduction",
			source:  "See \\href{https://example.com}{https://example.com}.\n",
			line:    1,
			message: `the link text "https://example.com" does not say where the link goes`,
		},
		{"other scripts", "\\href{https://example.com}{数据集}\n\\href{https://example.com}{документация}\n", 0, ""},
		{"symbol", "\\href{https://example.com}{→}\n", 0, ""},
		{"introduced url", "The code is available at \\href{https://example.com}{https://example.com}.\n", 0, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := linkItems(newFile("main.tex", tc.source))
			if tc.message == "" {
				if len(got) != 0 {
					t.Fatalf("got %d items, want none: %+v", len(got), got)
				}
				return
			}
			if len(got) != 1 {
				t.Fatalf("got %d items, want one: %+v", len(got), got)
			}
			item := got[0]
			wantFix := vagueFix
			if tc.message == missing {
				wantFix = `give the link a label that names its target (\href{…}{the dataset on Zenodo})`
			}
			if item.Kind != "link" || item.File != "main.tex" || item.Line != tc.line ||
				item.Message != tc.message || item.Fix != wantFix {
				t.Errorf("item = %+v, want Kind=link File=main.tex Line=%d Message=%q Fix=%q",
					item, tc.line, tc.message, wantFix)
			}
		})
	}
}

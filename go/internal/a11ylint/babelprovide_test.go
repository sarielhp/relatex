package a11ylint

import "testing"

func TestLanguageItemsBabelProvideMain(t *testing.T) {
	tests := []struct {
		name         string
		declarations string
		wantItems    int
	}{
		{
			name:         "main=false is not a main declaration",
			declarations: `\babelprovide[import,main=false]{french}`,
			wantItems:    1,
		},
		{
			name:         "other=main is not a main declaration",
			declarations: `\babelprovide[import,other=main]{french}`,
			wantItems:    1,
		},
		{
			name:         "domain is not a main declaration",
			declarations: `\babelprovide[domain]{french}`,
			wantItems:    1,
		},
		{
			name:         "nested main value is not a main declaration",
			declarations: `\babelprovide[import,other={main}]{french}`,
			wantItems:    1,
		},
		{
			name:         "main without a language is not a declaration",
			declarations: `\babelprovide[main]{}`,
			wantItems:    1,
		},
		{
			name:         "exact main option after import",
			declarations: `\babelprovide[import,main]{french}`,
			wantItems:    0,
		},
		{
			name:         "exact main option before import with space",
			declarations: `\babelprovide[main, import]{french}`,
			wantItems:    0,
		},
		{
			name:         "exact main=true option",
			declarations: `\babelprovide[main=true]{french}`,
			wantItems:    0,
		},
		{
			name:         "later real main declaration",
			declarations: `\babelprovide[import,main=false]{french}` + "\n" + `\babelprovide[main]{german}`,
			wantItems:    0,
		},
		{name: "empty assignment", declarations: `\babelprovide[main=]{french}`, wantItems: 1},
		{name: "empty braces", declarations: `\babelprovide[main={}]{french}`, wantItems: 1},
		{name: "spaced option", declarations: `\babelprovide[import, main = true]{french}`, wantItems: 0},
		{name: "nested commas", declarations: `\babelprovide[other={a,main,b}]{french}`, wantItems: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			source := `\documentclass{article}` + "\n" + tt.declarations + "\n" + `\begin{document}Text\end{document}`
			items := languageItems([]*File{newFile("main.tex", source)})
			if got := len(items); got != tt.wantItems {
				t.Fatalf("languageItems() returned %d items, want %d", got, tt.wantItems)
			}
		})
	}
}

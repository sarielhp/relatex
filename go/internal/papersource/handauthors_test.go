package papersource

import (
	"slices"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/frontpage"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

func namedBy(blocks ...map[string]any) *paperdoc.Document {
	document := handSet(append([]map[string]any{boldLine("center", "The Title of It")}, blocks...)...)
	document.Frontmatter = &frontpage.Frontmatter{TitleBlocks: []string{"b0"}}
	return document
}

// papers2/0344 and thirteen others print their names under the title and declare none; the EPUB named nobody.
func TestAuthorsSetByHand(t *testing.T) {
	raised := func() map[string]any {
		span := setText(smallType, "R", "1,2")
		span["script"] = "super"
		return span
	}
	words := func(text string) map[string]any { return setText(smallType, "R", text) }
	one := func(text string) map[string]any { return setBlock("paragraph", words(text)) }
	note := map[string]any{"type": "note_reference", "text": "1"}
	small := setBlock("paragraph", setText(smallType/2, "R", "Notre Dame"))
	for name, test := range map[string]struct {
		blocks []map[string]any
		want   string
	}{
		"raised marks":        {[]map[string]any{setBlock("paragraph", words("Ada B. Lovelace"), raised(), words(" and Luigi de Menabrea"), raised())}, "Ada B. Lovelace; Luigi de Menabrea"},
		"notes":               {[]map[string]any{setBlock("paragraph", words("Ada\u00a0Lovelace"), note, words("  and  Bo Berg"), note)}, "Ada Lovelace; Bo Berg"},
		"an ampersand":        {[]map[string]any{one("Chen-Te Ma & S. Profumo")}, "Chen-Te Ma; S. Profumo"},
		"several lines":       {[]map[string]any{one("Ada Lovelace, Bo Berg"), one("A University"), one("Cy Dahl"), small}, "Ada Lovelace; Bo Berg; Cy Dahl"},
		"a long list":         {[]map[string]any{one(strings.Repeat("Ada Lovelace, ", 8) + "Bo Berg")}, strings.Repeat("Ada Lovelace; ", 8) + "Bo Berg"},
		"one with a mark":     {[]map[string]any{setBlock("paragraph", words("Ada Lovelace"), note)}, "Ada Lovelace"},
		"one with a place":    {[]map[string]any{one("Ada Lovelace"), one("Institute of Engines")}, "Ada Lovelace"},
		"one alone":           {[]map[string]any{one("Quantum Gravity")}, ""},
		"one word":            {[]map[string]any{one("Ada"), one("Institute of Engines")}, ""},
		"a place":             {[]map[string]any{one("University Press, New York")}, ""},
		"a date":              {[]map[string]any{one("Ada Lovelace, London 1843")}, ""},
		"a subtitle":          {[]map[string]any{one("Ada Lovelace, On Engines")}, ""},
		"a mark in front":     {[]map[string]any{setBlock("paragraph", raised(), words("Ada Lovelace, Bo Berg"))}, ""},
		"behind a heading":    {[]map[string]any{setBlock("heading", words("Aim")), one("Ada Lovelace, Bo Berg")}, ""},
		"behind the abstract": {[]map[string]any{one("Abstract"), one("Ada Lovelace, Bo Berg")}, ""},
	} {
		if got := strings.Join(authorsByHand(namedBy(test.blocks...)), "; "); got != test.want {
			t.Errorf("%s: %q, want %q", name, got, test.want)
		}
	}
}

func TestDeclaredAuthorsAreNotInferred(t *testing.T) {
	line := setBlock("paragraph", setText(smallType, "R", "Ada Lovelace, Bo Berg"))
	document := namedBy(line)
	(&Source{}).inferAuthors(document)
	want := []string{"Ada Lovelace", "Bo Berg"}
	if got := paperdoc.FromMap(document.Map()).InferredAuthors(); !slices.Equal(got, want) {
		t.Errorf("read back: %v", got)
	}
	document = namedBy(line)
	document.Extra = map[string]any{"frontmatter": map[string]any{"authors": []any{map[string]any{"name": "Ada Lovelace"}}}}
	if got := authorsByHand(document); got != nil {
		t.Errorf("declared: %v", got)
	}
	untitled := handSet(line)
	if got := authorsByHand(untitled); got != nil {
		t.Errorf("no title: %v", got)
	}
}

package pagesetup

import (
	"fmt"
	"strings"
	"testing"
)

// furnWordHeadPages is count pages of body text under the head line of each page's words.
func furnWordHeadPages(count int, head func(page int) []string) []LayoutPage {
	pages := []LayoutPage{}
	for page := 1; page <= count; page++ {
		pages = append(pages, furnPageOf(append(furnBodyLines(100, 40), furnWords(50, 54, head(page)...))))
	}
	return pages
}

func TestCountedFolioInsideItsLine(t *testing.T) {
	cases := []struct {
		name string
		head func(page int) []string
		want string
	}{
		{"joined to a prefix", func(page int) []string { return []string{fmt.Sprintf("CSCW346:%d", page), "Authors"} },
			"[CSCW346:#context counter(page).display() Authors]"},
		{"between other words", func(page int) []string {
			return []string{"Astr.", "(0000)", "000:", "Page", fmt.Sprint(page), "of", "1", "x"}
		}, "[Astr. (0000) 000: Page #context counter(page).display() of #context counter(page).final().first() x]"},
		{"a number after another word is no total", func(page int) []string {
			return []string{"Notes,", "page", fmt.Sprint(page), "Chapter", "2", "x"}
		}, "[Notes, page #context counter(page).display() Chapter 2 x]"},
	}
	for _, c := range cases {
		if got := furnitureFromPages(furnWordHeadPages(7, c.head), furnSetup(), nil, 0).bandExpr("head"); !strings.Contains(got, c.want) {
			t.Errorf("%s: head expr = %s, want %s", c.name, got, c.want)
		}
	}
}

// A number that does not rise with the pages is no folio, and neither is one whose line changes with it.
func TestCountedWordNeedsTheSameLine(t *testing.T) {
	for name, head := range map[string]func(page int) []string{
		"every second page": func(page int) []string { return []string{"Part", "A", "sheet", fmt.Sprint(3 * page), "of", "all"} },
		"other words": func(page int) []string {
			return []string{"Part", strings.Repeat("x", page), "sheet", fmt.Sprint(page), "of", "all"}
		},
	} {
		if got := furnitureFromPages(furnWordHeadPages(7, head), furnSetup(), nil, 0).bandExpr("head"); strings.Contains(got, "counter") {
			t.Errorf("%s: head expr = %s, want no folio", name, got)
		}
	}
}

func TestTrailingNumber(t *testing.T) {
	for word, want := range map[string][2]string{"CSCW346:2": {"CSCW346:", "2"}, "(3)": {"", "(3)"}, "p-12.": {"p-", "12."}, "L3": {"L", "3"}} {
		if lead, number, ok := furnTrailingNumber(word); !ok || lead != want[0] || number != want[1] {
			t.Errorf("furnTrailingNumber(%q) = %q, %q, %v, want %q", word, lead, number, ok, want)
		}
	}
	for _, word := range []string{"L3a", "", "Vol."} {
		if _, _, ok := furnTrailingNumber(word); ok {
			t.Errorf("furnTrailingNumber(%q) reads a number", word)
		}
	}
}

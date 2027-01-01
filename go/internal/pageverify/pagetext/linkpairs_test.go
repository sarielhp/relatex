package pagetext

import "testing"

func TestPrintedLinksAreReadAsAReaderSeesThem(t *testing.T) {
	entry := func(line string) *string { return &line }
	running := []PrintedLink{}
	for page := 1; page <= 8; page++ {
		running = append(running, PrintedLink{Page: page, Words: "8", Dest: "section.4", Line: "4 CONCLUSION"})
	}
	astudillo, suarez := "Astudillo-Defru N., Delfosse X., Bonfils X.", "Suárez Mascareño A., Rebolo R., González"
	both := []ShownLink{{Text: "2017b", Href: "#s", Target: entry(suarez)}, {Text: "Astudillo-Defru et al. (2017b", Href: "#a", Target: entry(astudillo)}}
	for _, test := range []struct {
		name    string
		printed []PrintedLink
		shown   []ShownLink
		want    int
	}{
		{"a year is half of a citation", []PrintedLink{{Page: 1, Words: "2017b", Dest: "cite.a", Line: astudillo}}, both, 0},
		{"a year that leads elsewhere", []PrintedLink{{Page: 1, Words: "2017b", Dest: "cite.a", Line: astudillo}}, both[:1], 1},
		{"a broken word", []PrintedLink{{Page: 1, Words: "Fig-", Dest: "figure.1"}, {Page: 1, Words: "ure1", Dest: "figure.1"}},
			[]ShownLink{{Text: "Figure 1", Href: "#f", Target: entry("Figure 1: Sizes.")}}, 0},
		{"the number of pages in the running head", running, nil, 0},
		{"a number on two pages", running[:2], nil, 2},
		{"a panel with the word before it", []PrintedLink{{Page: 1, Words: "Figure1d", Dest: "subfigure.1.4"}},
			[]ShownLink{{Text: "1d", Href: "#d", Target: entry("(d) The voice project")}}, 0},
		{"an appendix", []PrintedLink{{Page: 1, Words: "AppendixA", Dest: "appendix.A", Line: "We test the effect"}},
			[]ShownLink{{Text: "Appendix A", Href: "#a", Target: entry("A. Binning of particles")}}, 0},
		{"another appendix", []PrintedLink{{Page: 1, Words: "AppendixA", Dest: "appendix.A", Line: "We test the effect"}},
			[]ShownLink{{Text: "Appendix A", Href: "#b", Target: entry("B. Density of profiles")}}, 1},
	} {
		if got := linkFindings(test.printed, test.shown); len(got) != test.want {
			t.Errorf("%s: %v", test.name, got)
		}
	}
}

func TestALineOfTheRightColumnBeginsAtItsDestination(t *testing.T) {
	left := PrintedWord{Text: "years", X: 270, Right: 290, Y: 425}
	entry := PrintedWord{Text: "Sutherland,", X: 303, Right: 335, Y: 425}
	if follows(entry, []PrintedWord{left, entry}, 298) {
		t.Error("the entry was taken for the end of the left column's line")
	}
	if !follows(left, []PrintedWord{{Text: "two", X: 255, Right: 265, Y: 425}, left}, 298) {
		t.Error("the last word of the left column begins a line")
	}
	last := PrintedWord{Text: "or", X: 292.1, Right: 301, Y: 555}
	if !follows(last, []PrintedWord{{Text: "expressed", X: 248, Right: 284, Y: 555}, last}, 291) {
		t.Error("a word right of the destination but in the left column begins a line")
	}
}

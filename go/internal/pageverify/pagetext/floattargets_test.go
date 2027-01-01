package pagetext

import (
	"slices"
	"testing"
)

// A link to a figure leads to its upper edge, where print has no text: what the reader sees there is its caption, or a table's first row. A
// heading beside a line of the next column is read alone.
func TestWhatStandsAtTheUpperEdgeOfAFloat(t *testing.T) {
	word := func(text string, left, right, down float64) PrintedWord {
		return PrintedWord{Text: text, X: left, Right: right, Y: down}
	}
	words := []PrintedWord{word("Tool", 60, 80, 300), word("Home", 100, 130, 300), word("Table", 50, 75, 400), word("1:", 78, 84, 400),
		word("Sizes", 88, 110, 400), word("Table", 50, 75, 500), word("2", 78, 84, 500)}
	if got := otherLines("table.caption.1", nil, words, 50, 200); !slices.Equal(got, []string{"Table 1: Sizes", "Tool Home"}) {
		t.Errorf("at a table: %q", got)
	}
	line := []PrintedWord{word("Discussion", 50, 110, 300), word("handling", 310, 350, 300)}
	if got := otherLines("section*.21", line, line, 50, 290); !slices.Equal(got, []string{"Discussion"}) {
		t.Errorf("at a heading: %q", got)
	}
}

func TestALinkToAFloatIsToldByItsCaption(t *testing.T) {
	link := PrintedLink{Words: "(seeSupplementaryFigure", Dest: "figure.caption.8", Else: []string{"Figure S1: The model at work"}}
	leads := func(target string) bool { return leadsRight(link, &linked{target: &target}) }
	if !leads("Figure S1: The model at work. The rest of the caption.") {
		t.Error("the figure of the print was not known")
	}
	if leads("Figure S2: A camera and mirrors.") {
		t.Error("another figure was taken for the one of the print")
	}
	named := PrintedLink{Words: "(seeFigure4)", Dest: "figure.caption.8"}
	right, wrong := "Figure 4: Scores", "Figure 5: Scores"
	if !leadsRight(named, &linked{target: &right}) || leadsRight(named, &linked{target: &wrong}) {
		t.Error("the words of the link name Figure 4")
	}
}

// An entry of the index leads to a word in the middle of a paragraph: the first line that begins at or below it is another one, a
// display's (books/0007). The paragraph with the line of that word is the right place, another one is not.
func TestALinkIntoAParagraphIsToldByItsLine(t *testing.T) {
	var words []PrintedWord
	for at, text := range []string{"numbers", "different", "from", "zero", "are", "apart", "in", "this", "text"} {
		words = append(words, PrintedWord{Text: text, X: 70 + 40*float64(at), Right: 107 + 40*float64(at), Y: 312})
	}
	words = append(words, PrintedWord{Text: "x<y", X: 300, Right: 330, Y: 330}, PrintedWord{Text: "Other", X: 470, Right: 500, Y: 312})
	around := lineAround(words, 290, 302)
	if around != "numbers different from zero are apart in this text" {
		t.Fatalf("the line of the word: %q", around)
	}
	if other := lineAround(words, 70, 302); other != "" {
		t.Errorf("a place at the beginning of a line has none around it: %q", other)
	}
	link := PrintedLink{Words: "391", Dest: "index.7", Line: "<", Around: around}
	right, wrong := "Say that numbers different from zero are apart in this text, as before.", "Other words of the book that say something else."
	if !leadsRight(link, &linked{target: &right}) || leadsRight(link, &linked{target: &wrong}) {
		t.Error("the paragraph with the line is the place, and no other")
	}
}

// The caption of a large table stands below it, far behind the words at its upper edge, in print and on the page.
func TestALinkToALargeTableIsToldByTheCaptionBelowIt(t *testing.T) {
	link := PrintedLink{Words: "seeTable", Dest: "table.caption.2", Else: []string{"Table 1: Key limitations of human annotation"}}
	leads := func(caption string) bool {
		found := linkFindings([]PrintedLink{link}, []ShownLink{{Text: "see Table 1", Href: "#t", Target: new("Eco-HAB Mouse Tracker"), Caption: caption}})
		return len(found) == 0
	}
	if !leads("Table 1: Key limitations of human annotation of social behavior") {
		t.Error("the table of the print was not known by its caption")
	}
	if leads("Table 2: Comparison of tools") || leads("") {
		t.Error("another table was taken for the one of the print")
	}
}

// Print leads to the first line below the heading of an algorithm; the page's text at the heading goes on with that of its float (papers3/0789).
func TestALinkToAnAlgorithmIsToldByTheLineBelowItsHeading(t *testing.T) {
	link := PrintedLink{Words: "algorithm 4", Dest: "algocf.3", Line: "Input: Previous model , buffer"}
	right := "Algorithm 3: Aggregation Algorithm 3: Aggregation Input: Previous model W, buffer B Output: Aggregated model"
	wrong := "Algorithm 5: Splitting Algorithm 5: Splitting Input: Client densities Output: Models"
	if !leadsRight(link, &linked{target: &right}) || leadsRight(link, &linked{target: &wrong}) {
		t.Error("the line below the heading tells Algorithm 3 from Algorithm 5")
	}
}

// The destination of a heading that opens a page may stand at the foot of the page before: the first lines of the page with the heading tell it.
func TestALinkToTheHeadOfTheNextPage(t *testing.T) {
	word := func(text string, left, down float64) PrintedWord {
		return PrintedWord{Text: text, X: left, Right: left + 30, Y: down}
	}
	foot := []PrintedWord{word("last", 70, 700), word("188", 300, 750)}
	if !atFoot(foot, 710) || atFoot(foot, 690) || atFoot(nil, 710) {
		t.Error("the foot of a page is where only its number stands below")
	}
	next := []PrintedWord{word("189", 70, 50), word("interval", 150, 90), word("6.3", 70, 90), word("The", 110, 90), word("here", 190, 90.5), word("Now", 70, 120)}
	heads := headLines(next)
	if !slices.Equal(heads, []string{"189", "6.3 The interval", "Now"}) {
		t.Fatalf("the first lines: %q", heads)
	}
	link := PrintedLink{Words: "188", Dest: "section.6.3", Else: heads}
	right, wrong := "6.3 The interval", "6.4 Circles and spheres"
	if !leadsRight(link, &linked{target: &right}) || leadsRight(link, &linked{target: &wrong}) {
		t.Error("the heading on the next page is the place, and no other")
	}
}

// A display is told by its number.
func TestALinkToADisplayWithoutWords(t *testing.T) {
	words := []PrintedWord{{Text: "(6.2.1)", Y: 80}, {Text: "(6.2.3)", Y: 300}, {Text: "(6.2.2)", Y: 150}, {Text: "(see", Y: 120}}
	link := PrintedLink{Words: "185", Dest: "equation.6.2.2", Line: spelled(numberBelow(words, 100))}
	right, wrong := "u = v. (6.2.2)", "u = v. (6.2.3)"
	if !leadsRight(link, &linked{target: &right}) || leadsRight(link, &linked{target: &wrong}) {
		t.Errorf("%q: the display with that number is the place, and no other", link.Line)
	}
}

// An entry of an index leads to the end of a paragraph, before a display: its last words tell it, or the sign behind a formula.
func TestALinkToTheEndOfAParagraph(t *testing.T) {
	right, wrong := "The sphere generated by a point is defined as:", "Other words of the book, as before."
	for _, link := range []PrintedLink{{Words: "183", Dest: "symindex.4", Around: "defined as:"}, {Words: "183", Dest: "symindex.4", Line: ":"}} {
		if !leadsRight(link, &linked{target: &right}) || leadsRight(link, &linked{target: &wrong}) {
			t.Errorf("%+v: the paragraph that ends so is the place, and no other", link)
		}
	}
}

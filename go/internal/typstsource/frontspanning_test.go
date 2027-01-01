package typstsource

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
)

// Paragraphs the page sets across the gutter stand above the two columns, at their size, where the model has no title
// (papers6/1236); the abstract's heading in the first column stays in it. One column has no gutter to cross.
func TestTitleWithoutFrontMatterSpansTheColumns(t *testing.T) {
	names := "Ada Lovelace, Alan Turing and Grace Hopper"
	document := frontDocument([]map[string]any{
		styledParagraphOf("title", styledText("A Study - Many Things", "b", "n", 14)), paragraphOf("names", names),
		paragraphOf("abstract", "Abstract of the study"),
	}, nil, map[string]any{})
	words := []pagesetup.LayoutWord{}
	for index, line := range []struct {
		text string
		x    float64
	}{{"A Study - Many Things", 240}, {names, 180}, {"Abstract of the study", 80}} {
		inLine, _ := flowLineWords(line.text, line.x, 80+float64(20*index))
		words = append(words, inLine...)
	}
	for columns, spans := range map[int]bool{2: true, 1: false} {
		page := pagesetup.PageSetup{Width: 612, Height: 792, Left: 54, Right: 54, Top: 72, Bottom: 72, Columns: columns, Gutter: 20, TextSize: 11}
		output := renderWithPage(t, document, page, words...)
		want := "scope: \"parent\")[\n#block(width: 100%)[#set text(size: 14pt)\n#align(center)[#strong[A Study - Many Things]]]\n\n#align(center)[" + names + "]\n]"
		if strings.Contains(output, want) != spans {
			t.Errorf("%d columns: %s", columns, output)
		}
		if at := strings.Index(output, "Abstract of the study"); at < strings.Index(output, names) {
			t.Errorf("%d columns: the abstract is out of its place", columns)
		}
	}
}

// A centred line of authors whose pieces are paragraphs of their own, as behind their marks (papers4/1025), is in the middle as a whole; the
// line below, at the left edge, is not.
func TestThePiecesOfACentredLineAreCentred(t *testing.T) {
	document := frontDocument([]map[string]any{
		styledParagraphOf("title", styledText("A Study - Many Things", "b", "n", 14)), paragraphOf("one", "Ada Lovelace"), paragraphOf("mark", "∗"),
		paragraphOf("two", "and Alan Turing"), paragraphOf("date", "Received in May"),
	}, nil, map[string]any{})
	page := pagesetup.PageSetup{Width: 612, Height: 792, Left: 54, Right: 54, Top: 72, Bottom: 72, Columns: 1, TextSize: 11}
	words, _ := flowLineWords("A Study - Many Things", 240, 80)
	_, width := flowLineWords("Ada Lovelace and Alan Turing", 0, 100)
	names, _ := flowLineWords("Ada Lovelace and Alan Turing", (612-width)/2, 100)
	date, _ := flowLineWords("Received in May", 54, 120)
	output := renderWithPage(t, document, page, append(append(words, names...), date...)...)
	for text, centred := range map[string]bool{"Ada Lovelace": true, "∗": true, "and Alan Turing": true, "Received in May": false} {
		if strings.Contains(output, "#align(center)["+text+"]") != centred {
			t.Errorf("%s: %s", text, output)
		}
	}
}

// The first line of a table of authors ends in the space of \and and is off the middle by half of it; the line below it, in the middle, tells
// (papers3/0719). A paragraph from side to side whose last line is short is not in the middle.
func TestALaterLineInTheMiddleTells(t *testing.T) {
	document := frontDocument([]map[string]any{
		styledParagraphOf("title", styledText("A Study - Many Things", "b", "n", 14)), paragraphOf("one", "Ada Lovelace Alan Turing Some University"),
		paragraphOf("text", "Many words of an ordinary sentence end here"),
	}, nil, map[string]any{})
	page := pagesetup.PageSetup{Width: 612, Height: 792, Left: 54, Right: 54, Top: 72, Bottom: 72, Columns: 1, TextSize: 11}
	words := []pagesetup.LayoutWord{}
	for index, line := range []struct {
		text  string
		moved float64
	}{{"A Study - Many Things", 0}, {"Ada Lovelace Alan Turing", -15}, {"Some University", 0}} {
		_, width := flowLineWords(line.text, 0, 0)
		placed, _ := flowLineWords(line.text, (612-width)/2+line.moved, 80+float64(20*index))
		words = append(words, placed...)
	}
	first, _ := flowLineWords("Many words of an ordinary", 54, 140)
	last, _ := flowLineWords("sentence end here", 54, 160)
	output := renderWithPage(t, document, page, append(append(words, first...), last...)...)
	if !strings.Contains(output, "#align(center)[Ada Lovelace Alan Turing Some University]") || strings.Contains(output, "#align(center)[Many") {
		t.Error(output)
	}
}

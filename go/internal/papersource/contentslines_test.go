// suite: unit
package papersource

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func entryLine(words string, page float64) []flushGlyph {
	glyphs, x := []flushGlyph{}, 0.0
	for _, letter := range words {
		if letter != ' ' {
			glyphs = append(glyphs, flushGlyph{left: x, right: x + 5, em: 10, text: string(letter)})
		}
		x += 5
	}
	return append(glyphs, flushGlyph{left: page, right: page + 5, em: 10, text: "1"}, flushGlyph{left: page + 5, right: page + 10, em: 10, text: "2"})
}

func TestThePageNumberOfAContentsEntryStandsAtTheEdge(t *testing.T) {
	for _, test := range []struct {
		name, words string
		page        float64
		gap         bool
	}{{"behind a fill", "Sheaves", 300, true}, {"behind dots", "Sheaves . . . . . . . . .", 130, true}, {"a word space away", "Sheaves in", 55, false}} {
		text := test.words + " 12"
		node := &paperdoc.Node{Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: &text}}}
		doc := &paperdoc.Document{Nodes: map[string]*paperdoc.Node{"e": node}}
		pageNumbersToEdge(doc, map[string]bool{"e": true}, map[string][]flushLine{"e": {{glyphs: entryLine(test.words, test.page)}}})
		if marked := len(node.Content) == 3 && *node.Content[1].Text == flushGapText && *node.Content[2].Text == "12"; marked != test.gap {
			t.Errorf("%s: gap %v, want %v", test.name, marked, test.gap)
		}
	}
}

// A title that nearly reaches the page number leaves a narrow gap: the lines of the other entries tell where the numbers stand (papers5/1389).
func TestThePageNumberBehindALongTitle(t *testing.T) {
	for page, want := range map[float64]int{113: 3, 117: 1} {
		short, long := "Sheaves 12", "Sheaves over a curve 12"
		entry := func(text string) *paperdoc.Node {
			return &paperdoc.Node{Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: &text}}}
		}
		doc := &paperdoc.Document{Nodes: map[string]*paperdoc.Node{"short": entry(short), "long": entry(long)}}
		line := func(words string, page float64) []flushLine {
			glyphs := entryLine(words, page)
			return []flushLine{{glyphs: glyphs, right: glyphs[len(glyphs)-1].right}}
		}
		pageNumbersToEdge(doc, map[string]bool{"short": true, "long": true},
			map[string][]flushLine{"short": line("Sheaves", 113), "long": line("Sheaves over a curve", page)})
		if got := len(doc.Nodes["long"].Content); got != want {
			t.Errorf("number at %v: %d spans, want %d", page, got, want)
		}
	}
}

func TestEntriesFollowTheTitleOfTheirList(t *testing.T) {
	paragraph := func(kind, text string) *paperdoc.Node {
		return &paperdoc.Node{Type: kind, Content: []*paperdoc.Span{{Type: "text", Text: &text}}}
	}
	doc := &paperdoc.Document{MainBlockOrder: []string{"a", "b", "c", "d", "e"}, Nodes: map[string]*paperdoc.Node{"a": paragraph("paragraph", "In the year 1"),
		"b": paragraph("heading", "Contents."), "c": paragraph("paragraph", "1 Sheaves 4"), "d": paragraph("paragraph", "The text."), "e": paragraph("paragraph", "Room 5")}}
	if entries := contentsEntries(doc); len(entries) != 1 || !entries["c"] {
		t.Errorf("entries %v", entries)
	}
}

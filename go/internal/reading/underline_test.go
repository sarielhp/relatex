package reading

import (
	"testing"

	"github.com/sarielhp/relatex/internal/textstyle"
)

// Plain \underline{debunked word} and \underline{Procedure $P$ here}: the space before an underlined
// run is set outside the underline box and joins the plain text; the spaces inside the run, and one
// after a formula inside it, keep the decoration.
func TestSpaceBeforeAnUnderlinedRunIsPlainText(t *testing.T) {
	roman := map[string]any{"font_id": int64(1), "family": "lmr", "series": "m", "shape": "n", "generic": "serif"}
	e := &Evidence{textStyles: testCatalog(textstyle.Catalog{1: roman})}
	block := &Block{}
	add := func(text, space string, decorated bool) {
		item := &FlowItem{Text: text, HasText: true, Space: space, HasSpace: true, Style: int64(1), HasStyle: true}
		if decorated {
			item.Decoration, item.HasDecoration = "underline", true
		}
		requireReadingSuccess(t, e.appendText(block, item, spanPaint{}, nil))
	}
	add("Plain", "", false)
	add("debunked", " ", true)
	add("word", " ", true)
	push(block, &Span{Type: "math", Formula: int64(1)})
	add("here", " ", true)
	add("end", " ", false)
	want := []struct {
		text      string
		decorated bool
	}{{"Plain ", false}, {"debunked word", true}, {"", false}, {" here", true}, {" end", false}}
	if len(block.Content) != len(want) {
		t.Fatalf("spans = %v", block.Content)
	}
	for index, expected := range want {
		span := block.Content[index]
		if span.Type == "math" {
			continue
		}
		if span.Text != expected.text || (span.Decoration == "underline") != expected.decorated {
			t.Errorf("span %d = %+v, want %q decorated %v", index, span, expected.text, expected.decorated)
		}
	}
}

// soul's "\ul{one} \st{two words} done": an underlined run and a struck-out run stay apart, the
// space between them is plain text, and the space inside the struck-out run keeps its strike.
func TestUnderlinedAndStruckRunsStayApart(t *testing.T) {
	roman := map[string]any{"font_id": int64(1), "family": "lmr", "series": "m", "shape": "n", "generic": "serif"}
	e := &Evidence{textStyles: testCatalog(textstyle.Catalog{1: roman})}
	block := &Block{}
	for _, item := range []*FlowItem{
		{Text: "one", HasText: true, Space: "", HasSpace: true, Decoration: "underline", HasDecoration: true},
		{Text: "two", HasText: true, Space: " ", HasSpace: true, Decoration: "strike", HasDecoration: true},
		{Text: "words", HasText: true, Space: " ", HasSpace: true, Decoration: "strike", HasDecoration: true},
		{Text: "done", HasText: true, Space: " ", HasSpace: true},
	} {
		item.Style, item.HasStyle = int64(1), true
		requireReadingSuccess(t, e.appendText(block, item, spanPaint{}, nil))
	}
	want := [][2]string{{"one", "underline"}, {" ", ""}, {"two words", "strike"}, {" done", ""}}
	if len(block.Content) != len(want) {
		t.Fatalf("spans = %v", block.Content)
	}
	for index, expected := range want {
		span := block.Content[index]
		if span.Text != expected[0] || span.Decoration != expected[1] {
			t.Errorf("span %d = %+v, want %v", index, span, expected)
		}
	}
}

// slides/0016: "was \href{doi}{\underline{debunked}}" keeps the space before the link outside it (one
// link, its text the underlined word); inside a link ("\href{u}{a \underline{b}}") the space stays in
// the link, undecorated.
func TestSpaceBeforeAnUnderlinedLinkStaysOutsideTheLink(t *testing.T) {
	roman := map[string]any{"font_id": int64(1), "family": "lmr", "series": "m", "shape": "n", "generic": "serif"}
	for name, link := range map[string]any{"link starts at the underline": nil, "underline inside the link": int64(4)} {
		e := &Evidence{textStyles: testCatalog(textstyle.Catalog{1: roman})}
		block := &Block{}
		first := &FlowItem{Text: "was", HasText: true, Space: "", HasSpace: true, Style: int64(1), HasStyle: true}
		if link != nil {
			first.ExternalLink, first.HasExternalLink, first.ExternalLinkRaw = link.(int64), true, link
		}
		requireReadingSuccess(t, e.appendText(block, first, spanPaint{}, nil))
		requireReadingSuccess(t, e.appendText(block, &FlowItem{
			Text: "debunked", HasText: true, Space: " ", HasSpace: true, Style: int64(1), HasStyle: true,
			Decoration: "underline", HasDecoration: true, ExternalLink: 4, HasExternalLink: true, ExternalLinkRaw: int64(4),
		}, spanPaint{}, nil))
		if len(block.Content) != 2 {
			t.Fatalf("%s: spans = %v", name, block.Content)
		}
		plain, linked := block.Content[0], block.Content[1]
		if plain.Text != "was " || !equalValues(plain.ExternalLink, link) || linked.Text != "debunked" ||
			linked.ExternalLink != int64(4) {
			t.Errorf("%s: spans %+v %+v", name, plain, linked)
		}
	}
}

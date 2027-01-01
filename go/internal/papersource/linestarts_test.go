package papersource

// suite: unit

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func TestALineBeginsWithoutASpace(t *testing.T) {
	text := func(own string) *paperdoc.Span { return &paperdoc.Span{Type: "text", Text: &own} }
	end := text(" ")
	end.LineBreak = true
	content := []*paperdoc.Span{text(" "), text(" one two "), end, text("  three"), text(" four"), {Type: "math"}, text(" five")}
	trimSpans(content)
	got := ""
	for _, span := range content {
		if span.Text != nil {
			got += *span.Text + "|"
		}
	}
	if want := "|one two | |three| four| five|"; got != want {
		t.Errorf("%q, not %q", got, want)
	}
}

func TestTrimSpansSkipsLeadingEmSpaceIndent(t *testing.T) {
	text := func(own string) *paperdoc.Span { return &paperdoc.Span{Type: "text", Text: &own} }
	content := []*paperdoc.Span{text("\u2003\u2003"), text(" Select a leaf")}
	trimSpans(content)
	if *content[0].Text != "\u2003\u2003" || *content[1].Text != "Select a leaf" {
		t.Errorf("got %q and %q, want em-space indent and trimmed text", *content[0].Text, *content[1].Text)
	}
}

func TestTheLinesOfAListingKeepTheirIndent(t *testing.T) {
	text := func(own string) *paperdoc.Span { return &paperdoc.Span{Type: "text", Text: &own} }
	line := func(own string) *paperdoc.Node {
		return &paperdoc.Node{Type: "paragraph", Content: []*paperdoc.Span{text(own)}}
	}
	document := &paperdoc.Document{Nodes: map[string]*paperdoc.Node{"c": {Type: "code", Children: []string{"l"}}, "l": line("    return n"), "p": line(" Words")}}
	trimLineStarts(document)
	if code, words := *document.Nodes["l"].Content[0].Text, *document.Nodes["p"].Content[0].Text; code != "    return n" || words != "Words" {
		t.Errorf("got %q and %q", code, words)
	}
}

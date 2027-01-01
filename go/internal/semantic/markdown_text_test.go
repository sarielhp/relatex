package semantic

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func TestMarkdownReferenceEscapesLinkText(t *testing.T) {
	md := &markdown{}
	md.export = &export{}
	cases := []struct {
		text, want string
	}{
		{" Functions on [0, 1)", ` [Functions on \[0, 1)](#sec:iv)`},
		{"See [x] & <y>", `[See \[x\] & \<y\>](#sec:iv)`},
		{" $x$", ` [\$x\$](#sec:iv)`},
	}
	for _, tc := range cases {
		span := paperdoc.SpanFromMap(map[string]any{"type": "reference", "text": tc.text, "target": "sec:iv"})
		if got := md.reference(span); got != tc.want {
			t.Errorf("reference(%q) = %q, want %q", tc.text, got, tc.want)
		}
	}
}

func TestMarkdownParagraphBlockStart(t *testing.T) {
	cases := []struct{ in, want string }{
		{"1984. That", `1984\. That`},
		{"2) trivial", `2\) trivial`},
		{"# 1 in our benchmark", `\# 1 in our benchmark`},
		{"## heading", `\## heading`},
		{"####### not a heading", "####### not a heading"},
		{"- 1 is a root", `\- 1 is a root`},
		{"+ add the tail", `\+ add the tail`},
		{"  - indented item", `  \- indented item`},
		{"-x stays", "-x stays"},
		{"1984.5 stays", "1984.5 stays"},
		{"#not a heading", "#not a heading"},
		{"--- thematic", `\--- thematic`},
		{"=== setext", `\=== setext`},
		{"~~ not a fence", "~~ not a fence"},
		{"~~~ fence", `\~~~ fence`},
		{"| cell", `\| cell`},
	}
	for _, tc := range cases {
		if got := escapeBlockStart(tc.in); got != tc.want {
			t.Errorf("escapeBlockStart(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestMarkdownTouchingStyledSpans(t *testing.T) {
	span := func(text, series, shape, color string) *paperdoc.Span {
		fields := map[string]any{"type": "text", "text": text}
		if series != "" {
			fields["style"] = map[string]any{"series": series, "shape": shape, "size_sp": int64(655360)}
		}
		if color != "" {
			fields["color"] = color
		}
		return paperdoc.SpanFromMap(fields)
	}
	md := &markdown{}
	md.export = &export{w: md}
	cases := []struct {
		name  string
		spans []*paperdoc.Span
		want  string
	}{
		{"bold colours merge", []*paperdoc.Span{span(" foo", "bx", "n", ""), span("bar", "bx", "n", "#ff0000")},
			" **foobar**"},
		{"bold closing punctuation before letter", []*paperdoc.Span{span(" semi-", "bx", "n", ""), span("definite", "", "", "")},
			" <strong>semi-</strong>definite"},
		{"bold opening punctuation after letter", []*paperdoc.Span{span("word", "", "", ""), span("(s)", "bx", "n", "")},
			"word<strong>(s)</strong>"},
		{"italic colours merge", []*paperdoc.Span{span(" one", "m", "it", ""), span("two", "m", "it", "#0000ff")},
			" *onetwo*"},
		{"ordinary words keep asterisks", []*paperdoc.Span{span("a ", "", "", ""), span("bold", "bx", "n", ""), span(" c", "", "", "")},
			"a **bold** c"},
		{"different touching styles use tags", []*paperdoc.Span{span("foo", "bx", "n", ""), span("bar", "m", "it", "")},
			"<strong>foo</strong><em>bar</em>"},
		{"punctuation at start keeps asterisks", []*paperdoc.Span{span("(s)", "bx", "n", "")},
			"**(s)**"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			owner := &paperdoc.Node{ID: "p", Type: "paragraph", Content: tc.spans}
			if got := md.spanContent(tc.spans, owner); got != tc.want {
				t.Errorf("spanContent = %q, want %q", got, tc.want)
			}
		})
	}
	md.export = &export{w: md}
	all := []*paperdoc.Span{
		span("We study", "m", "n", ""), span(" foo", "bx", "n", ""), span("bar", "bx", "n", "#ff0000"),
		span(",", "m", "n", ""), span(" semi-", "bx", "n", ""), span("definite matrices, and word", "m", "n", ""),
		span("(s)", "bx", "n", ""), span(" in", "m", "n", ""), span(" one", "m", "it", ""),
		span("two", "m", "it", "#0000ff"), span(".", "m", "n", ""),
	}
	owner := &paperdoc.Node{ID: "p", Type: "paragraph", Content: all}
	want := "We study **foobar**, <strong>semi-</strong>definite matrices, and word<strong>(s)</strong> in *onetwo*."
	if got := md.spanContent(all, owner); got != want {
		t.Errorf("touching spans = %q, want %q", got, want)
	}
}

func TestHardBreakUsesRefinedBlockMarker(t *testing.T) {
	span := func(text string, lineBreak bool) *paperdoc.Span {
		fields := map[string]any{"type": "text", "text": text}
		if lineBreak {
			fields["line_break"] = true
		}
		return paperdoc.SpanFromMap(fields)
	}
	cases := []struct {
		next, want string
	}{
		{"- three", "<br> "},
		{"+ add", "<br> "},
		{"1984. That", "<br> "},
		{"2) root", "<br> "},
		{"## heading", "<br> "},
		{"---", "<br> "},
		{"-x stays", "\\\n"},
		{"1984.5 stays", "\\\n"},
		{"~x stays", "\\\n"},
		{"plain", "\\\n"},
	}
	for _, tc := range cases {
		lineBreak := span(" ", true)
		content := []*paperdoc.Span{span("one", false), lineBreak, span(tc.next, false)}
		owner := &paperdoc.Node{Type: "paragraph", Content: content}
		if got := hardBreak(lineBreak, owner); got != tc.want {
			t.Errorf("hardBreak before %q = %q, want %q", tc.next, got, tc.want)
		}
	}
}

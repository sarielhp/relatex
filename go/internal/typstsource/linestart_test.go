package typstsource

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
	"github.com/sarielhp/relatex/internal/typstsource/typstinline"
	"github.com/sarielhp/relatex/internal/typstsource/typsttables"
)

// Line-start markup (slides/0018): a text run that opens a line -- a paragraph, a table
// cell, a list item, a caption, a content block, or the text after a hard break -- must
// not be read by Typst as a heading ("= RHS"), list item ("- x", "+ x"), enum item
// ("1. y"), term ("/ Term: ...") or comment. escape() covers '#', '<', '@', '*', '_',
// '`', '$', '\', '~', '"' and the comment openers everywhere; protectStart/protectMarkup
// cover the block markers, only at a line start, so ordinary mid-line text stays bare.

func TestProtectStartLineMarkers(t *testing.T) {
	cases := []struct{ in, want string }{
		{"= RHS", `\= RHS`},
		{"== RHS", `\== RHS`},
		{"=== RHS", `\=== RHS`},
		{"=", `\=`},
		{"- x", `\- x`},
		{"-", `\-`},
		{"+ x", `\+ x`},
		{"+", `\+`},
		{"/ Term: def", `\/ Term: def`},
		{"/", `\/`},
		{"1. y", `1\. y`},
		{"12. y", `12\. y`},
		{"1.", `1\.`},
		{"\t= RHS", "\t\\= RHS"},
		{"  - x", `  \- x`},
		// Glued to its text, or not an enum marker: plain text, left bare (readability).
		{"=X", "=X"},
		{"==X", "==X"},
		{"-x", "-x"},
		{"-- dash", "-- dash"},
		{"+x", "+x"},
		{"/x", "/x"},
		{"1.x", "1.x"},
		{"1) x", "1) x"},
		{"a = b - c + d / e 1. f", "a = b - c + d / e 1. f"},
		{"RHS", "RHS"},
		{"", ""},
		{`\= RHS`, `\= RHS`},
	}
	for _, c := range cases {
		if got := strtext.ProtectStart(c.in); got != c.want {
			t.Errorf("protectStart(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestProtectMarkupAfterBreaks(t *testing.T) {
	cases := []struct{ in, want string }{
		{`= RHS`, `\= RHS`},
		{`before \ = RHS after break`, `before \ \= RHS after break`},
		{`before \ - dash after break`, `before \ \- dash after break`},
		{`before \ 1. enum after break`, `before \ 1\. enum after break`},
		{`before \ / Term: after break`, `before \ \/ Term: after break`},
		{"before\n= RHS second line", "before\n\\= RHS second line"},
		// Mid-line markers stay bare: Typst does not parse them there.
		{`before \= mid = RHS - dash 1. enum`, `before \= mid = RHS - dash 1. enum`},
		{`a = b - c + d / e 1. f`, `a = b - c + d / e 1. f`},
		// Already escaped, inside math, or inside a string: not text at a line start.
		{`\= RHS`, `\= RHS`},
		{`$= x$ \ = RHS`, `$= x$ \ \= RHS`},
		{`#raw("= x") \ - y`, `#raw("= x") \ \- y`},
		{`#strong[\= RHS]`, `#strong[\= RHS]`},
		// A literal backslash then space (escaped, or inside a raw string) is no hard break.
		{`#raw("x \\ - y")`, `#raw("x \\ - y")`},
		{`a \\ - b`, `a \\ - b`},
		{`\$5 \ - y`, `\$5 \ \- y`},
	}
	for _, c := range cases {
		if got := strtext.ProtectMarkup(c.in); got != c.want {
			t.Errorf("protectMarkup(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// The writer paths themselves: a plain text run in a cell, and a styled run.
func TestInlineAndCellLineStartMarkers(t *testing.T) {
	e := hosted(core.DocFacts{}, &testWriter{})
	for _, text := range []string{"= RHS", "- x", "+ x", "/ Term: d", "1. y", "== RHS"} {
		spans := []*paperdoc.Span{{Type: "text", Text: new(text)}}
		if got := typstinline.Inline(e.ctx, core.Env{}, spans, "p", 0); !strings.HasPrefix(got, `\`) && !strings.Contains(got, `\.`) {
			t.Errorf("inline(%q) = %q: the marker stands bare at the block start", text, got)
		}
		one := int64(1)
		cell := &paperdoc.Cell{Content: spans, Row: &one, Column: &one, Colspan: &one, Rowspan: &one}
		if got := typsttables.TableCell(e.ctx, core.Env{}, cell); !strings.HasPrefix(got, "[\\") && !strings.Contains(got, `\.`) {
			t.Errorf("tableCell(%q) = %q: the marker stands bare at the cell start", text, got)
		}
	}
	// After a hard-break span, the next run opens its line.
	spans := []*paperdoc.Span{
		{Type: "text", Text: new("before")},
		{Type: "text", Text: new(" "), LineBreak: true},
		{Type: "text", Text: new("= RHS")},
	}
	if got, want := typstinline.Inline(e.ctx, core.Env{}, spans, "p", 0), `before \ \= RHS`; got != want {
		t.Errorf("inline after a break = %q, want %q", got, want)
	}
	// A minus glued to its number is escaped by escapeBrackets already (its printed
	// "-2.5" is the hyphen, not Typst's minus sign) and must not become a list
	// (papers6/1507, case 20261124-cell-minus-number).
	spans = []*paperdoc.Span{{Type: "text", Text: new("-2.5")}}
	if got := typstinline.Inline(e.ctx, core.Env{}, spans, "p", 0); got != `\-2.5` {
		t.Errorf("inline(-2.5) = %q, want the escaped minus sign", got)
	}
}

// lineStartInputs are texts whose first characters are Typst markup at a line start.
var lineStartInputs = []string{
	"= RHS heading text",
	"== Double heading text",
	"- dash item text",
	"+ plus item text",
	"/ Term: term text",
	"1. enum item text",
	"12. enum item text",
	"#hash text",
	"<x label text",
	"@refname text",
	"*star* text",
	"_under_ text",
	"`tick text",
	"$x$ literal math text",
	"~tilde text",
	`\back text`,
	"// comment text",
	"/* block text",
	// Mid-line: the block markers stay bare and print as written.
	"mid = eq and - dash and + plus and 1. enum and / Term: slash",
}

// TestLineStartMarkersCompile writes each input through the context it can reach -- a
// paragraph, a real table cell (tableCell), a list item body, an enum item body, a
// styled block and a figure caption -- compiles with Typst, and checks the printed text
// equals the input (and that no heading/list/enum/term element was created by the text).
func TestLineStartMarkersCompile(t *testing.T) {
	typst, errTypst := exec.LookPath("typst")
	pdftotext, errText := exec.LookPath("pdftotext")
	if errTypst != nil || errText != nil {
		t.Skip("typst or pdftotext is not installed")
	}
	e := hosted(core.DocFacts{}, &testWriter{})
	type frag struct{ source, want, context string }
	frags := []frag{}
	for _, input := range lineStartInputs {
		spans := []*paperdoc.Span{{Type: "text", Text: new(input)}}
		body := typstinline.Inline(e.ctx, core.Env{}, spans, "p", 0)
		one := int64(1)
		cell := &paperdoc.Cell{Content: spans, Row: &one, Column: &one, Colspan: &one, Rowspan: &one}
		bold := &paperdoc.Span{Type: "text", Text: new(input), Style: &paperdoc.Style{Series: new("bx")}}
		contexts := []struct{ name, source, want string }{
			{"paragraph", body, input},
			{"table cell", typsttables.TableCell(e.ctx, core.Env{}, cell), input},
			{"list item", "#list([" + strtext.ProtectStart(body) + "])", "• " + input},
			{"enum item", "#enum([" + strtext.ProtectStart(body) + "])", "1. " + input},
			{"styled block", typstinline.Inline(e.ctx, core.Env{}, []*paperdoc.Span{bold}, "p", 0), input},
			{"caption", "#figure(rect([]), caption: [" + strtext.ProtectStart(body) + "])", input},
		}
		for _, c := range contexts {
			frags = append(frags, frag{c.source, c.want, c.name + " of " + fmt.Sprintf("%q", input)})
		}
	}
	var source strings.Builder
	source.WriteString("#set page(width: 40cm, height: auto)\n")
	for i, f := range frags {
		fmt.Fprintf(&source, "#pagebreak()\nZQZ%d\n\n%s\n", i, f.source)
	}
	directory := t.TempDir()
	main := filepath.Join(directory, "main.typ")
	if err := os.WriteFile(main, []byte(source.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command(typst, "compile", "--ignore-system-fonts", main).CombinedOutput(); err != nil {
		t.Fatalf("typst compile failed: %v\n%s\n%s", err, output, source.String())
	}
	text, err := exec.Command(pdftotext, "-q", filepath.Join(directory, "main.pdf"), "-").Output()
	if err != nil {
		t.Fatal(err)
	}
	pages := strings.Split(string(text), "\f")
	for i, f := range frags {
		got := ""
		for _, page := range pages {
			if strings.Contains(page, fmt.Sprintf("ZQZ%d\n", i)) || strings.Contains(page, fmt.Sprintf("ZQZ%d ", i)) {
				got = collapseLines(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(page), fmt.Sprintf("ZQZ%d", i))))
				break
			}
		}
		// A bare cell prints its brackets, a caption its supplement: neither is the text.
		got = strings.TrimPrefix(got, "[")
		got = strings.TrimSuffix(got, "]")
		if at := strings.Index(got, ": "); strings.HasPrefix(f.context, "caption") && at > 0 && strings.HasPrefix(got, "Figure ") {
			got = got[at+2:]
		}
		if got != collapseLines(f.want) {
			t.Errorf("%s: printed %q, want %q (fragment %s)", f.context, got, f.want, f.source)
		}
	}
	// No text fragment created a heading or a term; the only lists/enums are the wrappers.
	for selector, want := range map[string]int{"heading": 0, "terms": 0, "list": len(lineStartInputs), "enum": len(lineStartInputs)} {
		out, err := exec.Command(typst, "query", "--ignore-system-fonts", main, selector).Output()
		if err != nil {
			t.Fatalf("typst query %s: %v", selector, err)
		}
		var elements []json.RawMessage
		if err := json.Unmarshal(out, &elements); err != nil {
			t.Fatalf("typst query %s output: %v\n%s", selector, err, out)
		}
		if len(elements) != want {
			t.Errorf("query(%s) found %d elements, want %d: a line-start text run was read as markup", selector, len(elements), want)
		}
	}
}

func collapseLines(text string) string { return strings.Join(strings.Fields(text), " ") }

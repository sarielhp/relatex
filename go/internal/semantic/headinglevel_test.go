package semantic

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// A subsection stands under its section in Markdown and in the layout Typst, as on the web page.
func TestHeadingsHaveTheLevelOfTheirSection(t *testing.T) {
	heading := func(id string) map[string]any {
		return map[string]any{"id": id, "type": "heading", "children": []any{}, "content": []any{map[string]any{"type": "text", "text": id}}}
	}
	section := func(id string, children ...any) map[string]any {
		return map[string]any{"id": id, "type": "section", "children": children}
	}
	doc := paperdoc.FromMap(map[string]any{"root": "d", "nodes": map[string]any{
		"d": map[string]any{"id": "d", "type": "document", "children": []any{"s", "t"}},
		"s": section("s", "Methods", "ss"), "Methods": heading("Methods"),
		"ss": section("ss", "Measurements"), "Measurements": heading("Measurements"),
		"t": section("t", "Outlook"), "Outlook": heading("Outlook")}})
	for format, want := range map[string][]string{
		"markdown": {"\n## Methods", "\n### Measurements", "\n## Outlook"},
		"typst":    {`#heading(level: 2)[#text("Methods")]`, `#heading(level: 3)[#text("Measurements")]`, `#heading(level: 2)[#text("Outlook")]`},
	} {
		e := &export{doc: doc, format: format}
		e.w = &markdown{export: e}
		if format == "typst" {
			e.w = &typst{export: e}
		}
		got := e.renderNode("d", 0)
		for _, line := range want {
			if !strings.Contains(got, line) {
				t.Errorf("%s lacks %q:\n%s", format, line, got)
			}
		}
	}
}

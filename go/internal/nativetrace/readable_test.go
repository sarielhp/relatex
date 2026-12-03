package nativetrace

import "testing"

// mutool writes a soft mask with a transfer function as `</clip_mask (with TR)>` and can print the
// noncharacter U+FFFF for a glyph; both are read as XML (1803.07660, 2609.19453).
func TestParseReadsMutoolOddities(t *testing.T) {
	trace := "<document>\n<page number=\"1\">\n<clip_mask a=\"1\">\n<g/>\n</clip_mask (with TR)>\n" +
		"<span txt=\"x\xef\xbf\xbfy\xef\xbf\xbe\"/>\n</page>\n</document>\n"
	document := Parse([]byte(trace))
	page := document.Children[0].Named("page")[0]
	if len(page.Named("clip_mask")) != 1 || len(page.Named("span")) != 1 {
		t.Fatalf("trace read as %v", page.Names())
	}
	if got := Parse([]byte("<document><a/>(x) (y)</document>")); len(got.Children) != 1 {
		t.Fatal("plain parentheses broke the parse")
	}
}

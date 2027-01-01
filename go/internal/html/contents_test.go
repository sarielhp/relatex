package html

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/contrast"
	"github.com/sarielhp/relatex/internal/figures"
)

func headingNode(text, counter string) map[string]any {
	return map[string]any{"type": "heading", "content": []any{map[string]any{"type": "text", "text": text}}, "semantics": map[string]any{"counter": counter}}
}

// The table of contents nests subsections under their sections, never skipping a depth, and
// the page links to it from the top.
func TestContentsNestsHeadingsByTheirCounter(t *testing.T) {
	nodes := map[string]any{"h1": headingNode("1 Intro", "section"), "h2": headingNode("1.1 Setup", "subsection"),
		"h3": headingNode("1.1.1 Deep", "subsubsection"), "h4": headingNode("2 Next", "section"), "p": map[string]any{"type": "paragraph"}}
	paper := testPaper(map[string]any{"main_block_order": []any{"h1", "p", "h2", "h3", "h4"}}, nodes)
	want := `<nav id="contents" aria-label="Contents" tabindex="-1"><h2>Contents</h2><ol><li><a href="#h1">1 Intro</a><ol><li><a href="#h2">1.1 Setup</a>` +
		`<ol><li><a href="#h3">1.1.1 Deep</a></li></ol></li></ol></li><li><a href="#h4">2 Next</a></li></ol></nav>`
	if got := paper.contents(); got != want {
		t.Errorf("contents\n got %s\nwant %s", got, want)
	}
	if link := paper.contentsLink(); !strings.Contains(link, `href="#contents"`) {
		t.Errorf("contents link %s", link)
	}
	// A subsection before any section opens at the first depth.
	paper = testPaper(map[string]any{"main_block_order": []any{"h2"}}, nodes)
	if got := paper.contents(); !strings.Contains(got, `<ol><li><a href="#h2">1.1 Setup</a></li></ol>`) {
		t.Errorf("orphan subsection %s", got)
	}
	// Entries of one level stand side by side, also where the level above them is skipped (papers/0116).
	paper = testPaper(map[string]any{"main_block_order": []any{"h1", "d1", "d2", "h2", "h4"}}, map[string]any{"h1": nodes["h1"], "h2": nodes["h2"],
		"h4": nodes["h4"], "d1": headingNode("a) One", "subsubsection"), "d2": headingNode("b) Two", "subsubsection")})
	if got := paper.contents(); !strings.Contains(got, `<ol><li><a href="#h1">1 Intro</a><ol><li><a href="#d1">a) One</a></li><li><a href="#d2">b) Two</a></li>`+
		`<li><a href="#h2">1.1 Setup</a></li></ol></li><li><a href="#h4">2 Next</a></li></ol>`) {
		t.Errorf("skipped level %s", got)
	}
	paper = testPaper(map[string]any{"main_block_order": []any{"p"}}, nodes)
	if paper.contents() != "" || paper.contentsLink() != "" {
		t.Error("contents without headings")
	}
}

// A document that keeps page decorations (decision 016, amendment 2026-11-17) still shows no
// source page notices after its text.
func TestAfterMainContentShowsNoPageNotices(t *testing.T) {
	row := map[string]any{"id": "n-1", "page": int64(1), "source": "latex-outputpage", "candidate": int64(1), "glyphs": int64(1), "text": "1"}
	paper := testPaper(map[string]any{"note_order": []any{}, "page_decorations": []any{row}}, nil)
	if got := paper.afterMainContent(); got != "" {
		t.Errorf("after main: %s", got)
	}
}

func paragraphNode(text string) map[string]any {
	return map[string]any{"type": "paragraph", "content": []any{map[string]any{"type": "text", "text": text}}}
}

// A paper with its own printed table of contents gets the generated contents at the top of the
// page, any other paper keeps it after the text; both have the banner link (the author, 2026-11-17,
// decision 095 amendments 3 and 4).
func TestContentsOpensThePageOfAPaperWithPrintedContents(t *testing.T) {
	nodes := map[string]any{"h1": headingNode("1 Intro", "section"), "t": paragraphNode("Contents"),
		"e1": paragraphNode("1 Intro 1"), "e2": paragraphNode("2 Next 4"), "p": paragraphNode("text")}
	printed := testPaper(map[string]any{"main_block_order": []any{"t", "e1", "e2", "h1"}}, nodes)
	if printed.contentsAtTop() == "" || printed.contentsAtEnd() != "" || printed.contentsLink() == "" {
		t.Errorf("printed contents: top %q end %q link %q", printed.contentsAtTop(), printed.contentsAtEnd(), printed.contentsLink())
	}
	plain := testPaper(map[string]any{"main_block_order": []any{"h1", "p"}}, nodes)
	if plain.contentsAtTop() != "" || plain.contentsAtEnd() == "" || plain.contentsLink() == "" {
		t.Errorf("plain: top %q end %q link %q", plain.contentsAtTop(), plain.contentsAtEnd(), plain.contentsLink())
	}
}

// The text paint maps to the theme's ink, a declared ink to its custom property, and any other
// color stays itself; the dark theme raises a faint ink to 4.5:1 and leaves readable ones alone.
func TestInkColorsAreThemedAndDarkInksLightened(t *testing.T) {
	paper := testPaper(map[string]any{"text_paint": map[string]any{"inks": []any{"#000080", "#ff0000", "#ffffaa"}}}, nil)
	for color, want := range map[string]string{textPaintColor: "var(--ink)", "#000080": "var(--ink-000080)", "rgb(200, 0, 0)": "rgb(200, 0, 0)", "#123456": "#123456"} {
		if got := paper.inkColor(color); got != want {
			t.Errorf("%s: %s, want %s", color, got, want)
		}
	}
	css := inksCSS(paper.doc)
	if !strings.Contains(css, "--ink-000080: #4a7ef6;") || !strings.Contains(css, `[data-theme="light"] { --ink-000080: #000080;`) {
		t.Errorf("inks css %s", css)
	}
	if !strings.Contains(css, "--ink-ffffaa: #ffffaa;") {
		t.Errorf("a readable ink changed in the dark theme: %s", css)
	}
}

// A text paint without colored text declares no inks: the page gets no ink properties.
func TestInksCSSIsEmptyWithoutColoredText(t *testing.T) {
	if css := inksCSS(testDoc(map[string]any{"text_paint": map[string]any{"color": "rgb(0, 0, 0)"}})); css != "" {
		t.Errorf("css %q", css)
	}
	if testPaper(map[string]any{"text_paint": map[string]any{}}, nil).inkColor("#000080") != "#000080" {
		t.Error("undeclared ink changed")
	}
}

// The browser checks force the light theme and read its ink as the default text color
// (browser.defaultTextColor, rgb(0, 0, 0)): the theme must keep that ink.
func TestLightThemeInkIsTheCheckedDefault(t *testing.T) {
	if !strings.Contains(lightTheme, "--ink: rgb(0, 0, 0);") {
		t.Fatalf("light theme ink changed: %s", lightTheme)
	}
}

// The contrast palettes are the stylesheet's backgrounds behind text, in both themes.
func TestContrastPalettesAreTheStylesheets(t *testing.T) {
	end := strings.Index(pageStyle, "\n")
	if end < 0 {
		t.Fatalf("pageStyle has no newline: %s", pageStyle)
	}
	dark := pageStyle[:end]
	for _, row := range []struct {
		css   string
		theme contrast.Theme
	}{{lightTheme, contrast.Light}, {dark, contrast.Dark}} {
		for kind, property := range map[string]string{"page": "--bg", "theorem": "--theorem-bg", "proof": "--proof-bg"} {
			if declaration := property + ": " + row.theme.Backgrounds[kind] + ";"; !strings.Contains(row.css, declaration) {
				t.Errorf("%s theme lacks %s", row.theme.Name, declaration)
			}
		}
	}
}

// A footnote call mark is a raised superscript, not a baseline digit (voronoi_prophet's "prophet1").
func TestNoteReferenceIsRaisedAboveTheBaseline(t *testing.T) {
	if !strings.Contains(pageStyle, `a[data-kind="note_reference"] { vertical-align: .4rem; line-height: 0; }`) {
		t.Errorf("the page style does not raise the footnote call mark")
	}
}

func TestNavNestedListSelectorPreservesEPUB3Compatibility(t *testing.T) {
	if !strings.Contains(pageStyle, "nav ol ol { padding-left: 1.5rem; }") {
		t.Errorf("pageStyle missing nested nav ol ol rule")
	}
	if strings.Contains(pageStyle, ":is(") || strings.Contains(pageStyle, "nolint") {
		t.Errorf("pageStyle contains unexpected selector or linter comment: %s", pageStyle)
	}
}

func TestContentsUsesImageAlternativesInHeadings(t *testing.T) {
	title := figure("figs/title.pdf", "10")
	title.span["alt"], title.span["long_description"] = "Methods & results", "All the steps."
	doc := figurePaper(title)
	image := fetchList(asMap(fetchMap(doc, "nodes")["n-0"]), "content")[0]
	decoration := map[string]any{"type": "image", "decorative": true, "alt": "Ornament"}
	logo := map[string]any{"type": "image", "external_link": "logo", "alt": "ORCID"}
	only, mixed := headingNode("", "section"), headingNode("", "section")
	only["content"] = []any{image}
	mixed["content"] = []any{map[string]any{"type": "text", "text": "Our "}, image, decoration, logo}
	displayed, _ := figures.Plan("../../..", doc)
	doc["main_block_order"] = []any{"h1", "h2"}
	p := testPaper(doc, map[string]any{"h1": only, "h2": mixed})
	p.figures = displayed
	for _, want := range []string{`<a href="#h1">Methods &amp; results</a>`, `<a href="#h2">Our Methods &amp; results</a>`} {
		if got := p.contents(); !strings.Contains(got, want) {
			t.Errorf("contents missing %q in %s", want, got)
		}
	}
}

// A subsection of the AMS classes opens its paragraph: its title is in the contents, a \paragraph's without a number is not.
func TestContentsListsNumberedRuninTitles(t *testing.T) {
	runin := func(number string) map[string]any {
		semantics := map[string]any{"counter": "subsection", "kind": "heading", "runin": true, "title_spans": int64(2)}
		if number != "" {
			semantics["printed_number"] = number
		}
		words := []any{}
		for _, text := range []string{number + ".", " Arc spaces.", " Let there be one."} {
			words = append(words, map[string]any{"type": "text", "text": text})
		}
		return map[string]any{"type": "paragraph", "content": words, "semantics": semantics}
	}
	nodes := map[string]any{"h1": headingNode("1 Intro", "section"), "s": runin("1.1"), "p": runin("")}
	paper := testPaper(map[string]any{"main_block_order": []any{"h1", "s", "p"}}, nodes)
	if got := paper.contents(); !strings.Contains(got, `1 Intro</a><ol><li><a href="#s">1.1. Arc spaces</a></li></ol></li></ol>`) {
		t.Errorf("contents %s", got)
	}
	if alone := testPaper(map[string]any{"main_block_order": []any{"s"}}, nodes).contents(); alone != "" {
		t.Errorf("contents without a heading: %s", alone)
	}
}

// The entry "Results 2" of \section[Results]{Preliminary results} has the words of another section, whose own entry is there too.
func TestTwoEntriesForOneHeadingLeadNowhere(t *testing.T) {
	nodes := map[string]any{"t": paragraphNode("Contents"), "e1": paragraphNode("Results 2"), "e2": paragraphNode("Results 3"),
		"e3": paragraphNode("Outlook 4"), "h1": headingNode("Preliminary results", "section"), "h2": headingNode("Results", "section"),
		"h3": headingNode("Outlook", "section")}
	paper := testPaper(map[string]any{"main_block_order": []any{"t", "e1", "e2", "e3", "h1", "h2", "h3"}}, nodes)
	for entry, want := range map[string]string{"e1": "", "e2": "", "e3": "h3"} {
		if got := paper.contentsTarget(entry); got != want {
			t.Errorf("%s leads to %q, want %q", entry, got, want)
		}
	}
}

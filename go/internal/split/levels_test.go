package split

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/pagetree"
)

// A run-in title is a heading of the page: the split moves its aria-level with the h1 to h6 elements, the
// check moves it back, and a level that would leave 1 to 6 is refused, never clamped.
func TestRunInLevelsShiftWithTheHeadings(t *testing.T) {
	source := `<main><h3>A</h3><p><span class="runin-heading" role="heading" aria-level="5">Run.</span> text</p></main>`
	file := levelled(pagetree.Parse(source), nil)
	html := pagetree.HTML(file)
	for _, want := range []string{`<h1 data-split-levels="2">A</h1>`, `aria-level="3"`} {
		if !strings.Contains(html, want) {
			t.Errorf("the file lacks %s: %s", want, html)
		}
	}
	if err := unlevelled(file); err != nil {
		t.Fatalf("unlevelled: %v", err)
	}
	if got := pagetree.HTML(file); got != pagetree.HTML(pagetree.Parse(source)) {
		t.Errorf("the undo gives %s, not the page", got)
	}
	if err := shiftLevels(pagetree.Parse(source), 2); err == nil {
		t.Errorf("a run-in shifted to level 7 was accepted")
	}
	shallow := pagetree.Parse(`<main><h3>A</h3><span role="heading" aria-level="2">R</span></main>`)
	if got := levelled(shallow, nil); strings.Contains(pagetree.HTML(got), LevelsAttribute) {
		t.Errorf("a run-in above the first heading's level was shifted: %s", pagetree.HTML(got))
	}
}

// The heading-number switch: a chapter whose number the collector saw print has a number line only when the line
// reads as that number ("Chapter 2" printed, "2" set above the title); a chapter observed unnumbered has none, its
// one-word first heading is a title. Without a printed number the legacy reading joins any one-word opening.
func TestChapterNumberLineUsesThePrintedNumber(t *testing.T) {
	document := bookDocument(bookCounters)
	nodes := document["nodes"].(map[string]any)
	nodes["h3a"].(map[string]any)["semantics"].(map[string]any)["printed_number"] = "Chapter 2"
	nodes["h2a"].(map[string]any)["semantics"].(map[string]any)["printed_number"] = ""
	files, reason := Write(document, bookPage)
	if files == nil {
		t.Fatalf("no split: %s", reason)
	}
	if !strings.Contains(files[5].HTML, `<h1 id="h3b" aria-label="2 Packing">Packing</h1>`) {
		t.Errorf("chapter 2 lost its number line")
	}
	if strings.Contains(files[4].HTML, `data-split-number`) {
		t.Errorf("an unnumbered chapter has a number line")
	}
	if err := Check(bookPage, files); err != nil {
		t.Fatalf("check: %v", err)
	}
}

// A chapter's file opens with its title as the page's h1, the number heading hidden from assistive
// technology and the title named "2 Packing"; the whole page keeps its levels, and Check proves the
// shift exact (decision 196, item 15).
func TestChapterFileHeadingsStartAtH1(t *testing.T) {
	files, reason := Write(bookDocument(bookCounters), bookPage)
	if files == nil {
		t.Fatalf("no split: %s", reason)
	}
	chapter := files[5].HTML
	for _, want := range []string{`<h1 id="h3a" aria-hidden="true" data-split-number="" data-split-levels="1">2</h1>`,
		`<h1 id="h3b" aria-label="2 Packing">Packing</h1>`} {
		if !strings.Contains(chapter, want) {
			t.Errorf("chapter lacks %s", want)
		}
	}
	if before, _, _ := strings.Cut(chapter, "<template"); strings.Contains(before, "<h2") {
		t.Errorf("chapter keeps an h2")
	}
	if err := Check(bookPage, files); err != nil {
		t.Fatalf("check: %v", err)
	}
	broken := make([]File, len(files))
	copy(broken, files)
	broken[5].HTML = strings.Replace(chapter, `aria-label="2 Packing"`, `aria-label="Packing"`, 1)
	if err := Check(bookPage, broken); err == nil {
		t.Errorf("a title not named after its number passed the check")
	}
	uneven := strings.Replace(chapter, `<h1 id="h3b"`, `<h2 id="h3b"`, 1)
	broken[5].HTML = strings.Replace(uneven, `Packing</h1>`, `Packing</h2>`, 1)
	if err := Check(bookPage, broken); err == nil {
		t.Errorf("an uneven shift passed the check")
	}
}

func TestSplitChapterTitleUsesAlternatives(t *testing.T) {
	const contents = `<img src="figs/axis.png" alt="Cost &amp; risk"/> for <math alttext="x^2"><msup><mi>x</mi><mn>2</mn></msup></math>`
	page := strings.Replace(bookPage, ">Packing</h2>", ">"+contents+"</h2>", 1)
	files, reason := Write(bookDocument(bookCounters), page)
	if files == nil {
		t.Fatalf("no split: %s", reason)
	}
	if files[5].Title != "2 Cost & risk for x^2" || !strings.Contains(files[5].HTML, `aria-label="2 Cost &amp; risk for x^2"`) ||
		!strings.Contains(files[4].HTML, "2 Cost &amp; risk for x^2") {
		t.Errorf("chapter heading or navigation lost an alternative: %q", files[5].Title)
	}
	if err := Check(page, files); err != nil {
		t.Fatalf("chapter did not round-trip: %v", err)
	}
	files[5].HTML = strings.Replace(files[5].HTML, `aria-label="2 Cost &amp; risk for x^2"`, `aria-label="2 for x2"`, 1)
	if err := Check(page, files); err == nil {
		t.Error("lost alternative passed split validation")
	}
}

func TestImageTitlePreservesExistingChapterURL(t *testing.T) {
	unit := chapter(t, "Study of ")
	heading := unit.content[0].Children[0]
	heading.Children = append(heading.Children, &pagetree.Node{Name: "img", Attrs: []pagetree.Attribute{{Name: "alt", Value: "cells"}}})
	name, title := newNamer(nil).name(unit)
	if name != "study-of.html" || title != "Study of cells" {
		t.Errorf("got %q and %q", name, title)
	}
}

func TestChapterNumberWithContentStaysExposed(t *testing.T) {
	for _, first := range []string{
		`2<img src="axis.png" alt="Cost and risk"/>`,
		`2<a href="#title"><img alt="" src="logo.png"/></a>`,
		`<a href="#title">2</a>`,
	} {
		source := `<main><h2 id="n">` + first + `</h2><h2 id="title">Packing</h2></main>`
		file := levelled(pagetree.Parse(source), nil)
		if strings.Contains(pagetree.HTML(file), "aria-hidden") || strings.Contains(pagetree.HTML(file), NumberAttribute) {
			t.Errorf("masked a meaningful number line: %s", first)
		}
		if err := unlevelled(file); err != nil || pagetree.HTML(file) != pagetree.HTML(pagetree.Parse(source)) {
			t.Errorf("round-trip failed: %v", err)
		}
	}
}

func TestHeadingDoesNotRepeatFormulaLink(t *testing.T) {
	const formula = `<span data-kind="math"><math alttext="Rule 3"><mtext>Rule 3</mtext></math><a data-math-reference="" href="#n">3</a></span>`
	source := `<main><h2 id="n">2</h2><h2>Using ` + formula + ` and <a href="#n">4</a></h2></main>`
	file := levelled(pagetree.Parse(source), nil)
	if !strings.Contains(pagetree.HTML(file), `aria-label="2 Using Rule 3 and 4"`) {
		t.Errorf("wrong joined name: %s", pagetree.HTML(file))
	}
	if err := unlevelled(file); err != nil || pagetree.HTML(file) != pagetree.HTML(pagetree.Parse(source)) {
		t.Errorf("round-trip failed: %v", err)
	}
}

func TestNumberBeforeDecorationStaysVisible(t *testing.T) {
	for _, attrs := range []string{`aria-hidden="true"`, `hidden="hidden"`} {
		const start = `<section><h2 id="n">1</h2><h2 `
		file := levelled(pagetree.Parse(start+attrs+`>---</h2></section>`), nil)
		if strings.Contains(pagetree.HTML(file), NumberAttribute) {
			t.Errorf("number hidden with a hidden title: %s", pagetree.HTML(file))
		}
	}
}

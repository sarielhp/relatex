package html

import (
	"slices"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/frontpage"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/stylemodel"
)

func TestNoticesOfTheFirstPage(t *testing.T) {
	names := []string{"On VICReg", "Ann Lee"}
	for _, test := range []struct{ printed, want []string }{
		{[]string{"NIKHEF 2014-015"}, []string{"NIKHEF 2014-015"}},
		{[]string{"MNRAS 000, 1–26 Compiled using MNRAS L", "A", "T", "E", "X style file v3.0", "© 2017 The Authors"},
			[]string{"MNRAS 000, 1–26 Compiled using MNRAS LaTeX style file v3.0", "© 2017 The Authors"}},
		{[]string{"©", "Copyright owned by the authors.", "https://pos.sissa.it/"}, []string{"© Copyright owned by the authors.", "https://pos.sissa.it/"}},
		{[]string{"CALT-TH-2026-025", ",", "KA-TP-14-2026"}, []string{"CALT-TH-2026-025", "KA-TP-14-2026"}},
		{[]string{": Preprint submitted to Elsevier Page 1 of 21"}, []string{"Preprint submitted to Elsevier"}},
		{[]string{"Published at ICLR 2024", "1", "Published at ICLR 2024"}, []string{"Published at ICLR 2024"}},
		{[]string{"ON VICREG 1", "Ann Lee and", "Article number, page 1 of 9", "1 of 12", "p-1", "iv 1"}, []string{"iv"}},
	} {
		rows := []frontpage.Decoration{{Page: 2, Source: "latex-outputpage", Text: "a later page"}, {Page: 1, Source: "background", Text: "DRAFT"}}
		for _, text := range test.printed {
			rows = append(rows, frontpage.Decoration{Page: 1, Source: "latex-outputpage", Text: text})
		}
		if got, _ := frontpage.HeadNotices(rows, names); !slices.Equal(got, test.want) {
			t.Errorf("%q: got %q, want %q", test.printed, got, test.want)
		}
	}
}

func TestNoticesStandInTheBanner(t *testing.T) {
	page := &Paper{doc: &paperdoc.Document{Frontmatter: &frontpage.Frontmatter{Title: "On VICReg", Decorations: []frontpage.Decoration{
		{Page: 1, Source: "latex-outputpage", Text: "ADP-12 & DESY"}, {Page: 1, Source: "latex-outputpage", Text: "On VICReg"}}}}}
	want := `<div class="print-notices" role="note" aria-label="From the first printed page"><p>ADP-12 &amp; DESY</p></div>`
	if got := page.firstPageNotices(); got != want {
		t.Errorf("got %s", got)
	}
}

// The copyright of the IEEE may be set as the page's background, as a watermark is.
func TestSmallPrintBehindThePageIsANotice(t *testing.T) {
	run := func(size int64) frontpage.DecorationRun {
		return frontpage.DecorationRun{Text: "x", HasStyle: true, Style: &stylemodel.Style{SizeSP: size << 16}}
	}
	rows := []frontpage.Decoration{{Page: 1, Source: "background", Text: "© 2020 IEEE", Runs: []frontpage.DecorationRun{run(8)}}, {Page: 1, Source: "background", Text: "DRAFT", Runs: []frontpage.DecorationRun{run(60)}},
		{Page: 1, Source: "background", Text: "no size"}}
	if got, _ := frontpage.HeadNotices(rows, nil); !slices.Equal(got, []string{"© 2020 IEEE"}) {
		t.Errorf("%q", got)
	}
}

func TestTheAddressesOfANoticeAreLinks(t *testing.T) {
	for notice, want := range map[string]string{
		"See https://doi.org/10.1145/1.2.":  `See <a href="https://doi.org/10.1145/1.2" rel="noopener noreferrer">https://doi.org/10.1145/1.2</a>.`,
		"(https://pos.sissa.it/) A & B":     `(<a href="https://pos.sissa.it/" rel="noopener noreferrer">https://pos.sissa.it/</a>) A &amp; B`,
		"no address: http:// or doi":        "no address: http:// or doi",
		"works. DOI: 10.1109/ICIP4.2020.9.": `works. DOI: <a href="https://doi.org/10.1109/ICIP4.2020.9" rel="noopener noreferrer">10.1109/ICIP4.2020.9</a>.`,
		"pages 10.1109/5 of":                "pages 10.1109/5 of",
	} {
		if got := withAddresses(notice); got != want {
			t.Errorf("%q: got %s, want %s", notice, got, want)
		}
	}
}

// The copyright block stands after the text, its picture and recorded link before and around its words.
func TestTheCopyrightNoticeStandsInTheFooter(t *testing.T) {
	style := &stylemodel.Style{Shape: "it", Series: "m"}
	page := &Paper{doc: &paperdoc.Document{Frontmatter: &frontpage.Frontmatter{Decorations: []frontpage.Decoration{
		{Page: 1, Source: "acmart-copyright", Text: "This work is licensed.",
			Links: []frontpage.DecorationLink{{Start: 0, End: 22, Href: "https://creativecommons.org/licenses/by/4.0"}}},
		{Page: 1, Source: "acmart-copyright", Text: "HOUSE, Springfield", HasRuns: true, Runs: []frontpage.DecorationRun{
			{Text: "HOUSE, Springfield", HasStyle: true, Style: style}}}}}}}
	if got := page.firstPageNotices(); got != "" {
		t.Errorf("banner: %s", got)
	}
	want := `<footer class="print-foot" lang="en"><div class="print-notices" role="note" aria-label="From the foot of the first printed page">` +
		`<p><a href="https://creativecommons.org/licenses/by/4.0" rel="noopener noreferrer">This work is licensed.</a></p>` +
		`<p><i>HOUSE, Springfield</i></p></div></footer>`
	if got := page.pageFooter(); got != want && got != strings.Replace(want, ` lang="en"`, "", 1) {
		t.Errorf("got %s", got)
	}
}

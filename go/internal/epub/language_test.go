package epub

import (
	"strings"
	"testing"
)

func TestEPUBLanguagesAcrossChapterBoundaries(t *testing.T) {
	input := strings.NewReplacer(
		`See <a href="#p2">two</a>`, `<span lang="fr">Bonjour</span> <a lang="it" href="#p2">due</a>`,
		`<a href="#h1">One</a>`, `<a href="#h1"><span lang="fr-CA">Un</span></a>`,
		`<h2 id="h2">`, `<h2 id="h2" lang="es">`,
		`<math><mi>x</mi></math>`, `<math xml:lang="la"><mi>x</mi></math><svg xml:lang="pt"><text>Olá</text></svg>`,
	).Replace(samplePage)
	page := preparePage(input)
	docs, _ := splitPage(page, nil)
	section := page.xhtml(docs[1])
	wellFormed(t, "first section", section)
	for _, want := range []string{
		`<span lang="fr" xml:lang="fr">Bonjour</span>`,
		`<a lang="it" href="section-2.xhtml#p2" xml:lang="it">due</a>`,
		`<math xml:lang="la"`, `<svg xml:lang="pt"`,
	} {
		if !strings.Contains(section, want) {
			t.Errorf("missing %s in first section", want)
		}
	}
	nav := navigation(page, docs, []pageEntry{{href: "section-1.xhtml#p1", label: "1"}}, page.title())
	wellFormed(t, "multilingual navigation", nav)
	for _, want := range []string{
		`lang="de" xml:lang="de"`,
		`<h1 lang="en" xml:lang="en">Contents</h1>`,
		`<a href="section-1.xhtml#h1"><span lang="fr-CA" xml:lang="fr-CA">Un</span></a>`,
		`<a href="section-2.xhtml#h2" lang="es" xml:lang="es">y</a>`,
		`id="landmarks" hidden="hidden" lang="en" xml:lang="en">`,
		`<h2 lang="en" xml:lang="en">Pages</h2>`,
	} {
		if !strings.Contains(nav, want) {
			t.Errorf("missing %s in navigation", want)
		}
	}
}

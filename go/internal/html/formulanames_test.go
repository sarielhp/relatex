package html

import "testing"

func formulaPaper() *Paper {
	paper := testPaper(map[string]any{}, map[string]any{
		"m": map[string]any{"id": "m", "type": "math", "mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>h</mi><mo>→</mo><mi>b</mi></math>`},
	})
	paper.doc.Language = map[string]any{"tag": "en", "source": "babel"}
	return paper
}

const formulaMarkup = `<span data-kind="math"><math id="m" alttext="h → b"><mi>h</mi><mo>→</mo><mi>b</mi></math></span>`

func TestAHeadingIsNamedWithItsFormula(t *testing.T) {
	for _, tc := range []struct{ content, tag, want string }{
		{"6.1 " + formulaMarkup + " decays", "en", ` aria-label="6.1 h right arrow b decays"`},
		{"6.1 " + formulaMarkup + " decays", "de", ` aria-label="6.1 h → b decays"`},
		{"A " + formulaMarkup + `-term<a data-kind="note_reference">1</a><span aria-hidden="true">x</span>`, "en", ` aria-label="A h right arrow b-term"`},
		{"6.1 No formula", "en", ""},
		{"SSIM" + formulaMarkup + "2" + formulaMarkup + formulaMarkup, "en", ` aria-label="SSIM h right arrow b 2 h right arrow b h right arrow b"`},
		{formulaMarkup, "en", ""},
		{`6 <img data-kind="image" alt="A &amp; B"/>` + formulaMarkup, "en", ` aria-label="6 A &amp; B h right arrow b"`},
	} {
		paper := formulaPaper()
		paper.doc.Language["tag"] = tc.tag
		if got := paper.formulaName(tc.content, nil); got != tc.want {
			t.Errorf("%s: %s, want %s", tc.content, got, tc.want)
		}
	}
}

func TestARunInTitleIsNamedWithItsFormula(t *testing.T) {
	title := runinTitle{spans: 1, level: 3}
	html := title.edge(0) + `<span>Sub-` + formulaMarkup + ` processes</span></span><span> We say.</span>`
	want := `<span class="runin-heading" role="heading" aria-level="3" aria-label="Sub-h right arrow b processes">` + html[len(title.edge(0)):]
	if got := formulaPaper().namedTitle(title, html, nil); got != want {
		t.Errorf("%s\nwant\n%s", got, want)
	}
	if got := formulaPaper().namedTitle(runinTitle{}, html, nil); got != html {
		t.Errorf("no title: %s", got)
	}
}

package html

import (
	"strings"
	"testing"
)

// A decorated text span (text-mode \underline and soul's \ul underline, soul's \st strikes out;
// decision 134) carries its decoration twice: as CSS the reader sees and as data-decoration the
// browser inventory reads back, and checks against the painted line. A plain span carries neither.
func TestRenderSpanDecoratesUnderlinedAndStruckText(t *testing.T) {
	paper := testPaper(nil, nil)
	for decoration, css := range map[string]string{"underline": "text-decoration:underline", "strike": "text-decoration:line-through"} {
		got := paper.renderSpan(testSpan(map[string]any{"type": "text", "text": "word", "decoration": decoration}))
		if !strings.Contains(got, `data-decoration="`+decoration+`"`) || !strings.Contains(got, css) {
			t.Errorf("%s span = %s", decoration, got)
		}
	}
	if plain := paper.renderSpan(testSpan(map[string]any{"type": "text", "text": "word"})); strings.Contains(plain, "decoration") {
		t.Errorf("plain span = %s", plain)
	}
}

// A citation number TeX set raised (script super) is raised in place: its own element carries
// vertical-align:super and data-script, which the browser inventory reads back against the computed
// style; its link stays the element. A plain span carries neither.
func TestRenderSpanRaisesSuperscriptCitationNumbers(t *testing.T) {
	paper := testPaper(nil, nil)
	got := paper.renderSpan(testSpan(map[string]any{"type": "text", "text": "12", "script": "super"}))
	if !strings.Contains(got, `data-script="super"`) || !strings.Contains(got, "vertical-align:super") || strings.Count(got, "<") != 2 {
		t.Errorf("superscript span = %s", got)
	}
	styled := scriptSpan(`<a href="#n-1" style="font-size:0.7rem" data-kind="text">12</a>`, "super")
	if styled != `<a href="#n-1" style="vertical-align:super;font-size:0.7rem" data-script="super" data-kind="text">12</a>` {
		t.Errorf("styled superscript = %s", styled)
	}
	sub := paper.renderSpan(testSpan(map[string]any{"type": "text", "text": "2", "script": "sub"}))
	if !strings.Contains(sub, `data-script="sub"`) || !strings.Contains(sub, "vertical-align:sub") || strings.Count(sub, "<") != 2 {
		t.Errorf("subscript span = %s", sub)
	}
	if plain := paper.renderSpan(testSpan(map[string]any{"type": "text", "text": "12"})); strings.Contains(plain, "super") {
		t.Errorf("plain span = %s", plain)
	}
}

func TestScriptKeepsExternalLinkOnOriginalSpan(t *testing.T) {
	const url = "https://orcid.org/0000-0002-6554-0310"
	for _, script := range []string{"super", "sub"} {
		span := map[string]any{"type": "text", "text": " " + url, "script": script, "external_link": "orcid"}
		space := map[string]any{"block": "b", "span": int64(0), "start": int64(0), "text": " ", "id": "blank", "href": url}
		link := map[string]any{"block": "b", "span": int64(0), "start": int64(1), "text": url, "id": "named", "href": url}
		p := textLinkPaper(span, space, link)
		got := p.renderSpan(p.doc.Nodes["b"].Content[0])
		if !strings.Contains(got, `data-script="`+script+`"`) || strings.Count(got, "<a ") != 1 ||
			!strings.Contains(got, `> <a data-external-link="named" href="`+url+`" rel="noopener noreferrer">`+url+`</a></span>`) {
			t.Errorf("%s link = %s", script, got)
		}
	}
}

func TestFormulaCellLinkIsNamedAndOutsideMath(t *testing.T) {
	const box = "Using Inequality 3"
	node := map[string]any{"id": "m", "type": "math", "mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML"><mtext>` + box + "</mtext></math>",
		"content": []any{map[string]any{"type": "reference", "label": "ineq", "text": "3", "mtext": box, "target": "cell"}}}
	p := testPaper(nil, map[string]any{"m": node})
	got := p.renderSpan(testSpan(map[string]any{"type": "math", "node": "m"}))
	if strings.Count(got, "<a ") != 1 || !strings.Contains(got, `<mtext>Using Inequality 3</mtext>`) ||
		!strings.Contains(got, `</math><a data-math-reference="" href="#cell" aria-label="Using Inequality 3">3</a></span>`) {
		t.Fatalf("math or cell link changed: %s", got)
	}
}

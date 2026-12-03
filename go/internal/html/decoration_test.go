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
	styled := superscript(`<a href="#n-1" style="font-size:0.7rem" data-kind="text">12</a>`)
	if styled != `<a href="#n-1" style="vertical-align:super;font-size:0.7rem" data-script="super" data-kind="text">12</a>` {
		t.Errorf("styled superscript = %s", styled)
	}
	if plain := paper.renderSpan(testSpan(map[string]any{"type": "text", "text": "12"})); strings.Contains(plain, "super") {
		t.Errorf("plain span = %s", plain)
	}
}

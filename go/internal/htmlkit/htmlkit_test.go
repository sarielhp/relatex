package htmlkit

import (
	"strings"
	"testing"
)

func TestEscapeReplacesTheFiveHTMLCharacters(t *testing.T) {
	if got := Escape(`<a href="x">'&'</a>`); got != "&lt;a href=&quot;x&quot;&gt;&#39;&amp;&#39;&lt;/a&gt;" {
		t.Fatalf("Escape = %s", got)
	}
}

func TestRuleCSSStandsTheBoxOnItsDepth(t *testing.T) {
	span := map[string]any{"width_sp": int64(65_536), "height_sp": int64(26_214), "depth_sp": int64(0)}
	want := "display:inline-block;width:1.328352px;height:0.531333px;vertical-align:0.000000px;background:currentColor"
	if got := RuleCSS(span); got != want {
		t.Fatalf("RuleCSS = %s", got)
	}
	span["margin_left_sp"], span["margin_right_sp"], span["color"] = int64(0), 1.5, "#ff0000"
	want = "display:inline-block;width:1.328352px;height:0.531333px;vertical-align:0.000000px;background:#ff0000" +
		";margin:0 0.000030px 0 0.000000px"
	if got := RuleCSS(span); got != want {
		t.Fatalf("RuleCSS with margins = %s", got)
	}
}

func TestSourceFontsCSSLinksEachFamilyOnce(t *testing.T) {
	file := map[string]any{"name": "a.otf", "format": "opentype"}
	document := map[string]any{"fonts": map[string]any{"items": []any{
		map[string]any{"css_family": "A", "file": file},
		map[string]any{"css_family": "A", "file": file},
		map[string]any{"css_family": "B", "file": nil},
	}}}
	want := `@font-face{font-family:"A";src:url("fonts/a.otf") format("opentype");font-display:swap;}`
	if got := SourceFontsCSS(document); got != want {
		t.Fatalf("SourceFontsCSS = %s", got)
	}
	if got := SourceFontsCSS(map[string]any{}); got != "" {
		t.Fatalf("SourceFontsCSS without fonts = %q", got)
	}
}

func TestSourceFontsCSSEscapesFamilyAndFileName(t *testing.T) {
	file := map[string]any{"name": `bad"font&name</style>.otf`, "format": "opentype"}
	document := map[string]any{"fonts": map[string]any{"items": []any{
		map[string]any{"css_family": `Evil"</style>`, "file": file},
	}}}
	got := SourceFontsCSS(document)
	if strings.Contains(got, "</style>") || strings.Contains(got, `bad"font`) {
		t.Fatalf("SourceFontsCSS failed to escape: %s", got)
	}
}

func TestContrastGapsChecksInkAndTargetWithRGB(t *testing.T) {
	css := `:root { --bg: #1b1d22; --ink: #e9e6df; --muted: #a8a59e; --link: #8ab4f8; --rule: #767b85; --card: #262a31; --target: #5a4f1a; --theorem: #5b8def; --theorem-bg: #202836; --proof: #6fae5c; --proof-bg: #1f2a21; --focus: #8ab4f8; --alert: #e06c5f; }
:root[data-theme="light"] { --bg: #faf9f6; --ink: rgb(0, 0, 0); --muted: #5c5f66; --link: #174f86; --rule: #858585; --card: #fff; --target: #fff1bd; --theorem: #2f6fd6; --theorem-bg: #eef3fb; --proof: #4f9a3c; --proof-bg: #eef7ea; --focus: #174f86; --alert: #c0392b; }`
	gaps := ContrastGaps(css)
	foundLinkTarget, foundMutedTarget := false, false
	for _, g := range gaps {
		if g.Theme == "light" {
			t.Errorf("unexpected light gap: %+v", g)
		}
		if g.Theme == "dark" && g.Foreground == "--link" && g.Background == "--target" {
			foundLinkTarget = true
		}
		if g.Theme == "dark" && g.Foreground == "--muted" && g.Background == "--target" {
			foundMutedTarget = true
		}
	}
	if !foundLinkTarget || !foundMutedTarget {
		t.Fatalf("expected dark --link/--muted on --target gaps, got %+v", gaps)
	}
}

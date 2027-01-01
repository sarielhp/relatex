package epub

import (
	"strings"
	"testing"
)

func TestGroundWithoutColourPaintsOnlyADefinedFill(t *testing.T) {
	rule := func(height, margin, more string) string {
		return `<span data-kind="rule" data-width-sp="4000000" data-height-sp="` + height + `" data-depth-sp="0" ` + more +
			`data-margin-left-sp="0" data-margin-right-sp="` + margin + `" style="background:currentColor"></span>`
	}
	onFill := `<span data-fill-box="000000" data-kind="text">white</span>`
	for name, test := range map[string]struct {
		rule   string
		ground bool
	}{
		"black box":     {rule("800000", "-4000000", "") + onFill, true},
		"joined text":   {rule("800000", "-4000000", "") + `<span data-join="">` + onFill + `</span>`, true},
		"formula":       {rule("800000", "-4000000", "") + `<span data-kind="math"><math><mi>x</mi></math></span>`, true},
		"phantom box":   {rule("800000", "-4000000", "") + `<span data-kind="text"> after.</span>`, false},
		"tilde box":     {rule("393216", "-4000000", "") + `<span data-kind="text" data-fill-box="000000">&#160;&#160;</span>`, false},
		"QED square":    {rule("675676", "-4000000", ""), false},
		"next rule":     {rule("800000", "-4000000", "") + rule("800000", "0", "") + onFill, false},
		"plain rule":    {rule("800000", "0", "") + onFill, false},
		"thin overlap":  {rule("26214", "-4000000", "") + onFill, false},
		"coloured fill": {rule("800000", "-4000000", `data-color="#ffff00" `) + onFill, false},
	} {
		page := preparePage(`<html><head><title>t</title></head><body><p>` + test.rule + `</p></body></html>`)
		got := page.xhtml(contentDocument{name: FirstDocument, body: page.body.Children})
		marked := strings.Contains(got, `data-fill-box="000000"`) && strings.Contains(got, "var(--fill-000000,transparent)")
		if marked != test.ground {
			t.Errorf("%s: ground %v, want %v:\n%s", name, marked, test.ground, got)
		}
	}
}

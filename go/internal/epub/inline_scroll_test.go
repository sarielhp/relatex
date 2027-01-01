package epub

import (
	"strings"
	"testing"
)

func inlineMath(n int) string {
	return `<span data-kind="math"><math><mi>` + strings.Repeat("a", n) + `</mi></math></span>`
}

func TestInlineMathScrollable(t *testing.T) {
	tests := []struct {
		name    string
		html    string
		want    int
		custom  bool
		display bool
	}{
		{
			name: "wide inline",
			html: `<html><head><title>t</title></head><body><p>See ` + inlineMath(45) + ` here.</p></body></html>`,
			want: 1,
		},
		{
			name: "inline as wide as the column",
			html: `<html><head><title>t</title></head><body><p>See ` + inlineMath(29) + ` here.</p></body></html>`,
			want: 0,
		},
		{
			name: "short inline",
			html: `<html><head><title>t</title></head><body><p>See ` + inlineMath(5) + ` here.</p></body></html>`,
			want: 0,
		},
		{
			name: "aria-hidden inline",
			html: `<html><head><title>t</title></head><body><p>See <span aria-hidden="true">` + inlineMath(45) + `</span> here.</p></body></html>`,
			want: 0,
		},
		{
			name: "hidden inline",
			html: `<html><head><title>t</title></head><body><div hidden>` + inlineMath(45) + `</div></body></html>`,
			want: 0,
		},
		{
			name: "inline containing link",
			html: `<html><head><title>t</title></head><body><p>See <span data-kind="math"><math><mi>` +
				strings.Repeat("a", 45) + `</mi></math><a href="#x">x</a></span> here.</p></body></html>`,
			want: 0,
		},
		{
			name: "inline link wrapper",
			html: `<html><head><title>t</title></head><body><p>See <a href="#x" data-kind="math"><math><mi>` +
				strings.Repeat("a", 45) + `</mi></math></a> here.</p></body></html>`,
			want: 0,
		},
		{
			name: "custom inline label",
			html: `<html><head><title>t</title></head><body><p>See <span data-kind="math" aria-label="Custom"><math><mi>` +
				strings.Repeat("a", 45) + `</mi></math></span> here.</p></body></html>`,
			want:   1,
			custom: true,
		},
		{
			name: "wide display unchanged",
			html: `<html><head><title>t</title></head><body><div class="display_math">` +
				`<span data-kind="math"><math display="block"><mi>` + strings.Repeat("a", 45) +
				`</mi></math></span><span data-kind="text">(7)</span></div></body></html>`,
			want:    1,
			display: true,
		},
		{
			name: "short display",
			html: `<html><head><title>t</title></head><body><div class="display_math">` +
				`<span data-kind="math"><math display="block"><mi>` + strings.Repeat("a", 5) +
				`</mi></math></span><span data-kind="text">(7)</span></div></body></html>`,
			want: 0,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := preparePage(tc.html)
			out := p.xhtml(contentDocument{name: FirstDocument, body: p.body.Children})
			if got := strings.Count(out, `tabindex="0"`); got != tc.want {
				t.Errorf("tabindex count = %d, want %d: %s", got, tc.want, out)
			}
			if tc.display {
				if !strings.Contains(out, `aria-label="Equation (7)"`) {
					t.Errorf("display math missing its name: %s", out)
				}
				if !strings.Contains(out, `role="group"`) {
					t.Errorf("display math missing group role: %s", out)
				}
				return
			}
			if tc.custom {
				if !strings.Contains(out, `aria-label="Custom"`) {
					t.Errorf("custom aria-label not preserved: %s", out)
				}
				if strings.Contains(out, "Formula, scrollable") {
					t.Errorf("inline math gained scrollable label: %s", out)
				}
				if strings.Contains(out, "role=") {
					t.Errorf("inline math gained role: %s", out)
				}
				return
			}
			if strings.Contains(out, `role="group"`) {
				t.Errorf("inline math gained group role: %s", out)
			}
			if strings.Contains(out, "aria-label=") {
				t.Errorf("inline math gained aria-label: %s", out)
			}
		})
	}
}

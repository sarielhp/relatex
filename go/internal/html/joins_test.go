package html

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func joinSpans(parts ...any) []*paperdoc.Span {
	content := []*paperdoc.Span{}
	for _, part := range parts {
		if text, ok := part.(string); ok {
			content = append(content, testSpan(map[string]any{"type": "text", "text": text}))
		} else if size, ok := part.(int64); ok {
			content = append(content, testSpan(map[string]any{"type": "image", "width_sp": size, "height_sp": size, "depth_sp": int64(0)}))
		} else {
			content = append(content, testSpan(map[string]any{"type": "math"}))
		}
	}
	return content
}

// joinedHTML renders the spans as the paragraph loop does: a text piece is <t>…</t>, a formula <m/>.
func joinedHTML(content []*paperdoc.Span) string {
	var joins joinRun
	var out strings.Builder
	for index, span := range content {
		html, split := joins.text(content, index, func(piece string, cont bool) string {
			if cont {
				return "<c>" + piece + "</c>"
			}
			return "<t>" + piece + "</t>"
		})
		switch {
		case span.Type == "math":
			html = joins.formula(content, index, "<m/>")
		case span.Type == "image":
			html = joins.icon(content, index, "<i/>")
		case !split:
			html = "<t>" + *span.Text + "</t>"
		}
		out.WriteString(html)
	}
	return out.String()
}

func TestJoinsKeepPunctuationWithItsFormula(t *testing.T) {
	const open = "<span data-join>"
	cases := []struct {
		name    string
		content []*paperdoc.Span
		want    string
	}{
		{"period after a formula", joinSpans("of ", 1, ". However, we"),
			"<t>of </t>" + open + "<m/><t>.</t></span><c> However, we</c>"},
		{"comma alone", joinSpans(1, ","), open + "<m/><t>,</t></span>"},
		{"space after a formula", joinSpans("of ", 1, " However"), "<t>of </t><m/><t> However</t>"},
		{"opening bracket before a formula", joinSpans("see (", 1, ") now"),
			"<t>see </t>" + open + "<c>(</c><m/><t>)</t></span><c> now</c>"},
		{"opening quote before a formula", joinSpans("say “", 1, "”."),
			"<t>say </t>" + open + "<c>“</c><m/><t>”.</t></span>"},
		{"word before a formula", joinSpans("of ", 1), "<t>of </t><m/>"},
		{"raised number at a name", joinSpans("Anna Varri", 1, " and"), "<t>Anna </t>" + open + "<c>Varri</c><m/></span><t> and</t>"},
		{"hyphen before a formula", joinSpans("the non-", 1), "<t>the non-</t><m/>"},
		{"formula between two joined marks", joinSpans("(", 1, ")"), open + "<t>(</t><m/><t>)</t></span>"},
		{"two formulas in a row", joinSpans(1, ")", 1, "."),
			open + "<m/><t>)</t><m/><t>.</t></span>"},
		{"no formula", joinSpans("a.", "b"), "<t>a.</t><t>b</t>"},
	}
	for _, test := range cases {
		if got := joinedHTML(test.content); got != test.want {
			t.Errorf("%s:\n got %s\nwant %s", test.name, got, test.want)
		}
	}
}

// A span a link finds by its identity (a descriptor's block and position, not a key of the span:
// papers2/0412's footnote mailto) is never cut: the cut copy has another identity and loses the link.
// The ORCID mark behind an author stays with the name and its number, a picture larger than a letter does not.
func TestAnIconStaysWithTheWordBeforeIt(t *testing.T) {
	const icon, picture = int64(8 << 16), int64(80 << 16)
	const open, closing = "<span data-join>", "</span>"
	for name, test := range map[string]struct {
		content []*paperdoc.Span
		want    string
	}{
		"behind a number": {joinSpans("R. Biswas", nil, icon, ", A"), "<t>R. </t>" + open + "<c>Biswas</c><m/><i/>" + closing + "<t>, A</t>"},
		"behind a word":   {joinSpans("R. Biswas", icon, ", A"), "<t>R. </t>" + open + "<c>Biswas</c><i/>" + closing + "<t>, A</t>"},
		"two icons":       {joinSpans("Biswas", icon, icon), open + "<t>Biswas</t><i/><i/>" + closing},
		"behind a space":  {joinSpans("Biswas ", icon), "<t>Biswas </t><i/>"},
		"a picture":       {joinSpans("Biswas", nil, picture), open + "<t>Biswas</t><m/>" + closing + "<i/>"},
	} {
		if got := joinedHTML(test.content); got != test.want {
			t.Errorf("%s: %s, want %s", name, got, test.want)
		}
	}
}

func TestJoinsLeaveIdentityKeptSpansWhole(t *testing.T) {
	linked := testSpan(map[string]any{"type": "text", "text": ". Mail me: a@example.com"})
	content := []*paperdoc.Span{testSpan(map[string]any{"type": "math"}), linked}
	joins := joinRun{kept: func(span *paperdoc.Span) bool { return span == linked }}
	html, split := joins.text(content, 1, func(piece string, _ bool) string { return piece })
	if split || html != "" {
		t.Errorf("an identity-kept span was cut: %q", html)
	}
	if !startsJoined(content, 1, nil) {
		t.Errorf("without the predicate the span joins its formula")
	}
}

// A display's number is set at the side by the page's rules, which find it beside the formula and not in a wrapper with it.
func TestJoinsLeaveTheNumberOfADisplayApart(t *testing.T) {
	content := func(text string) []*paperdoc.Span {
		return testSpans([]any{map[string]any{"type": "math"}, map[string]any{"type": "text", "text": text}})
	}
	for text, joined := range map[string]bool{"(1)": false, "[2.1]": false, "3a": false, ", (4)": true, ",": true, ".": true} {
		joins := joinRun{display: true}
		if got := strings.Contains(joins.formula(content(text), 0, "<m/>"), "data-join"); got != joined {
			t.Errorf("%q joined to its formula: %v, want %v", text, got, joined)
		}
	}
}

func TestJoinsLeaveSpansWithLinksWhole(t *testing.T) {
	content := testSpans([]any{map[string]any{"type": "math"}, map[string]any{"type": "text", "text": ". See", "external_link": "l1"}})
	if got := joinedHTML(content); strings.Contains(got, "data-join") {
		t.Errorf("a linked span was cut: %s", got)
	}
}

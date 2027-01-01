package typstinline

import (
	"slices"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
)

// A decorated run keeps its line (decision 134): text-mode \underline and soul's \ul are
// #underline[], soul's \st is #strike[].
func TestStyledDecoratesUnderlinedAndStruckRuns(t *testing.T) {
	ctx := core.New(core.DocFacts{}, nil)
	cases := map[string]string{"underline": "#underline[word]", "strike": "#strike[word]", "": "word"}
	word := "word"
	for decoration, want := range cases {
		span := &paperdoc.Span{Type: "text", Text: &word}
		if decoration != "" {
			dec := decoration
			span.Decoration = &dec
		}
		if got := styled(ctx, "word", styleOf(span, false), ""); got != want {
			t.Errorf("%q: styled = %s, want %s", decoration, got, want)
		}
	}
}

// A foreign run is set in its language.
func TestStyledSetsTheRunsLanguage(t *testing.T) {
	ctx := core.New(core.DocFacts{}, nil)
	if got := styled(ctx, "Bonjour", textStyle{lang: "fr"}, ""); got != `#text(lang: "fr")[Bonjour]` {
		t.Errorf("styled = %s", got)
	}
}

func TestNumberedCitationOverlappingTokensDoNotPanic(t *testing.T) {
	ctx := core.New(core.DocFacts{}, nil)
	ctx.Labels = core.NewLabels(core.LabelState{
		Names:  map[string]string{"\x00cite:k1": "cite-k1", "\x00cite:k2": "cite-k2"},
		Before: map[string]string{"\x00cite:k1": "element", "\x00cite:k2": "element"},
	})
	ctx.Citations = core.NewCitations(
		map[string]core.CitationCall{},
		[]core.CitationEntry{
			{ID: "e1", Key: "k1", Number: "A-1", FirstBlock: "b1"},
			{ID: "e2", Key: "k2", Number: "1", FirstBlock: "b2"},
		},
	)
	got := numberedCitation(ctx, "[A-1]", []string{"k1", "k2"}, nil, nil)
	if !strings.Contains(got, "cite-k1") {
		t.Errorf("numberedCitation = %q, want k1 reference", got)
	}
}

// The number of a page in a citation is no label of an entry, nor that of a theorem; a number before the page is one.
func TestTheNumberOfAPageIsNoCitation(t *testing.T) {
	runes := []rune("[1–3, p. 2, Thm.~3, 2]")
	if got := linkedFirst(runes, tokenPositions(runes, []rune("2")), nil, "b"); !slices.Equal(got, []int{20}) {
		t.Errorf("places of 2: %v", got)
	}
	if got := linkedFirst(runes, tokenPositions(runes, []rune("3")), nil, "c"); !slices.Equal(got, []int{3}) {
		t.Errorf("places of 3: %v", got)
	}
	linked := make([]string, len(runes))
	linked[9] = "b"
	if got := linkedFirst(runes, tokenPositions(runes, []rune("2")), linked, "b"); len(got) != 2 || got[0] != 9 {
		t.Errorf("a number that is a link to the entry: %v", got)
	}
}

func TestInlineRunTerminatesReferences(t *testing.T) {
	ctx := core.New(core.DocFacts{}, nil)
	ctx.Labels = core.NewLabels(core.LabelState{
		Names:   map[string]string{"sec:a": "sec:a"},
		Before:  map[string]string{"sec:a": "element"},
		Numbers: map[string]string{"sec:a": "1"},
	})
	span := &paperdoc.Span{Type: "reference", Label: new("sec:a"), Text: new("1")}
	got := InlineRun(ctx, core.Env{}, span, "p1")
	if strings.ContainsAny(got, "\x01\x02") || got != "@sec:a" {
		t.Errorf("InlineRun = %q, want @sec:a without RefMark bytes", got)
	}
}

func textSpan(text string, shape string, script string, sizeSP int64) *paperdoc.Span {
	style := &paperdoc.Style{Shape: new(shape)}
	if sizeSP > 0 {
		style.SizeSP = new(sizeSP)
	}
	span := &paperdoc.Span{Type: "text", Text: new(text), Style: style}
	if script != "" {
		span.Script = new(script)
	}
	return span
}

// Adjacent runs differing in recorded size or script stay separate, with ordinary recorded
// sizes rendered in a breakable inline block (never #text(size:) or #box), attached TeX
// script-size reductions rendered as a typographic subscript, and no fake #h kern.
func TestInlinePreservesScriptAndSizeRuns(t *testing.T) {
	ctx := core.New(core.DocFacts{}, nil)
	cases := []struct {
		name  string
		spans []*paperdoc.Span
		want  string
	}{
		{
			name:  "recorded size difference",
			spans: []*paperdoc.Span{textSpan("MLP ", "sc", "", 655360), textSpan("vis", "sc", "", 458752)},
			want:  `#smallcaps[MLP] #[#set text(size: 6.97pt);#smallcaps[vis]]`,
		},
		{
			name:  "attached script-size run",
			spans: []*paperdoc.Span{textSpan("MLP", "sc", "", 655360), textSpan("vis", "sc", "", 458752)},
			want:  `#smallcaps[MLP]#sub(typographic: true)[#smallcaps[vis]]`,
		},
		{
			name:  "attached non-script size difference keeps size block",
			spans: []*paperdoc.Span{textSpan("MLP", "sc", "", 655360), textSpan("vis", "sc", "", 524288)},
			want:  `#smallcaps[MLP]#[#set text(size: 7.97pt);#smallcaps[vis]]`,
		},
		{
			name: "subscript uses typographic script",
			spans: []*paperdoc.Span{
				textSpan("MLP", "sc", "", 655360),
				textSpan("vis", "sc", "sub", 458752),
			},
			want: `#smallcaps[MLP]#sub(typographic: true)[#smallcaps[vis]]`,
		},
		{
			name: "superscript uses typographic script",
			spans: []*paperdoc.Span{
				textSpan("x", "n", "", 655360),
				textSpan("n", "n", "super", 393216),
			},
			want: `x#super(typographic: true)[n]`,
		},
		{
			name: "script difference alone splits runs",
			spans: []*paperdoc.Span{
				textSpan("x", "n", "", 0),
				textSpan("a", "n", "super", 0),
				textSpan("b", "n", "sub", 0),
			},
			want: `x#super(typographic: true)[a]#sub(typographic: true)[b]`,
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			got := Inline(ctx, core.Env{}, test.spans, "p", 0)
			if got != test.want {
				t.Errorf("Inline = %q, want %q", got, test.want)
			}
			for _, forbidden := range []string{"#text(size:", "#box", "#h("} {
				if strings.Contains(got, forbidden) {
					t.Errorf("Inline output contains %q: %s", forbidden, got)
				}
			}
		})
	}
}

// A block whose runs carry one recorded size adds no size or script wrappers.
func TestInlineUniformSizeAddsNoWrapper(t *testing.T) {
	ctx := core.New(core.DocFacts{}, nil)
	spans := []*paperdoc.Span{
		textSpan("one ", "n", "", 655360),
		textSpan("two", "it", "", 655360),
	}
	got := Inline(ctx, core.Env{}, spans, "p", 0)
	if want := `one #emph[two]`; got != want {
		t.Errorf("Inline = %q, want %q", got, want)
	}
}

// A citation call TeX raised as a whole is a superscript (papers/0077); one with text on the line is not.
func TestRaisedCitationIsASuperscript(t *testing.T) {
	span := func(text, script string) *paperdoc.Span {
		return &paperdoc.Span{Type: "text", Text: &text, Script: &script}
	}
	for want, group := range map[string][]*paperdoc.Span{
		" #super[@a–@b]": {span(" ", ""), span("13", "super"), span("–", "super"), span("15", "super")},
		" @a–@b":         {span("Ref. ", ""), span("13", "super")},
	} {
		if got := raisedAsPrinted(group, " @a–@b"); got != want {
			t.Errorf("citation = %q, want %q", got, want)
		}
	}
}

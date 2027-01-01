package typstinline

import (
	"slices"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
)

// A recorded rule is a filled box of its width, height plus depth and baseline at its depth,
// in its ink; a rule with no recorded dimensions draws nothing, and a decision-099 fill is a
// background, never a foreground bar.
func TestInlineRuleDrawsRecordedBox(t *testing.T) {
	ctx := core.New(core.DocFacts{}, nil)
	width, height, depth := int64(65536*100), int64(65536*2), int64(65536)
	span := &paperdoc.Span{Type: "rule", WidthSP: &width, HeightSP: &height, DepthSP: &depth}
	if got, want := Inline(ctx, core.Env{}, []*paperdoc.Span{span}, "p", 0),
		"#box(width: 99.63pt, height: 2.99pt, baseline: 1pt, fill: black)"; got != want {
		t.Errorf("horizontal rule = %q, want %q", got, want)
	}

	ink := "#ff0000"
	span.Color = &ink
	if got, want := Inline(ctx, core.Env{}, []*paperdoc.Span{span}, "p", 0),
		`#box(width: 99.63pt, height: 2.99pt, baseline: 1pt, fill: rgb("#ff0000"))`; got != want {
		t.Errorf("coloured rule = %q, want %q", got, want)
	}

	thin, tall, zero := int64(65536), int64(65536*100), int64(0)
	vertical := &paperdoc.Span{Type: "rule", WidthSP: &thin, HeightSP: &tall, DepthSP: &zero, Color: &ink}
	if got, want := Inline(ctx, core.Env{}, []*paperdoc.Span{vertical}, "p", 0),
		`#box(width: 1pt, height: 99.63pt, baseline: 0pt, fill: rgb("#ff0000"))`; got != want {
		t.Errorf("vertical rule = %q, want %q", got, want)
	}

	if got := Inline(ctx, core.Env{}, []*paperdoc.Span{{Type: "rule"}}, "p", 0); got != "" {
		t.Errorf("undrawn rule = %q, want empty", got)
	}

	fillWidth, fillHeight, fillDepth := int64(5144052), int64(794296), int64(364118)
	fillLeft, fillRight, fillInk := int64(0), -fillWidth, "#f58a4d"
	fill := &paperdoc.Span{Type: "rule", WidthSP: &fillWidth, HeightSP: &fillHeight, DepthSP: &fillDepth,
		MarginLeftSP: &fillLeft, MarginRightSP: &fillRight, Color: &fillInk}
	if got := Inline(ctx, core.Env{}, []*paperdoc.Span{fill}, "p", 0); got != "" {
		t.Errorf("fill rule = %q, want no foreground bar", got)
	}
	fillInk = "#000000"
	if got := Inline(ctx, core.Env{}, []*paperdoc.Span{fill}, "p", 0); got != "" {
		t.Errorf("black fill rule = %q, want no bar over the text set in black", got)
	}
}

// A rule between words stays in their line as an inline box, with its recorded margins as #h.
func TestInlineRuleKeepsItsLineAndMargins(t *testing.T) {
	ctx := core.New(core.DocFacts{}, nil)
	before, after := "a ", " b"
	width, height, depth := int64(65536*10), int64(65536), int64(0)
	left, right := int64(65536*2), -width
	rule := &paperdoc.Span{Type: "rule", WidthSP: &width, HeightSP: &height, DepthSP: &depth,
		MarginLeftSP: &left, MarginRightSP: &right}
	got := Inline(ctx, core.Env{}, []*paperdoc.Span{
		{Type: "text", Text: &before}, rule, {Type: "text", Text: &after},
	}, "p", 0)
	want := `a #h(1.99pt)#box(width: 9.96pt, height: 1pt, baseline: 0pt, fill: black)#h(-9.96pt) b`
	if got != want {
		t.Errorf("inline rule between words = %q, want %q", got, want)
	}
	if strings.Contains(got, "\n") {
		t.Errorf("inline rule broke the line: %q", got)
	}
}

// A frame's vertical rules must stand directly on each side of the image, in recorded order,
// with the image's recorded height; a rule elsewhere, of another height, or only one side is
// no frame. Explicit line breaks are not blank separators.
func TestFramedImage(t *testing.T) {
	thin, short, wide := int64(65536), int64(65536*50), int64(65536*200)
	tall, zero, imageHeight := int64(65536*100), int64(0), int64(65536*100)
	vertical := &paperdoc.Span{Type: "rule", WidthSP: &thin, HeightSP: &tall, DepthSP: &zero}
	otherHeight := &paperdoc.Span{Type: "rule", WidthSP: &thin, HeightSP: &short, DepthSP: &zero}
	horizontal := &paperdoc.Span{Type: "rule", WidthSP: &wide, HeightSP: &thin, DepthSP: &zero}
	image := &paperdoc.Span{Type: "image", HeightSP: &imageHeight, DepthSP: &zero}
	deepHeight, deepDepth, deepImageHeight := int64(65536*60), int64(65536*2), int64(65536*62)
	deepSide := &paperdoc.Span{Type: "rule", WidthSP: &thin, HeightSP: &deepHeight, DepthSP: &deepDepth}
	deepImage := &paperdoc.Span{Type: "image", HeightSP: &deepImageHeight, DepthSP: &deepDepth}
	textValue := "x"
	text := &paperdoc.Span{Type: "text", Text: &textValue}
	blank := " "
	blankText := &paperdoc.Span{Type: "text", Text: &blank}
	lineBreak := &paperdoc.Span{Type: "text", LineBreak: true}
	cases := []struct {
		name  string
		spans []*paperdoc.Span
		index int
		want  bool
	}{
		{"sides around image", []*paperdoc.Span{vertical, image, vertical}, 1, true},
		{"sides around image with depth", []*paperdoc.Span{deepSide, deepImage, deepSide}, 1, true},
		{"blank text between image and rule", []*paperdoc.Span{vertical, image, blankText, vertical}, 1, true},
		{"full frame", []*paperdoc.Span{horizontal, vertical, image, vertical, horizontal}, 2, true},
		{"left rule only", []*paperdoc.Span{vertical, image}, 1, false},
		{"right rule only", []*paperdoc.Span{image, vertical}, 0, false},
		{"non-adjacent rule", []*paperdoc.Span{vertical, text, image, text, vertical}, 2, false},
		{"line break between", []*paperdoc.Span{vertical, image, lineBreak, vertical}, 1, false},
		{"other height", []*paperdoc.Span{otherHeight, image, vertical}, 1, false},
		{"horizontal rule", []*paperdoc.Span{vertical, image, horizontal}, 1, false},
		{"not an image", []*paperdoc.Span{vertical, text, vertical}, 1, false},
	}
	for _, test := range cases {
		if got := framedImage(test.spans, test.index); got != test.want {
			t.Errorf("%s: framedImage = %v, want %v", test.name, got, test.want)
		}
	}
	if blankTextSpan(lineBreak) {
		t.Error("an explicit line break must not count as blank text")
	}
}

// A complete rule frame around an image is an ordinary block in body text and set whole inside
// a float, where a breakable nested block crashes Typst's PDF tag builder (papers5/1210).
func TestFrameBlockFloatIsUnbreakable(t *testing.T) {
	thin, tall, sideHeight, depth, zero := int64(65536), int64(65536*100), int64(65536*98), int64(65536*2), int64(0)
	wide, line := int64(65536*10), int64(65536)
	top := &paperdoc.Span{Type: "rule", WidthSP: &wide, HeightSP: &line, DepthSP: &zero}
	left := &paperdoc.Span{Type: "rule", WidthSP: &thin, HeightSP: &sideHeight, DepthSP: &depth}
	right := &paperdoc.Span{Type: "rule", WidthSP: &thin, HeightSP: &sideHeight, DepthSP: &depth}
	bottom := &paperdoc.Span{Type: "rule", WidthSP: &wide, HeightSP: &line, DepthSP: &zero}
	imageWidth := int64(65536 * 5)
	asset := "fig"
	image := &paperdoc.Span{Type: "image", Asset: &asset, WidthSP: &imageWidth, HeightSP: &tall, DepthSP: &depth}
	spans := []*paperdoc.Span{top, left, image, right, bottom}
	for _, test := range []struct {
		name     string
		env      core.Env
		expected string
	}{
		{"body", core.Env{}, "#block["},
		{"float", core.Env{FloatDepth: 1}, "#block(breakable: false)["},
	} {
		ctx := core.New(core.DocFacts{}, nil)
		key, err := canonjson.Marshal([]any{asset, image.Placement})
		if err != nil {
			t.Fatal(err)
		}
		ctx.Assets.Record(string(key), asset)
		got := Inline(ctx, test.env, spans, "p", 0)
		if !strings.HasPrefix(got, test.expected) || !strings.Contains(got, "#box[") {
			t.Errorf("%s frame block = %q, want prefix %q and boxed image", test.name, got, test.expected)
		}
	}
}

// In an algorithm float written as nested blocks, a line's trailing bar and end ticks print
// nothing (the blocks draw them) and a rule followed by text still draws its box. Where the
// nesting cannot be read, the line keeps the bar as its recorded box, as before the blocks.
func TestNestedAlgorithmLineDropsItsMarks(t *testing.T) {
	keyword, blank, after := "do", " ", " b"
	width, height, depth := int64(26214), int64(550500), int64(20884271)
	tickWidth, tickHeight, zero := int64(5*65536), int64(26214), int64(0)
	bar := &paperdoc.Span{Type: "rule", WidthSP: &width, HeightSP: &height, DepthSP: &depth}
	tick := &paperdoc.Span{Type: "rule", WidthSP: &tickWidth, HeightSP: &tickHeight, DepthSP: &zero}
	line := []*paperdoc.Span{{Type: "text", Text: &keyword}, bar, {Type: "text", Text: &blank}, tick}
	ctx := core.New(core.DocFacts{Nodes: map[string]*paperdoc.Node{"p": {ID: "p", Type: "paragraph", Content: line}}}, nil)
	nested := core.Env{AlgorithmNesting: true}
	if got := Inline(ctx, nested, line, "p", 0); strings.TrimSpace(got) != "do" {
		t.Errorf("nested line = %q, want its text only", got)
	}
	if got := Inline(ctx, nested, []*paperdoc.Span{{Type: "text", Text: &keyword}, tick, {Type: "text", Text: &after}}, "p", 0); !strings.Contains(got, "#box(width: 4.98pt") {
		t.Errorf("rule inside a nested line = %q, want its box", got)
	}
	// The same spans in a table cell (not the line's own) keep their rules.
	if got := Inline(ctx, nested, slices.Clone(line), "cell", 0); !strings.Contains(got, "height: 325.85pt") {
		t.Errorf("cell in a nested line = %q, want its rules", got)
	}
	want := "do#box(width: 0.4pt, height: 325.85pt, baseline: 317.48pt, fill: black)"
	if got := Inline(ctx, core.Env{}, []*paperdoc.Span{{Type: "text", Text: &keyword}, bar}, "p", 0); got != want {
		t.Errorf("flat algorithm line = %q, want %q", got, want)
	}
}

// A rule longer than the only column of the page stops at its edge; in two columns it may stand in a float across both.
func TestInlineRuleStopsAtTheOnlyColumn(t *testing.T) {
	width, height, depth := int64(65536*488), int64(26214), int64(0)
	span := &paperdoc.Span{Type: "rule", WidthSP: &width, HeightSP: &height, DepthSP: &depth}
	ctx := core.New(core.DocFacts{}, nil)
	ctx.Page = pagesetup.PageSetup{Width: 600, Left: 100, Right: 100, Columns: 1}
	if got := Inline(ctx, core.Env{}, []*paperdoc.Span{span}, "p", 0); !strings.HasPrefix(got, "#box(width: 400pt, ") {
		t.Errorf("rule in one column = %q, want 400pt", got)
	}
	ctx.Page.Columns, ctx.Page.Gutter = 2, 20
	if got := Inline(ctx, core.Env{}, []*paperdoc.Span{span}, "p", 0); !strings.HasPrefix(got, "#box(width: 486.18pt, ") {
		t.Errorf("rule in two columns = %q, want its own width", got)
	}
}

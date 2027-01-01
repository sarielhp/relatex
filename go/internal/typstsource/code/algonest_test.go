package code

import (
	"slices"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
)

func spOf(points float64) *int64 {
	value := int64(points * 65536)
	return &value
}

func textSpan(value string) *paperdoc.Span { return &paperdoc.Span{Type: "text", Text: &value} }

// vlined bar of the recorded strut height and the given depth, and a 5pt end tick.
func barSpan(depth float64) *paperdoc.Span {
	return &paperdoc.Span{Type: "rule", WidthSP: spOf(0.4), HeightSP: spOf(8.4), DepthSP: spOf(depth)}
}

func tickSpan() *paperdoc.Span {
	return &paperdoc.Span{Type: "rule", WidthSP: spOf(5), HeightSP: spOf(0.4), DepthSP: spOf(0)}
}

// nestCtx: five algorithm lines, "1 for do" (its bar 26pt deep), "2", "3 if then" (its bar 4pt
// deep), "4" (two ticks), "5", printed at baselines tops (nil: no glyph owners).
func nestCtx(tops []float64, ticks bool) (*core.Ctx, []Segment) {
	contents := [][]*paperdoc.Span{
		{textSpan("1 for"), textSpan(" do"), barSpan(26)},
		{textSpan("2 x;")},
		{textSpan("3 if"), textSpan(" then"), barSpan(4), textSpan(" ")},
		{textSpan("4 y;")},
		{textSpan("5 return")},
	}
	if ticks {
		contents[3] = append(contents[3], tickSpan(), textSpan(" "), tickSpan())
	}
	nodes := map[string]*paperdoc.Node{}
	segments := []Segment{}
	pages, tops2 := map[string][]int{}, map[string]float64{}
	for index, content := range contents {
		id := "l" + string(rune('1'+index))
		nodes[id] = &paperdoc.Node{ID: id, Type: "paragraph", Content: content}
		segments = append(segments, Segment{Part: nodes[id]})
		if tops != nil {
			pages[id], tops2[id] = []int{3}, tops[index]
		}
	}
	ctx := core.New(core.DocFacts{Nodes: nodes}, codeTestHost{})
	if tops != nil {
		ctx.Page.Printed = pagesetup.NewPrintedPages(pages).WithTops(tops2)
	}
	return ctx, segments
}

func blockSpans(blocks []algoBlock) [][2]int {
	spans := [][2]int{}
	for _, block := range blocks {
		spans = append(spans, [2]int{block.from, block.to})
	}
	return spans
}

// The print says which lines a bar covers: those whose baselines lie within its depth below the
// first line after its own (the 26pt bar covers lines 2-4, the 4pt one line 4 only); the ticks of
// a block's last line go to the blocks ending there, innermost first. Without glyph owners one
// tick per bar closes the blocks the same; with neither (a noend algorithm) there is no nesting.
func TestAlgorithmBlocksFromPrintAndTicks(t *testing.T) {
	want := [][2]int{{1, 3}, {3, 3}}
	ctx, segments := nestCtx([]float64{100, 112, 124, 136, 148}, true)
	blocks := algorithmBlocks(ctx, segments)
	if got := blockSpans(blocks); len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("blocks by print = %v, want %v", got, want)
	}
	if blocks[0].tick == nil || blocks[1].tick == nil || blocks[1].tick != segments[3].Part.Content[1] {
		t.Error("the line's first tick is not on the inner block, or a block has none")
	}

	ctx, segments = nestCtx([]float64{100, 112, 124, 136, 148}, false)
	if got := blockSpans(algorithmBlocks(ctx, segments)); len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("noend blocks by print = %v, want %v", got, want)
	}

	ctx, segments = nestCtx(nil, true)
	if got := blockSpans(algorithmBlocks(ctx, segments)); len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("blocks by ticks = %v, want %v", got, want)
	}

	ctx, segments = nestCtx(nil, false)
	if blocks := algorithmBlocks(ctx, segments); blocks != nil {
		t.Errorf("noend blocks without print = %v, want none", blockSpans(blocks))
	}

	// Line 5 at 148 stands past the 26pt bar's foot (138) by more than half its distance from line 4.
	ctx, segments = nestCtx([]float64{100, 112, 124, 136, 148}, false)
	if got := blockSpans(algorithmBlocks(ctx, segments)); len(got) != 2 || got[0] != [2]int{1, 3} {
		t.Errorf("blocks = %v, want lines 2-4 first", got)
	}
}

// The nested lines are blocks with the bar as their left stroke and the tick at their foot; no
// forced break stands beside a block.
func TestNestedLinesMarkup(t *testing.T) {
	ctx, segments := nestCtx([]float64{100, 112, 124, 136, 148}, true)
	blocks := algorithmBlocks(ctx, segments)
	got := nestedLines([]string{"one", "two", "three", "four", "five"}, blocks)
	block := "#context block(above: par.spacing, below: par.spacing, stroke: (left: 0.4pt + black), inset: (left: 1em))["
	tick := "#place(bottom + left, dx: -1em, line(length: 5pt, stroke: 0.4pt + black))"
	want := "one\n" + block + "#parbreak()two \\\nthree\n" + block + "#parbreak()four" + tick + "]" + tick + "]\nfive"
	if got != want {
		t.Errorf("nested lines =\n%s\nwant\n%s", got, want)
	}
	if strings.Contains(got, "\\\n#context") {
		t.Error("a forced break stands before a block")
	}
}

// A bar or tick is a nesting mark only where it ends its line; a rule followed by text, a wide
// frame rule and a fill are not.
func TestNestingMark(t *testing.T) {
	line := []*paperdoc.Span{textSpan("do"), barSpan(20), textSpan(" "), tickSpan()}
	if !NestingMark(line, 1) || !NestingMark(line, 3) {
		t.Error("trailing bar and tick are no nesting marks")
	}
	// An else block's bar may stand all below its baseline (papers5/1185: height 0).
	below := &paperdoc.Span{Type: "rule", WidthSP: spOf(0.4), HeightSP: spOf(0), DepthSP: spOf(27.4)}
	if !NestingMark([]*paperdoc.Span{textSpan("else"), below}, 1) {
		t.Error("a bar of no height is no nesting mark")
	}
	middle := []*paperdoc.Span{textSpan("a"), barSpan(20), textSpan("b")}
	if NestingMark(middle, 1) {
		t.Error("a bar before text is a nesting mark")
	}
	frame := []*paperdoc.Span{textSpan("a"), {Type: "rule", WidthSP: spOf(200), HeightSP: spOf(0.8), DepthSP: spOf(0)}}
	if NestingMark(frame, 1) {
		t.Error("a frame rule is a nesting mark")
	}
	ink, right := "#f58a4d", spOf(-0.4)
	fill := &paperdoc.Span{Type: "rule", WidthSP: spOf(0.4), HeightSP: spOf(8.4), DepthSP: spOf(20), MarginLeftSP: spOf(0), MarginRightSP: right, Color: &ink}
	if NestingMark([]*paperdoc.Span{textSpan("a"), fill}, 1) {
		t.Error("a fill rule is a nesting mark")
	}
}

// floatOf: algorithm lines of the given spans, printed at baselines tops on page 3 (none: no glyph
// owners); a line of only a formula has its glyphs under the formula node.
func floatOf(contents [][]*paperdoc.Span, tops []float64) (*core.Ctx, []Segment) {
	nodes := map[string]*paperdoc.Node{}
	segments := []Segment{}
	pages, lineTops := map[string][]int{}, map[string]float64{}
	for index, content := range contents {
		id := "l" + string(rune('a'+index))
		nodes[id] = &paperdoc.Node{ID: id, Type: "paragraph", Content: content}
		segments = append(segments, Segment{Part: nodes[id]})
		if tops != nil {
			pages[id], lineTops[id] = []int{3}, tops[index]
		}
	}
	ctx := core.New(core.DocFacts{Nodes: nodes}, codeTestHost{})
	if tops != nil {
		ctx.Page.Printed = pagesetup.NewPrintedPages(pages).WithTops(lineTops)
	}
	return ctx, segments
}

// Where the nesting cannot be read the float has no blocks (its lines stay as on main): a bar on
// the float's last line, and a bar on the last line of its enclosing block (it would cover no line
// inside it).
func TestAlgorithmBlocksUnreadable(t *testing.T) {
	ctx, segments := floatOf([][]*paperdoc.Span{{textSpan("1 for do"), barSpan(12)}, {textSpan("2 x;")}, {textSpan("3 if then"), barSpan(4)}},
		[]float64{100, 112, 124})
	if blocks := algorithmBlocks(ctx, segments); blocks != nil {
		t.Errorf("bar on the last line: blocks = %v, want none", blockSpans(blocks))
	}
	// Line 1's 2pt bar covers line 2 only; line 2's bar opens a block at line 3, outside it.
	ctx, segments = floatOf([][]*paperdoc.Span{{textSpan("1 for do"), barSpan(2)}, {textSpan("2 if then"), barSpan(30)}, {textSpan("3 x;")}, {textSpan("4 y;")}},
		[]float64{100, 112, 124, 136})
	if blocks := algorithmBlocks(ctx, segments); blocks != nil {
		t.Errorf("bar ending its enclosing block: blocks = %v, want none", blockSpans(blocks))
	}
}

// Where the print's blocks leave a tick unpaired, the ticks decide: the 26pt bar reaches line 5 by
// the print (at 138) while line 4's two ticks close both blocks there.
func TestAlgorithmBlocksTicksOverrulePrint(t *testing.T) {
	ctx, segments := nestCtx([]float64{100, 112, 124, 136, 140}, true)
	if got := blockSpans(algorithmBlocks(ctx, segments)); len(got) != 2 || got[0] != [2]int{1, 3} || got[1] != [2]int{3, 3} {
		t.Errorf("blocks = %v, want the ticks' lines 2-4 and 4", got)
	}
}

// A line of only math is placed at its formula's dominant baseline, not a raised script's: the
// bar's 26pt reach from line 2's baseline (112) then covers line 4 at 136 (from the script's 102 it
// would stop at line 3).
func TestAlgorithmBlocksMathLine(t *testing.T) {
	formula := "f2"
	contents := [][]*paperdoc.Span{
		{textSpan("1 for do"), barSpan(26)},
		{{Type: "math", Node: &formula}},
		{textSpan("3 x;")},
		{textSpan("4 y;")},
		{textSpan("5 return")},
	}
	ctx, segments := floatOf(contents, []float64{100, 0, 124, 136, 152})
	pages := map[string][]int{"la": {3}, "lc": {3}, "ld": {3}, "le": {3}, "f2": {3}}
	ctx.Page.Printed = pagesetup.NewPrintedPages(pages).
		WithTops(map[string]float64{"la": 100, "lc": 124, "ld": 136, "le": 152, "f2": 102}).
		WithBaselines(map[string]float64{"f2": 112})
	if got := blockSpans(algorithmBlocks(ctx, segments)); len(got) != 1 || got[0] != [2]int{1, 3} {
		t.Errorf("blocks = %v, want lines 2-4", got)
	}
}

// A line's opening blanks indent it only beyond the blocks around it; blocks are written only where
// they hold a line.
func TestBlockDepthsAndEmptyBlocks(t *testing.T) {
	depths := blockDepths(5, []algoBlock{{from: 1, to: 3}, {from: 3, to: 3}})
	if want := []int{0, 1, 1, 2, 0}; !slices.Equal(depths, want) {
		t.Errorf("depths = %v, want %v", depths, want)
	}
	bar := barSpan(10)
	if got := nestedLines([]string{"one", "", "three"}, []algoBlock{{bar: bar, from: 1, to: 1}}); got != "one \\\nthree" {
		t.Errorf("empty block = %q, want none", got)
	}
}

// An if block an else follows has no tick of its own: the print's blocks stand while they take
// every tick (the else block takes line 4's).
func TestAlgorithmBlocksIfElse(t *testing.T) {
	ctx, segments := floatOf([][]*paperdoc.Span{
		{textSpan("1 if then"), barSpan(4)}, {textSpan("2 x;")},
		{textSpan("3 else"), barSpan(4)}, {textSpan("4 y;"), tickSpan()}, {textSpan("5 z;")},
	}, []float64{100, 112, 124, 136, 148})
	blocks := algorithmBlocks(ctx, segments)
	if got := blockSpans(blocks); len(got) != 2 || got[0] != [2]int{1, 1} || got[1] != [2]int{3, 3} || blocks[0].tick != nil || blocks[1].tick == nil {
		t.Errorf("blocks = %v, want line 2 (no tick) and line 4 (its tick)", got)
	}
}

// The colour behind the text of a box takes no room: it is no frame line.
func TestABackgroundIsNoFrameLine(t *testing.T) {
	width, back, height, depth, none, ink := int64(20138549), int64(-20138549), int64(893162), int64(0), int64(0), "#cfd3d4"
	ground := &paperdoc.Span{Type: "rule", WidthSP: &width, HeightSP: &height, DepthSP: &depth, MarginLeftSP: &none, MarginRightSP: &back, Color: &ink}
	line := *ground
	line.MarginRightSP = &none
	if flatRule(ground) || !flatRule(&line) {
		t.Errorf("background %v, line %v", flatRule(ground), flatRule(&line))
	}
}

package html

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const testEm = 655360

func programParagraph(id string, lines []any, content ...any) map[string]any {
	return map[string]any{"id": id, "type": "paragraph", "content": content, "program_lines": lines}
}

func programTextSpan(text string) map[string]any { return map[string]any{"type": "text", "text": text} }

func programRuleSpan(width, height, depth int64) map[string]any {
	return map[string]any{"type": "rule", "width_sp": width, "height_sp": height, "depth_sp": depth}
}

func renderProgram(t *testing.T, node map[string]any) string {
	t.Helper()
	paper := testPaper(map[string]any{"main_block_order": []any{node["id"]}}, map[string]any{node["id"].(string): node})
	paper.base = testEm
	return paper.RenderNode(node["id"].(string))
}

func wantParts(t *testing.T, html string, parts ...string) {
	t.Helper()
	at := 0
	for _, part := range parts {
		found := strings.Index(html[at:], part)
		if found < 0 {
			t.Fatalf("no %q behind %d in %s", part, at, html)
		}
		at += found + len(part)
	}
}

// A line stands at its indentation, goes on under its own words, and its number stands where the print has it.
func TestProgramLineHasItsIndentation(t *testing.T) {
	html := renderProgram(t, programParagraph("a", []any{map[string]any{"indent_sp": int64(3 * testEm), "number_sp": int64(testEm / 2), "number_length": int64(2)}},
		programTextSpan("1:"), programTextSpan(" "), programTextSpan("go on")))
	wantParts(t, html, `class="paragraph program" style="padding-left:3em;text-indent:-2.5em"`, `<span data-program-number style="width:2.25em">`, ">1:</span></span>", "go on")
	plain := renderProgram(t, programParagraph("a", []any{map[string]any{"indent_sp": int64(testEm)}}, programTextSpan(" go on")))
	wantParts(t, plain, `style="padding-left:1em;text-indent:-0.25em"`, "> go on<")
	far := renderProgram(t, programParagraph("a", []any{map[string]any{"indent_sp": int64(20 * testEm)}}, programTextSpan("a remark")))
	wantParts(t, far, ` data-program-far style="padding-left:min(20em,60%);text-indent:0em"`)
}

// A number inside the words' own span is cut from them; the pieces say that they are one span.
func TestProgramNumberInTheWords(t *testing.T) {
	html := renderProgram(t, programParagraph("a", []any{map[string]any{"indent_sp": int64(testEm), "number_sp": int64(0), "number_length": int64(2)}}, programTextSpan("7: end")))
	wantParts(t, html, `<span data-program-number style="width:0.75em">`, ">7:</span></span>", "data-join-cont", "> end<")
}

// The bar of a block is drawn beside the lines of the block; TeX's rule for it stays in its place, hidden.
func TestProgramBars(t *testing.T) {
	bars := []any{map[string]any{"at_sp": int64(testEm)}, map[string]any{"at_sp": int64(2 * testEm), "foot": true}}
	html := renderProgram(t, programParagraph("a", []any{map[string]any{"indent_sp": int64(3 * testEm), "bars": bars}},
		programTextSpan("if x then"), programRuleSpan(26214, testEm/2, 2*testEm), programRuleSpan(5*65536, 13107, 13107)))
	wantParts(t, html, `<span data-program-bar style="left:1em"></span><span data-program-bar="foot" style="left:2em"></span>`, "if x then", "data-frame-hidden", "data-frame-hidden")
}

// The rule below an algorithm stands on a line of its own, from the algorithm's edge.
func TestTheRuleBelowAnAlgorithm(t *testing.T) {
	html := renderProgram(t, programParagraph("a", []any{map[string]any{"indent_sp": int64(testEm)}}, programTextSpan("end"), programRuleSpan(300*65536, 52428, 0)))
	wantParts(t, html, "end", `<span data-kind="rule"`, `data-program-across style="position:relative;left:-1em;`)
	if strings.Contains(html, "data-frame-hidden") {
		t.Fatal("the rule below the algorithm is no bar")
	}
}

// A body of forced lines has a box for each line; the line of a bar alone takes no room, and four rules are a frame.
func TestProgramBodyOfForcedLines(t *testing.T) {
	ends := map[string]any{"type": "text", "text": " ", "line_break": true}
	across, side := programRuleSpan(250*65536, 26214, 0), programRuleSpan(26214, 100*65536, 0)
	lines := []any{map[string]any{"indent_sp": int64(0)}, map[string]any{"indent_sp": int64(0)},
		map[string]any{"indent_sp": int64(testEm), "bars": []any{map[string]any{"at_sp": int64(testEm / 2)}}}}
	node := programParagraph("a", lines, across, side, programTextSpan("for x do"), ends, programRuleSpan(26214, testEm, testEm/4), ends,
		programTextSpan("go"), side, across)
	html := renderProgram(t, node)
	wantParts(t, html, `class="paragraph program" data-frame="box">`, `<span data-program-line style="padding-left:0em`, "for x do",
		`<span data-program-line="rules" style=`, "data-frame-hidden", `<span data-program-line style="padding-left:1em`, `left:0.5em`, "go")
	if count := strings.Count(html, "data-frame-hidden"); count != 5 {
		t.Fatalf("%d hidden rules in %s", count, html)
	}
	document := map[string]any{"id": "d", "type": "document", "children": []any{"a"}}
	whole := testPaper(nil, map[string]any{"a": node, "d": document}).RenderNode("d")
	if count := strings.Count(whole, `data-frame="box"`); count != 1 { // here the document marks the paragraph
		t.Fatalf("%d frames in %s", count, whole)
	}
}

// renderLines is the text of the page's levels and words for an algorithm of one line a paragraph, each with its indentation.
func renderLines(t *testing.T, language string, lines [][2]any) string {
	t.Helper()
	return renderLinesIn(t, "figure_float", language, lines)
}

// renderLinesIn is renderLines for an algorithm in a node of the given type. Each line holds a formula, a node of its own.
func renderLinesIn(t *testing.T, around, language string, lines [][2]any) string {
	t.Helper()
	nodes, children := map[string]any{}, []any{}
	for at, line := range lines {
		id := "l" + strconv.Itoa(at)
		paragraph := programParagraph(id, []any{map[string]any{"indent_sp": int64(line[0].(float64) * testEm)}}, programTextSpan(line[1].(string)))
		paragraph["children"] = []any{"m" + id}
		nodes[id], nodes["m"+id] = paragraph, map[string]any{"id": "m" + id, "type": "math"}
		children = append(children, id)
	}
	nodes["f"] = map[string]any{"id": "f", "type": around, "children": children}
	nodes["r"] = map[string]any{"id": "r", "type": "document", "children": []any{"f"}}
	paper := testPaper(map[string]any{"root": "r", "language": map[string]any{"tag": language, "source": "document"}, "main_block_order": children}, nodes)
	paper.base = testEm
	html := ""
	for at := range lines {
		html += paper.RenderNode("l" + strconv.Itoa(at))
	}
	return html
}

var clippedLevel = regexp.MustCompile(`<span data-program-level style="[^"]*clip-path:inset\(50%\)[^"]*">([^<]*)</span>`)

// A listener hears the level of a line where it changes, in an algorithm that prints no word where a block ends.
func TestTheLevelsOfAnAlgorithm(t *testing.T) {
	nested := [][2]any{{0., "Require: n"}, {1., "1: x"}, {1., "2: for i do"}, {2., "3: if x then"}, {3.1, "4: y"}, {3., "5: z"}, {14., "a remark"}, {1.2, "6: return"}}
	levels := func(lines [][2]any) (said []string) {
		for _, match := range clippedLevel.FindAllStringSubmatch(renderLines(t, "en", lines), -1) {
			said = append(said, match[1])
		}
		return said
	}
	if got, want := levels(nested), []string{"level 2: ", "level 3: ", "level 1: "}; !slices.Equal(got, want) {
		t.Fatalf("levels %q, want %q", got, want)
	}
	wantParts(t, renderLines(t, "en", nested), `x</span>`, `level 2: </span><span data-kind="text">3: if x then`)
	wantParts(t, renderLines(t, "fr", nested), `<span data-program-level lang="en"`)
	for name, lines := range map[string][][2]any{
		"with end words":        append(slices.Clone(nested), [2]any{1., "7: end for"}),
		"labels left of a list": {{0., "Input: n"}, {1., "1: do x"}, {1., "2: do y"}},
		"no block":              {{0., "a line"}, {1., "goes on"}},
	} {
		if got := levels(lines); len(got) > 0 {
			t.Errorf("%s: %q", name, got)
		}
	}
}

// An algorithm set in the text is one algorithm, whatever formulas its lines hold: its last line may be its only end word.
func TestTheLevelsOfAnAlgorithmOutsideAFloat(t *testing.T) {
	open := [][2]any{{1., "1: x"}, {1., "2: while y do"}, {2., "3: if x then"}, {3., "4: y"}, {1., "5: return"}}
	got := []string{}
	for _, match := range clippedLevel.FindAllStringSubmatch(renderLinesIn(t, "section", "en", open), -1) {
		got = append(got, match[1])
	}
	if want := []string{"level 2: ", "level 3: ", "level 1: "}; !slices.Equal(got, want) {
		t.Errorf("levels %q, want %q", got, want)
	}
	if html := renderLinesIn(t, "section", "en", append(open, [2]any{1., "6: end while"})); clippedLevel.MatchString(html) {
		t.Errorf("a level beside end words in %s", html)
	}
}

// A distance before the words of a line (\hspace) is a part of its indentation as the other blanks are.
func TestProgramLineBehindWideBlanks(t *testing.T) {
	html := renderProgram(t, programParagraph("a", []any{map[string]any{"indent_sp": int64(2 * testEm)}}, programTextSpan("\u2003\u2002Output:")))
	wantParts(t, html, `style="padding-left:2em;text-indent:-1.5em"`, "Output:")
}

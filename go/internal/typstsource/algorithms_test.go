package typstsource

import (
	"strings"
	"testing"

	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

// Defects 6 and 9 (plans/status/typst-audit-2026-12-11): algorithm and tabbing lines must not
// collapse into running text, and a run-in heading must not swallow its paragraph. The nodes
// below follow the models the collector stored for papers5/1229, papers3/0829, papers3/0776,
// papers5/1185 and papers2/0469.

func ruleSpan(width, height, depth int64) map[string]any {
	return map[string]any{"type": "rule", "width_sp": width, "height_sp": height, "depth_sp": depth}
}

func breakSpan() map[string]any {
	return map[string]any{"type": "text", "text": " ", "line_break": true}
}

// An IEEE \subsubsection (papers5/1229): the number, the bold title and the colon are the
// title spans; the sentence after them is the paragraph's body, in the same paragraph.
func TestRuninHeadingKeepsItsParagraph(t *testing.T) {
	node := map[string]any{"id": "p", "type": "paragraph", "content": []any{
		text(" 1)"), boldText(" Magnitude-Based Weight Pruning"), text(":"),
		text(" Pruning is a model compression technique."), text(" It removes parameters."),
	}, "semantics": map[string]any{"kind": "heading", "counter": "subsubsection", "level": 3,
		"printed_number": "1)", "runin": true, "title_spans": 3}}
	out, _ := renderTest(t, testDocument([]map[string]any{node}, nil, nil))
	if strings.Contains(out, "#heading(level: 3") {
		t.Errorf("run-in heading written as a heading element:\n%s", out)
	}
	line := ""
	for _, candidate := range strings.Split(out, "\n") {
		if strings.Contains(candidate, "Magnitude-Based") {
			line = candidate
		}
	}
	if !strings.Contains(line, "1)") || !strings.Contains(line, "#strong[Magnitude-Based Weight Pruning]") {
		t.Errorf("title not set as printed in its line: %q", line)
	}
	if !strings.Contains(line, "Pruning is a model compression technique.") {
		t.Errorf("body not in the title's paragraph: %q", line)
	}
}

// A run-in title whose printed number the head pattern reads (papers2/0476's "1.
// Introduction.", papers4/1086's "3.1.1 The Static de Bruijn Topology."): the number is in the
// title spans, and no heading element prints it, so it stays as text of the title.
func TestRuninHeadingKeepsItsNumber(t *testing.T) {
	for _, fixture := range []struct {
		title, number string
		level         int
	}{
		{" 1. Introduction.", "1", 1},
		{"3.1.1 The Static de Bruijn Topology.", "3.1.1", 3},
	} {
		node := map[string]any{"id": "p", "type": "paragraph", "content": []any{
			text(fixture.title), text(" The body follows here."),
		}, "semantics": map[string]any{"kind": "heading", "counter": "section", "level": fixture.level,
			"printed_number": fixture.number, "runin": true, "title_spans": 1}}
		out, _ := renderTest(t, testDocument([]map[string]any{node}, nil, nil))
		if strings.Contains(out, "#heading(") {
			t.Errorf("run-in heading %q written as a heading element:\n%s", fixture.title, out)
		}
		// The title's number is text, so a line-start "1." is escaped ("1\."): it prints
		// the same characters but cannot open an enum item (protectStart).
		if want := strtext.Strip(fixture.title[:len(fixture.title)-1]); !strings.Contains(out, want) && !strings.Contains(out, strings.Replace(want, "1.", `1\.`, 1)) {
			t.Errorf("run-in title %q lost its printed number:\n%s", fixture.title, out)
		}
		if !strings.Contains(out, "The body follows here.") {
			t.Errorf("run-in body lost:\n%s", out)
		}
	}
}

// A run-in section's later paragraphs carry its semantics but no title spans (papers3/0829):
// prose, not a heading per paragraph.
func TestUntitledRuninParagraphIsProse(t *testing.T) {
	node := map[string]any{"id": "p", "type": "paragraph", "content": []any{
		text("where "), text("F"), text(" is the number of windows within one segment."),
	}, "semantics": map[string]any{"kind": "heading", "counter": "subsubsection", "level": 3,
		"printed_number": "1)", "runin": true}}
	out, _ := renderTest(t, testDocument([]map[string]any{node}, nil, nil))
	if strings.Contains(out, "#heading(level: 3") {
		t.Errorf("untitled run-in paragraph written as a heading:\n%s", out)
	}
	if !strings.Contains(out, "is the number of windows") {
		t.Errorf("paragraph text lost:\n%s", out)
	}
}

// A level-4 run-in heading whose title holds math (papers4/0877): the collector counted
// four title spans, but the stored paragraph carries an extra one-character space span
// before the formula, so the count overruns into the body's first words. The title must
// end where its set style ends, not swallow the sentence after it, and the paragraph
// stays a paragraph (no heading element at all).
func TestRuninHeadingTitleEndsAtItsStyle(t *testing.T) {
	italic := func(value string) map[string]any {
		span := text(value)
		span["style"] = map[string]any{"family": "lmr", "series": "m", "shape": "it", "size_sp": int64(655360)}
		return span
	}
	node := map[string]any{"id": "p", "type": "paragraph", "content": []any{
		italic(" a. Conditional probability"), text(" "), mathSpan("z"), italic(":"),
		text(" Following the same steps as above, we can express it as"), mathSpan("z2"), text(" follows."),
	}, "semantics": map[string]any{"kind": "heading", "counter": "paragraph", "level": 4,
		"printed_number": "a", "runin": true, "title_spans": 4}}
	formulas := []map[string]any{markNode("z", "1"), markNode("z2", "2")}
	out, _ := renderTest(t, testDocument([]map[string]any{node}, formulas, nil))
	if strings.Contains(out, "#heading(level: 4") {
		t.Errorf("run-in heading written as a heading element:\n%s", out)
	}
	if !strings.Contains(out, "Conditional probability") {
		t.Errorf("run-in title lost:\n%s", out)
	}
	if !strings.Contains(out, "#emph[:] Following the same steps") {
		t.Errorf("title did not end at its last styled span:\n%s", out)
	}
	if !strings.Contains(out, "Following the same steps as above") {
		t.Errorf("body lost:\n%s", out)
	}
	// b356's shape (papers4/0877): a later paragraph of the same run-in section carries
	// the section's semantics (level 4, printed number "a", runin) but no title spans;
	// it is prose, never a block heading swallowing its first sentence.
	prose := map[string]any{"id": "q", "type": "paragraph", "content": []any{
		text("The first contribution "), mathSpan("z"), text(" on the right hand side of Eq. describes the case."),
	}, "semantics": map[string]any{"kind": "heading", "counter": "paragraph", "level": 4,
		"printed_number": "a", "runin": true}}
	out2, _ := renderTest(t, testDocument([]map[string]any{prose}, formulas, nil))
	if strings.Contains(out2, "#heading(level: 4") {
		t.Errorf("untitled later paragraph written as a block heading:\n%s", out2)
	}
	if !strings.Contains(out2, "The first contribution") || !strings.Contains(out2, "on the right hand side of Eq. describes the case.") {
		t.Errorf("prose paragraph lost or truncated:\n%s", out2)
	}
}

// An algorithm2e body set as one paragraph (papers3/0776's Algorithm 2): frame rules, breaks
// only after block openers, numbered lines as text, a vertical bar before a block's first line.
func TestAlgorithmParagraphLines(t *testing.T) {
	short, tall := ruleSpan(26214, 460469, 197347), ruleSpan(26214, 460469, 2200000)
	frame := ruleSpan(16577003, 52429, 0)
	node := map[string]any{"id": "p", "type": "paragraph", "content": []any{
		text(" "), frame, breakSpan(),
		boldText(" Input:"), text(" A set of series"), boldText(" Output:"), text(" The patterns"),
		text(" 1:"), text(" Convert the series;"),
		text(" 2:"), boldText(" foreach"), text(" each pair "), boldText("do"), breakSpan(), text(" "), tall,
		text(" 3:"), text(" Compute the bound;"),
		text(" 4:"), text(" Store the pair;"),
		text(" 5:"), boldText(" if"), text(" large "), boldText("then"), breakSpan(), text(" "), short,
		text(" 6:"), text(" Insert the pair;"),
		text(" 7:"), text(" Return the patterns;"),
		text(" "), frame,
	}}
	out, _ := renderTest(t, testDocument([]map[string]any{node}, nil, nil))
	for _, want := range []string{
		"#strong[Input:] A set of series \\\n",
		"#strong[Output:] The patterns \\\n",
		"1: Convert the series; \\\n",
		"2: #strong[foreach] each pair #strong[do] \\\n",
		"#h(1em) 3: Compute the bound; \\\n",
		"#h(1em) 4: Store the pair; \\\n",
		"#h(1em) 5: #strong[if] large #strong[then] \\\n",
		"#h(1em) #h(1em) 6: Insert the pair; \\\n",
		"7: Return the patterns;",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing line %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "patterns 1: Convert") {
		t.Errorf("algorithm lines collapsed into running text:\n%s", out)
	}
}

// An algorithm float's body paragraphs are its lines (papers5/1185's Algorithm 5): joined by
// forced breaks, a line opening with a blank span indented one level.
func TestAlgorithmFloatBodyLines(t *testing.T) {
	line := func(id string, spans ...map[string]any) map[string]any {
		content := []any{}
		for _, span := range spans {
			content = append(content, span)
		}
		return map[string]any{"id": id, "type": "paragraph", "content": content}
	}
	float := map[string]any{"id": "f", "type": "figure_float", "children": []any{"frame", "cap", "l1", "l2", "l3"}}
	caption := map[string]any{"id": "cap", "type": "float_caption", "children": []any{"capp"},
		"semantics": map[string]any{"printed_head": "Algorithm 5", "kind": "caption"}}
	capp := map[string]any{"id": "capp", "type": "paragraph", "content": []any{
		boldText("Algorithm 5:"), text(" "), text("AL")}}
	out, _ := renderTest(t, testDocument([]map[string]any{float}, []map[string]any{
		caption, capp,
		line("frame", text(" "), ruleSpan(16577003, 52429, 0)),
		line("l1", boldText("Procedure"), text(" pi;")),
		line("l2", text(" "), text("update w;")),
		line("l3", boldText("Return"), text(" u;")),
	}, nil))
	for _, want := range []string{
		"#strong[Procedure] pi; \\\n",
		"#h(1em) update w; \\\n",
		"#strong[Return] u;",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing line %q in:\n%s", want, out)
		}
	}
}

// Tabbing rows (papers2/0469): the case number is its collector paragraph; it opens the row
// its following paragraph holds.
func TestTabbingLabelOpensItsRow(t *testing.T) {
	row := func(id, value string) map[string]any {
		return map[string]any{"id": id, "type": "paragraph", "content": []any{text(value)}}
	}
	out, _ := renderTest(t, testDocument([]map[string]any{
		row("a", "0."), row("b", " If N can be formalised then formalise it"),
		row("c", "1."), row("d", " Elseif can refine N then do so"),
	}, nil, nil))
	for _, want := range []string{"0. If N can be formalised then formalise it", "1. Elseif can refine N then do so"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing row %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "0.\n") {
		t.Errorf("tabbing label stands alone on its line:\n%s", out)
	}
}

// A listing line holding math is no raw text (slides/0013): its lines stay one block, a forced
// break between them, not blank-line paragraphs.
func TestCodeLinesWithMathStayOneBlock(t *testing.T) {
	mathSpan := map[string]any{"type": "math", "node": "m1"}
	line := func(id string, spans ...map[string]any) map[string]any {
		content := []any{}
		for _, span := range spans {
			content = append(content, span)
		}
		return map[string]any{"id": id, "type": "paragraph", "content": content}
	}
	out, _ := renderTest(t, testDocument([]map[string]any{
		{"id": "c", "type": "code", "children": []any{"l1", "l2"}},
	}, []map[string]any{
		line("l1", text("x := 1")),
		line("l2", text("y := "), mathSpan),
		mathNode("m1"),
	}, nil))
	if strings.Contains(out, "#raw(block: true") {
		t.Errorf("listing with math written as raw text:\n%s", out)
	}
	if !strings.Contains(out, "#raw(\"x := 1\") \\\n") {
		t.Errorf("first listing line not broken from the second:\n%s", out)
	}
}

// An algorithm float prints left-aligned, its caption where the model's order puts it: above when
// the caption precedes the lines (ruled and boxed styles), below when it follows them.
func TestAlgorithmFloatAlignmentAndCaptionPosition(t *testing.T) {
	build := func(order []any) string {
		float := map[string]any{"id": "f", "type": "figure_float", "children": order}
		caption := map[string]any{"id": "cap", "type": "float_caption", "children": []any{"capp"},
			"semantics": map[string]any{"printed_head": "Algorithm 5", "kind": "caption"}}
		capp := map[string]any{"id": "capp", "type": "paragraph", "content": []any{boldText("Algorithm 5:"), text(" AL")}}
		frame := map[string]any{"id": "frame", "type": "paragraph", "content": []any{text(" "), ruleSpan(16577003, 52429, 0)}}
		line := map[string]any{"id": "l1", "type": "paragraph", "content": []any{boldText("Return"), text(" u;")}}
		out, _ := renderTest(t, testDocument([]map[string]any{float}, []map[string]any{caption, capp, frame, line}, nil))
		return out
	}
	// A frame rule recorded before the caption stands before it in the body (audit3
	// defect 4): the caption is written between the rule and the lines, in the order
	// the model records, not as the figure's own caption above both.
	above := build([]any{"frame", "cap", "l1"})
	ruleAt := strings.Index(above, "#line(length: 100%, stroke: 0.8pt)")
	captionAt := strings.Index(above, "Algorithm 5:")
	lineAt := strings.Index(above, "Return")
	if !strings.Contains(above, "align(left)[") || ruleAt < 0 || captionAt < ruleAt || lineAt < captionAt {
		t.Errorf("caption before the lines is not over its recorded frame rule:\n%s", above)
	}
	if strings.Contains(above, "figure.caption(position:") {
		t.Errorf("caption between frame rules written as the figure's caption:\n%s", above)
	}
	below := build([]any{"frame", "l1", "cap"})
	if !strings.Contains(below, "caption: figure.caption(position: bottom)[") {
		t.Errorf("caption after the lines is not below:\n%s", below)
	}
}

// papers3/0789: an algorithm's lines kept in one paragraph with a break only after some of them;
// the heads (Init, Input:, Output:) and the block keywords after a finished statement open lines.
func TestAlgorithmFloatSplitsHeadsAndKeywords(t *testing.T) {
	float := map[string]any{"id": "f", "type": "figure_float", "children": []any{"cap", "p"}}
	caption := map[string]any{"id": "cap", "type": "float_caption", "children": []any{"capp"},
		"semantics": map[string]any{"printed_head": "Algorithm 1", "kind": "caption"}}
	capp := map[string]any{"id": "capp", "type": "paragraph", "content": []any{boldText("Algorithm 1:"), text(" A")}}
	body := map[string]any{"id": "p", "type": "paragraph", "content": []any{
		boldText("Init"), text(": the model, buffer"), text("."), boldText(" while"), text(" T small "), boldText("do"), breakSpan(),
		boldText("Input:"), text(" densities;"), boldText(" Output:"), text(" updated;"), boldText(" def"), text(" GMR():"), breakSpan(),
		boldText("for"), text(" each client"),
	}}
	out, _ := renderTest(t, testDocument([]map[string]any{float}, []map[string]any{caption, capp, body}, nil))
	for _, want := range []string{
		"#strong[Init]: the model, buffer. \\\n",
		"#strong[while] T small #strong[do] \\\n",
		"#strong[Input:] densities; \\\n",
		"#strong[Output:] updated; \\\n",
		"#strong[def] GMR(): \\\n",
		"#strong[for] each client",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing line %q in:\n%s", want, out)
		}
	}
}

// Audit3 defect 4: a ruled algorithm float's frame as the model records it (papers4/0995:
// a 0.8pt rule alone before the caption, a 0.4pt rule at the caption's end, a 0.4pt rule at
// the last line's end, all one column wide): rule, caption, rule, lines, rule, at those
// thicknesses and in that order, and no figure caption of the writer's own.
func TestAlgorithmFloatRuledFrame(t *testing.T) {
	mid := ruleSpan(16515072, 26214, 0)
	line := func(id string, spans ...map[string]any) map[string]any {
		content := []any{}
		for _, span := range spans {
			content = append(content, span)
		}
		return map[string]any{"id": id, "type": "paragraph", "content": content}
	}
	float := map[string]any{"id": "f", "type": "figure_float", "children": []any{"frame", "cap", "l1", "l2"}}
	caption := map[string]any{"id": "cap", "type": "float_caption", "children": []any{"capp"},
		"semantics": map[string]any{"printed_head": "Algorithm 1", "kind": "caption"}}
	capp := map[string]any{"id": "capp", "type": "paragraph", "content": []any{
		boldText("Algorithm 1"), text(" Core pipeline"), text(" "), mid}}
	out, _ := renderTest(t, testDocument([]map[string]any{float}, []map[string]any{
		caption, capp,
		line("frame", text(" "), ruleSpan(16515072, 52429, 0)),
		line("l1", boldText("Require:"), text(" q")),
		line("l2", text("1: Return q;"), text(" "), ruleSpan(16515072, 26214, 0)),
	}, nil))
	order := []string{
		"#line(length: 100%, stroke: 0.8pt)",
		"#strong[Algorithm 1]",
		"#line(length: 100%, stroke: 0.4pt)",
		"Require:",
		"1: Return q;",
	}
	at := -1
	for _, want := range order {
		next := strings.Index(out, want)
		if next < 0 {
			t.Errorf("frame piece %q missing:\n%s", want, out)
			break
		}
		if next <= at {
			t.Errorf("frame piece %q out of order:\n%s", want, out)
			break
		}
		at = next
	}
	if rules := strings.Count(out, "#line(length: 100%"); rules != 3 || strings.Contains(out, "#box(width: ") {
		t.Errorf("%d frame rules written, want 3 and none in the caption's line:\n%s", rules, out)
	}
	if strings.Contains(out, "figure.caption(position:") {
		t.Errorf("ruled caption written outside its frame rules:\n%s", out)
	}
	if !strings.Contains(out, "#line(length: 100%, stroke: 0.4pt)]") {
		t.Errorf("closing frame rule missing at the body's end:\n%s", out)
	}
}

// The same frame opening the body instead of closing the caption (a boxed float: the
// caption stands over the box): the caption stays the figure's, the recorded rules open
// and close the body lines.
func TestAlgorithmFloatBoxedFrame(t *testing.T) {
	line := func(id string, spans ...map[string]any) map[string]any {
		content := []any{}
		for _, span := range spans {
			content = append(content, span)
		}
		return map[string]any{"id": id, "type": "paragraph", "content": content}
	}
	float := map[string]any{"id": "f", "type": "figure_float", "children": []any{"cap", "l1", "l2"}}
	caption := map[string]any{"id": "cap", "type": "float_caption", "children": []any{"capp"},
		"semantics": map[string]any{"printed_head": "Algorithm 1", "kind": "caption"}}
	capp := map[string]any{"id": "capp", "type": "paragraph", "content": []any{boldText("Algorithm 1:"), text(" Boxed")}}
	out, _ := renderTest(t, testDocument([]map[string]any{float}, []map[string]any{
		caption, capp,
		line("l1", ruleSpan(16515072, 52429, 0), boldText("Require:"), text(" q;")),
		line("l2", text("1: Return q;"), text(" "), ruleSpan(16515072, 52429, 0)),
	}, nil))
	if !strings.Contains(out, "caption: figure.caption(position: top)[Boxed]") {
		t.Errorf("boxed caption not the figure's caption over the box:\n%s", out)
	}
	ruleAt := strings.Index(out, "#line(length: 100%, stroke: 0.8pt)")
	bodyAt := strings.Index(out, "Require:")
	endAt := strings.LastIndex(out, "#line(length: 100%, stroke: 0.8pt)")
	if ruleAt < 0 || bodyAt < ruleAt || endAt <= bodyAt {
		t.Errorf("boxed body rules do not open and close its lines:\n%s", out)
	}
}

// A comment line keeps the ink and weight the model records for its text (papers4/0995:
// the ▷ is a formula with no recorded ink; the text after it is bold #0000b3). Ink the
// model does not record is not invented.
func TestAlgorithmCommentKeepsRecordedInk(t *testing.T) {
	inked := func(value string) map[string]any {
		return map[string]any{"type": "text", "text": value, "color": "#0000b3",
			"style": map[string]any{"series": "bx"}}
	}
	mathSpan := map[string]any{"type": "math", "node": "m1"}
	node := map[string]any{"id": "p", "type": "paragraph", "content": []any{
		text(" "), mathSpan, inked(" "), inked("Background refresh"),
		text(" 1:"), text(" step;"),
		text(" 2:"), text(" step;"),
		text(" 3:"), text(" step;"),
		text(" 4:"), text(" step;"),
	}}
	out, _ := renderTest(t, testDocument([]map[string]any{node}, []map[string]any{mathNode("m1")}, nil))
	if !strings.Contains(out, "#text(fill: rgb(\"#0000b3\"))[#strong[Background refresh]]") {
		t.Errorf("comment text lost its recorded ink or weight:\n%s", out)
	}
	if strings.Contains(out, "rgb(\"#000000\")") {
		t.Errorf("an ink the model did not record was invented:\n%s", out)
	}
}

// A ruled [H] body outside any float (papers6/0302): the paragraph's opening and closing
// frame rules are drawn, and a paragraph holding only a frame rule stands as its line.
func TestAlgorithmStandaloneFrameRules(t *testing.T) {
	body := map[string]any{"id": "p", "type": "paragraph", "content": []any{
		text(" "), ruleSpan(28194006, 52429, 0), breakSpan(),
		text(" 1:"), text(" step;"),
		text(" 2:"), text(" step;"),
		text(" 3:"), text(" step;"),
		text(" 4:"), text(" step;"),
		text(" "), ruleSpan(28194006, 52429, 0),
	}}
	top := map[string]any{"id": "top", "type": "paragraph", "content": []any{text(" "), ruleSpan(28194006, 52429, 0)}}
	out, _ := renderTest(t, testDocument([]map[string]any{top, body}, nil, nil))
	if !strings.Contains(out, "#line(length: 100%, stroke: 0.8pt) \\\n\n") && !strings.Contains(out, "#line(length: 100%, stroke: 0.8pt)") {
		t.Errorf("standalone top rule missing:\n%s", out)
	}
	if strings.Count(out, "#line(length: 100%, stroke: 0.8pt)") < 3 {
		t.Errorf("want the top rule paragraph and the body's two frame rules:\n%s", out)
	}
}

// An unnumbered [H] body (papers6/0302's Algorithm 1: no printed line numbers, so no
// algorithm paragraph) still opens and closes with its recorded frame rules.
func TestUnnumberedBodyKeepsFrameRules(t *testing.T) {
	body := map[string]any{"id": "p", "type": "paragraph", "content": []any{
		text(" "), ruleSpan(28194006, 52429, 0), breakSpan(),
		boldText("for"), text(" i do"), breakSpan(),
		text("step;"),
		text(" "), ruleSpan(28194006, 52429, 0),
	}}
	out, _ := renderTest(t, testDocument([]map[string]any{body}, nil, nil))
	if strings.Count(out, "#line(length: 100%, stroke: 0.8pt)") != 2 {
		t.Errorf("want the body's opening and closing frame rules:\n%s", out)
	}
	ruleAt := strings.Index(out, "#line(length: 100%, stroke: 0.8pt)")
	textAt := strings.Index(out, "step;")
	lastRuleAt := strings.LastIndex(out, "#line(length: 100%, stroke: 0.8pt)")
	if !(ruleAt >= 0 && ruleAt < textAt && textAt < lastRuleAt) {
		t.Errorf("frame rules do not stand over and under the body:\n%s", out)
	}
}

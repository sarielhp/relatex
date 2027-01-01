package html

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func frameRule(width, height, left, right any) map[string]any {
	span := map[string]any{"type": "rule", "width_sp": width, "height_sp": height, "depth_sp": int64(0)}
	if left != nil {
		span["margin_left_sp"], span["margin_right_sp"] = left, right
	}
	return span
}

func frameText(text string) map[string]any { return map[string]any{"type": "text", "text": text} }

// svjour3's \makeheadbox: top rule and left rule end the first paragraph, the right rule and the
// bottom rule end the last (p14/beer).
func TestRuleFrameWrapsTheBoxOfFourRules(t *testing.T) {
	const wide, stroke, tall = int64(22151168), int64(26214), int64(1707873)
	nodes := map[string]any{
		"p1": map[string]any{"id": "p1", "type": "paragraph", "content": []any{
			frameRule(wide, stroke, nil, nil), frameRule(stroke, tall, int64(0), -stroke)}},
		"p2": map[string]any{"id": "p2", "type": "paragraph", "content": []any{frameText("Noname manuscript No.")}},
		"p3": map[string]any{"id": "p3", "type": "paragraph", "content": []any{frameText("(will be inserted)"), frameText(" "),
			frameRule(stroke, tall, wide-stroke, -wide), frameText(" "), frameRule(wide, stroke, nil, nil)}},
		"p4": map[string]any{"id": "p4", "type": "paragraph", "content": []any{frameText("Title")}},
		"d":  map[string]any{"id": "d", "type": "document", "children": []any{"p1", "p2", "p3", "p4"}},
	}
	html := testPaper(nil, nodes).RenderNode("d")
	if strings.Count(html, `data-frame=`) != 3 || strings.Count(html, `data-frame-hidden`) != 4 {
		t.Fatalf("frame is not one box without rules: %s", html)
	}
	open, closed := strings.Index(html, `data-frame="first"`), strings.Index(html, `data-frame="last"`)
	if !(open < strings.Index(html, "Noname") && closed < strings.Index(html, "inserted") && strings.Index(html, "inserted") < strings.Index(html, "Title") && !strings.Contains(html[strings.Index(html, `id="p4"`)-30:], "data-frame=")) {
		t.Fatalf("frame does not surround its paragraphs and only them: %s", html)
	}
}

func TestRuleFrameLeavesLoneRulesAlone(t *testing.T) {
	const wide, stroke, tall = int64(22151168), int64(26214), int64(1707873)
	nodes := map[string]any{
		"p1": map[string]any{"id": "p1", "type": "paragraph", "content": []any{
			frameRule(wide, stroke, nil, nil), frameRule(stroke, tall, int64(0), -stroke)}},
		"p2": map[string]any{"id": "p2", "type": "paragraph", "content": []any{frameText("text")}},
		"d":  map[string]any{"id": "d", "type": "document", "children": []any{"p1", "p2"}},
	}
	html := testPaper(nil, nodes).RenderNode("d")
	if strings.Contains(html, "data-frame=") || strings.Count(html, `data-kind="rule"`) != 2 {
		t.Fatalf("unmatched rules were changed: %s", html)
	}
}

// An \fbox around a minipage reads as one paragraph: top and left rules, the text, the right and
// bottom rules (phd, walk Figure 9.1; master_thesis \shabox).
func TestRuleFrameBordersABoxedParagraph(t *testing.T) {
	const wide, stroke, tall = int64(8437104), int64(26214), int64(2752512)
	nodes := map[string]any{
		"p1": map[string]any{"id": "p1", "type": "paragraph", "content": []any{
			frameText(" "), frameRule(wide, stroke, nil, nil), frameRule(stroke, tall, nil, nil), frameText("boxed text"),
			frameText(" "), frameRule(stroke, tall, nil, nil), frameRule(wide, stroke, nil, nil)}},
		"p2": map[string]any{"id": "p2", "type": "paragraph", "content": []any{
			frameRule(wide, stroke, nil, nil), frameText("a lone rule before text")}},
		"p3": map[string]any{"id": "p3", "type": "paragraph", "content": []any{
			frameText("text read before the rules"), frameText(" "), frameText("more"), frameRule(wide, stroke, nil, nil),
			frameRule(stroke, tall, nil, nil), frameText(" "), frameRule(stroke, tall, nil, nil), frameRule(wide, stroke, nil, nil)}},
		"p4": map[string]any{"id": "p4", "type": "paragraph", "content": []any{
			frameRule(wide, stroke, nil, nil), frameRule(stroke, tall, nil, nil), frameText("shadowed"),
			frameText(" "), frameRule(stroke, tall, nil, nil), frameRule(wide, stroke, nil, nil),
			frameRule(4*stroke, tall-stroke, nil, nil), frameText(" "), frameRule(wide, 4*stroke, nil, nil)}},
		"d": map[string]any{"id": "d", "type": "document", "children": []any{"p1", "p2", "p3", "p4"}},
	}
	html := testPaper(nil, nodes).RenderNode("d")
	if strings.Count(html, `data-frame="box"`) != 2 || strings.Count(html, `data-frame="shadow"`) != 1 ||
		strings.Count(html, `data-frame-hidden`) != 14 || strings.Count(html, `data-kind="rule"`) != 15 {
		t.Fatalf("boxed paragraph is not one border around its text with its four rules kept hidden: %s", html)
	}
}

// A frame right around a picture (\fboxsep 0pt) and one with room: the page takes the room from the frame's rules.
func TestRuleFrameAroundAPicture(t *testing.T) {
	const stroke, width, height = int64(26214), int64(10174627), int64(8651179)
	framed := func(room int64, more ...any) string {
		content := append([]any{frameRule(width+2*(room+stroke), stroke, nil, nil), frameRule(stroke, height+2*room, nil, nil),
			map[string]any{"type": "image", "width_sp": width, "height_sp": height, "depth_sp": int64(0)}}, more...)
		content = append(content, frameRule(stroke, height+2*room, nil, nil), frameRule(width+2*(room+stroke), stroke, nil, nil))
		paper := testPaper(nil, map[string]any{"p": map[string]any{"id": "p", "type": "paragraph", "content": content}})
		rules, _, boxed := boxRules(paper.paragraphContent("p"))
		if !boxed {
			t.Fatal("no box")
		}
		frame := ruleFrame{}
		if beside, above, ok := pictureRoomIn(paper.paragraphContent("p"), rules); ok {
			frame.room = []float64{beside, above}
		}
		return framedPicture(`<p id="p">`, frame)
	}
	for _, tt := range []struct{ got, want string }{
		{framed(0), `<p id="p" data-frame-picture style="padding:0.00pt 0.00pt">`},
		{framed(3 * 65536), `<p id="p" data-frame-picture style="padding:2.99pt 2.99pt">`},
		{framed(0, frameText("words beside it")), `<p id="p">`},
	} {
		if tt.got != tt.want {
			t.Errorf("framed picture: %s, want %s", tt.got, tt.want)
		}
	}
}

// A frame as wide as the column keeps that width on the page, however short its words are (the head of a manuscript, papers4/1116).
func TestRuleFrameAsWideAsTheColumn(t *testing.T) {
	const wide, stroke, tall = int64(30736384), int64(26214), int64(2752512)
	nodes := map[string]any{
		"p": map[string]any{"id": "p", "type": "paragraph", "content": []any{
			frameRule(wide, stroke, nil, nil), frameRule(stroke, tall, nil, nil), frameText("boxed text"),
			frameRule(stroke, tall, nil, nil), frameRule(wide, stroke, nil, nil)}},
		"d": map[string]any{"id": "d", "type": "document", "children": []any{"p"}},
	}
	paper := testPaper(nil, nodes)
	width := wide
	paper.doc.PageGeometry = &paperdoc.PageGeometry{TextWidthSP: &width}
	if html := paper.RenderNode("d"); strings.Count(html, `data-frame="box-wide"`) != 1 || strings.Count(html, `data-frame-hidden`) != 4 {
		t.Fatalf("a frame as wide as the column: %s", html)
	}
}

// An \fbox around words of a line is the border of those words; one that lacks a rule stays as it is.
func TestAFrameAroundWordsOfALine(t *testing.T) {
	const wide, stroke, tall = int64(2432040), int64(26214), int64(862454)
	word := func(rules ...any) []any {
		return append([]any{frameText("A word "), frameRule(wide, stroke, nil, nil), frameRule(stroke, tall, nil, nil), frameText(" framed"),
			frameRule(stroke, tall, nil, nil)}, rules...)
	}
	nodes := map[string]any{
		"p1": map[string]any{"id": "p1", "type": "paragraph", "content": word(frameRule(wide, stroke, nil, nil), frameText(" in a line"))},
		"p2": map[string]any{"id": "p2", "type": "paragraph", "content": word(frameText(" in a line"))},
		"d":  map[string]any{"id": "d", "type": "document", "children": []any{"p1", "p2"}},
	}
	html := testPaper(nil, nodes).RenderNode("d")
	if strings.Count(html, `<span data-join="framed" data-tight-end>`) != 1 || strings.Count(html, `data-kind="rule"`) != 7 {
		t.Fatalf("frames: %s", html)
	}
	if at := strings.Index(html, `data-join="framed"`); at < strings.Index(html, "A word") || strings.Count(html[at:strings.Index(html, " in a line")], "</span>") != 6 {
		t.Fatalf("the frame does not end with its lower rule: %s", html)
	}
}

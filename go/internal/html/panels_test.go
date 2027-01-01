package html

import (
	"regexp"
	"strings"
	"testing"
)

func panelNode(id, text string, panel map[string]any) map[string]any {
	node := map[string]any{"id": id, "type": "paragraph", "content": []any{frameText(text)}}
	if panel != nil {
		node["panel"] = panel
	}
	return node
}

// The blocks of one box stand in one element with its ground and its frame, the title on its own ground.
func TestPanelsOfThePage(t *testing.T) {
	body := map[string]any{"number": int64(1), "fill": "#ffffe6", "line": "#800000", "line_pt": 1.5}
	title := map[string]any{"number": int64(1), "fill": "#800000", "line": "#800000", "line_pt": 1.5, "title": true}
	nodes := map[string]any{
		"p1": panelNode("p1", "before", nil), "p2": panelNode("p2", "title", title), "p3": panelNode("p3", "one", body), "p4": panelNode("p4", "two", body),
		"p5": panelNode("p5", "next", map[string]any{"number": int64(2), "fill": "#cccccc"}), "p6": panelNode("p6", "after", nil),
		"d": map[string]any{"id": "d", "type": "document", "children": []any{"p1", "p2", "p3", "p4", "p5", "p6"}},
	}
	html := testPaper(nil, nodes).RenderNode("d")
	parts := regexp.MustCompile(`<div class="panel"[^>]*>|</div>|id="p\d"|data-panel-title[^>]*? data-fill-box="\w+"`).FindAllString(html, -1)
	want := []string{`id="p1"`, `<div class="panel" data-fill-box="ffffe6" style="border:1.5pt solid #800000">`, `id="p2"`, `id="p3"`, `id="p4"`, `</div>`,
		`<div class="panel" data-fill-box="cccccc">`, `id="p5"`, `</div>`, `id="p6"`, `</div>`}
	got := []string{}
	for _, part := range parts {
		if !strings.HasPrefix(part, "data-panel-title") {
			got = append(got, part)
		}
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("%s\n%s", strings.Join(got, "\n"), html)
	}
	if strings.Count(html, "data-panel-title") != 1 || !regexp.MustCompile(`<p [^>]*data-panel-title data-fill-box="800000"[^>]*id="p2"|<p [^>]*id="p2"[^>]*data-panel-title data-fill-box="800000"`).MatchString(html) {
		t.Errorf("title: %s", html)
	}
}

// A box with bars at its sides alone has no line above and below.
func TestPanelWithSidesAlone(t *testing.T) {
	sided := map[string]any{"number": int64(1), "line": "#000000", "line_pt": 0.2, "sides": true}
	nodes := map[string]any{"p1": panelNode("p1", "one", sided), "d": map[string]any{"id": "d", "type": "document", "children": []any{"p1"}}}
	if html := testPaper(nil, nodes).RenderNode("d"); !strings.Contains(html, `<div class="panel" style="border:0.2pt solid #000000;border-block:0">`) {
		t.Error(html)
	}
}

// The rules of the box itself do not show inside it: the box has the ground and the frame.
func TestPanelRulesAreHidden(t *testing.T) {
	const wide, stroke = int64(22151168), int64(26214)
	ground := map[string]any{"type": "rule", "width_sp": wide, "height_sp": int64(1973453), "depth_sp": int64(0), "color": "#bfbfbf",
		"margin_left_sp": int64(0), "margin_right_sp": -wide}
	framed := map[string]any{"number": int64(1), "line": "#000000", "line_pt": 0.4}
	nodes := map[string]any{
		"p1": map[string]any{"id": "p1", "type": "paragraph", "panel": framed, "content": []any{frameRule(wide, stroke, nil, nil), frameText("framed"), frameRule(wide, stroke, nil, nil)}},
		"p2": map[string]any{"id": "p2", "type": "paragraph", "panel": map[string]any{"number": int64(2), "fill": "#bfbfbf"}, "content": []any{ground, frameText("shaded")}},
		"p3": map[string]any{"id": "p3", "type": "paragraph", "content": []any{frameRule(wide, stroke, nil, nil), frameText("plain")}},
		"d":  map[string]any{"id": "d", "type": "document", "children": []any{"p1", "p2", "p3"}},
	}
	html := testPaper(nil, nodes).RenderNode("d")
	for id, want := range map[string]int{"p1": 2, "p2": 1, "p3": 0} {
		own := html[strings.Index(html, `id="`+id+`"`):]
		if got := strings.Count(own[:strings.Index(own, "</p>")], "data-frame-hidden"); got != want {
			t.Errorf("%s: %d rules hidden, want %d: %s", id, got, want, html)
		}
	}
}

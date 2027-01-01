// suite: unit
package papersource

import (
	"strconv"
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

func framedTextDocument() *paperdoc.Document {
	rule := func(width, height int64) *paperdoc.Span {
		return &paperdoc.Span{Type: "rule", WidthSP: &width, HeightSP: &height}
	}
	words, blank := "manuscript no. 17", " "
	const across, upright, stroke = 6578176, 1973453, 26214 // 100 bp, 30 bp and 0.4 pt
	extra := func(key string) map[string]any {
		return map[string]any{"provenance": map[string]any{"inspection_key": key}}
	}
	return &paperdoc.Document{Root: "d", Nodes: map[string]*paperdoc.Node{
		"d":    {ID: "d", Type: "document", Children: []string{"text", "rules", "next"}},
		"text": {ID: "text", Type: "paragraph", Extra: extra("b1"), Content: []*paperdoc.Span{{Type: "text", Text: &words}}},
		"rules": {ID: "rules", Type: "paragraph", Extra: extra("b2"), Content: []*paperdoc.Span{rule(across, stroke), rule(stroke, upright),
			{Type: "text", Text: &blank}, rule(stroke, upright), rule(across, stroke)}},
		"next": {ID: "next", Type: "paragraph", Content: []*paperdoc.Span{{Type: "text", Text: &words}}},
	}}
}

// The rules of a frame go around the paragraph before them when they were printed around its lines, and only then.
func TestFrameAroundThePrintedText(t *testing.T) {
	document := framedTextDocument()
	frames := framesAfterText(document, map[string][]linePlace{"text": {{1, 110}, {1, 121}}, "next": {{1, 200}}})
	if len(frames) != 1 || frames[0].text.ID != "text" || frames[0].page != 1 {
		t.Fatalf("frames %+v", frames)
	}
	rule := func(top float64) pdfHorizRule {
		return pdfHorizRule{left: 50, right: 150.2, top: top, bottom: top + 0.4}
	}
	for name, test := range map[string]struct {
		printed []pdfHorizRule
		want    bool
	}{
		"around the lines":      {[]pdfHorizRule{rule(98), rule(128.4)}, true},
		"below the lines":       {[]pdfHorizRule{rule(130), rule(160.4)}, false},
		"through the lines":     {[]pdfHorizRule{rule(89), rule(119.4)}, false},
		"of another height":     {[]pdfHorizRule{rule(98), rule(140)}, false},
		"one rule of the width": {[]pdfHorizRule{rule(98)}, false},
	} {
		if left, got := frames[0].around(test.printed, 110, 121); got != test.want || got && left != 50 {
			t.Errorf("%s: %v %v", name, left, got)
		}
	}
	frames[0].join()
	content := document.Nodes["text"].Content
	if len(content) != 5 || !isRule(content[0]) || !isRule(content[1]) || isRule(content[2]) || !isRule(content[3]) || !isRule(content[4]) {
		t.Errorf("content %+v", content)
	}
}

// A paragraph on two pages has no frame of its own, and a frame with something in it is no empty one.
func TestNoFrameAfterText(t *testing.T) {
	document := framedTextDocument()
	if frames := framesAfterText(document, map[string][]linePlace{"text": {{1, 700}, {2, 50}}}); len(frames) != 0 {
		t.Errorf("over two pages: %+v", frames)
	}
	word := "inside"
	document.Nodes["rules"].Content[2].Text = &word
	if frames := framesAfterText(document, map[string][]linePlace{"text": {{1, 110}}}); len(frames) != 0 {
		t.Errorf("with a word inside: %+v", frames)
	}
}

// Without the color packages the upright rules of a frame are only in the print: the paragraph above the text holds the rule over it, the
// text ends in the one below it.
func TestFrameOverText(t *testing.T) {
	document := framedTextDocument()
	rules, text := document.Nodes["rules"], document.Nodes["text"]
	text.Content = append(text.Content, rules.Content[4])
	rules.Content = rules.Content[:1]
	document.Nodes["d"].Children = []string{"rules", "text", "next"}
	places := map[string][]linePlace{"text": {{1, 110}, {1, 121}}}
	line := func(left, top, right, bottom float64) string {
		return `<stroke_path linewidth="0.4" transform="1 0 0 1 0 0"><moveto x="` + number(left) + `" y="` + number(top) + `"/><lineto x="` + number(right) + `" y="` + number(bottom) + `"/></stroke_path>`
	}
	across := line(50, 98.2, 150, 98.2) + line(50, 128.6, 150, 128.6)
	for name, test := range map[string]struct {
		paint string
		want  bool
	}{
		"with upright rules at both ends": {across + line(50.2, 98.4, 50.2, 128.4) + line(149.8, 98.4, 149.8, 128.4), true},
		"with one upright rule":           {across + line(50.2, 98.4, 50.2, 128.4), false},
		"with none":                       {across, false},
	} {
		frames := framesOverText(document, places)
		if len(frames) != 1 || !frames[0].above || frames[0].text != text {
			t.Fatalf("frames %+v", frames)
		}
		trace := []byte(`<document><page number="1">` + test.paint + `</page></document>`)
		printed := parseTraceHorizontalRules(trace)[1]
		frames[0].measure(printed, parseTraceUprightRules(trace)[1])
		if _, got := frames[0].around(printed, 110, 121); got != test.want {
			t.Errorf("%s: %v, rules %+v, height %g", name, got, printed, frames[0].height)
		}
	}
	framesOverText(document, places)[0].join()
	if content := text.Content; len(content) != 3 || !isRule(content[0]) || isRule(content[1]) || !isRule(content[2]) {
		t.Errorf("content %+v", content)
	}
}

func number(value float64) string { return strconv.FormatFloat(value, 'f', -1, 64) }

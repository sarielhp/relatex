package paperdoc

import "testing"

func TestMathInkConfinedToWhiteParagraph(t *testing.T) {
	span := &Span{Type: "math", Node: new("m"), Color: new("#ffffff")}
	block := &Node{Type: "paragraph", Content: []*Span{
		{Type: "text", Text: new("L"), Color: new("#ffffff")}, span, {Type: "text", Text: new("TeX"), Color: new("#ffffff")},
	}}
	doc := &Document{Extra: map[string]any{"text_paint": map[string]any{"status": "native_text_paint_verified", "inks": []any{"#ffffff"}}},
		Nodes: map[string]*Node{"m": {Type: "math", Extra: map[string]any{"provenance": map[string]any{"formula": int64(6)}}}}}
	v := &validation{doc: doc, nodes: doc.Nodes}
	check := func() { v.validateBlockSpan(block, span) }
	check()
	expectPaperFailure(t, "Invalid text color", func() { v.validateSpan(span) })
	span.Color = new("#ff0000")
	expectPaperFailure(t, "Invalid text color", check)
	span.Color = new("#ffffff")
	span.Extra = map[string]any{"link_label": "x"}
	expectPaperFailure(t, "Invalid text color", check)
	span.Extra = nil
	doc.Nodes["m"].Children = []string{"row"}
	expectPaperFailure(t, "Invalid text color", check)
	doc.Nodes["m"].Children = nil
	block.Content = append(block.Content, span, block.Content[0])
	expectPaperFailure(t, "Invalid text color", check)
}
